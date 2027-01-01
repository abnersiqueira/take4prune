package cleaner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

var allowedBinaries = map[string]bool{
	"docker": true,
	"pnpm":   true,
	"xcrun":  true,
	"git":    true,
	"go":     true,
	"brew":   true,
	"npm":    true,
	"tmutil": true,
	"colima": true,
}

// maxRemainingListed keeps a history.jsonl line well below ReadHistory's line limit.
const maxRemainingListed = 20

// ValidateTargetPath enforces strict path safety before any deletion or trash move.
func ValidateTargetPath(p string) error {
	if strings.TrimSpace(p) == "" {
		return errors.New("refusing empty path")
	}
	cleaned := filepath.Clean(p)
	if !filepath.IsAbs(cleaned) {
		return fmt.Errorf("refusing non-absolute path: %s", p)
	}

	home := filepath.Clean(platform.HomeDir())
	forbidden := map[string]bool{
		"/":                true,
		"/System":          true,
		"/Library":         true,
		"/Applications":    true,
		"/Users":           true,
		"/usr":             true,
		"/bin":             true,
		"/sbin":            true,
		"/etc":             true,
		"/var":             true,
		"/tmp":             true,
		"/opt":             true,
		"/Volumes":         true,
		`C:\`:              true,
		`C:\Windows`:       true,
		`C:\Users`:         true,
		`C:\Program Files`: true,
		home:               true,
		filepath.Join(home, "Library"):   true,
		filepath.Join(home, "Desktop"):   true,
		filepath.Join(home, "Documents"): true,
		filepath.Join(home, "Downloads"): true,
	}
	if forbidden[cleaned] {
		return fmt.Errorf("refusing protected path: %s", cleaned)
	}

	// Must have at least 3 path segments on Unix (e.g. /Users/me/something)
	sep := string(os.PathSeparator)
	parts := strings.Split(strings.Trim(cleaned, sep), sep)
	if len(parts) < 3 {
		return fmt.Errorf("refusing shallow path: %s", cleaned)
	}
	return nil
}

// Execute cleans the requested items from a ScanReport.
func Execute(cfg model.Settings, report model.ScanReport, req model.CleanRequest) model.CleanResult {
	res := model.CleanResult{
		StartedAt: time.Now(),
		DryRun:    req.DryRun,
		Outcomes:  []model.CleanItemOutcome{},
	}

	wantedIDs := map[string]bool{}
	for _, id := range req.ItemIDs {
		wantedIDs[id] = true
	}

	var targets []model.CleanupItem
	for _, cat := range report.Categories {
		for _, item := range cat.Items {
			if req.SafeOnly {
				if item.Safety == model.SafetySafe && !touchesTrash(item) {
					targets = append(targets, item)
				}
			} else if len(wantedIDs) > 0 {
				if wantedIDs[item.ID] {
					targets = append(targets, item)
				}
			}
		}
	}

	// What is inside another target goes first, so each one reports only what it freed.
	slices.SortStableFunc(targets, func(a, b model.CleanupItem) int { return len(b.Path) - len(a.Path) })
	trim := trimAfterDocker(cfg, targets, req.DryRun)
	done := make([]model.CleanItemOutcome, 0, len(targets))
	for i, item := range targets {
		outcome := cleanItem(cfg, item, req.DryRun)
		for j, inner := range targets[:i] {
			if outcome.Success && scanner.Covers(item, inner) {
				outcome.ReclaimedBytes = max(outcome.ReclaimedBytes-done[j].ReclaimedBytes, 0)
			}
		}
		done = append(done, outcome)
	}
	trim(done)
	for _, outcome := range done {
		res.Outcomes = append(res.Outcomes, outcome)
		res.ReclaimedBytes += outcome.ReclaimedBytes // partial failures also free space
		if outcome.Success {
			res.CleanedCount++
		} else {
			res.FailedCount++
		}
	}

	res.FinishedAt = time.Now()
	res.DiskAfter = platform.GetDiskInfo()

	if !req.DryRun && len(res.Outcomes) > 0 {
		AppendAuditLog(res)
	}
	return res
}

// touchesTrash keeps SafeOnly away from the Trash even if a cached scan marks it safe.
func touchesTrash(item model.CleanupItem) bool {
	return item.Action == model.ActionEmptyTrash ||
		scanner.IsExcluded(item.Path, []string{platform.TrashDir()})
}

func cleanItem(cfg model.Settings, item model.CleanupItem, dryRun bool) model.CleanItemOutcome {
	out := model.CleanItemOutcome{
		ItemID: item.ID,
		Name:   item.Name,
		Path:   item.Path,
		Action: string(item.Action),
		DryRun: dryRun,
	}

	if item.Safety == model.SafetySafe {
		if why := scanner.NotSafeNow(cfg, item); why != "" {
			out.Error = fmt.Sprintf(cfg.Tr("%s: deixou de ser seguro e nada foi removido (%s)", "%s: no longer safe, nothing was removed (%s)"), item.Name, why)
			return out
		}
	}

	if item.Safety != model.SafetySafe || item.Kind != "" {
		now, why := scanner.ReviewNow(cfg, item)
		if why != "" {
			out.Error = fmt.Sprintf(cfg.Tr("%s: nada foi removido (%s)", "%s: nothing was removed (%s)"), item.Name, why)
			return out
		}
		item = now
	}

	if dryRun {
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes
		return out
	}

	// Git may have failed only during the scan. If it answers now, back up like any other worktree.
	if item.CategoryID == model.CatWorktrees && item.Action == model.ActionTrashPath && !scanner.InspectWorktree(cfg, item.Path).Unverified {
		item.Action = model.ActionGitWorktree
	}
	if item.Action == model.ActionTrashPath && !cfg.UseTrash {
		item.Action = model.ActionDeletePath
		out.Action = string(item.Action)
	}

	switch item.Action {
	case model.ActionDeletePath:
		if err := ValidateTargetPath(item.Path); err != nil {
			out.Error = err.Error()
			return out
		}
		if err := safeDelete(item.Path); err != nil {
			out.Error = err.Error()
			return out
		}
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes

	case model.ActionTrashPath:
		if err := ValidateTargetPath(item.Path); err != nil {
			out.Error = err.Error()
			return out
		}
		dest, err := platform.MoveToTrash(item.Path)
		if err != nil {
			out.Error = err.Error()
			return out
		}
		out.Success = true
		out.TrashedTo = dest
		out.ReclaimedBytes = item.SizeBytes

	case model.ActionTrashPaths:
		for _, p := range item.Paths {
			if err := ValidateTargetPath(p); err != nil {
				out.Error = err.Error()
				return out
			}
		}
		for _, p := range item.Paths {
			size := scanner.DirSize(p)
			var err error
			if cfg.UseTrash {
				out.TrashedTo, err = platform.MoveToTrash(p)
			} else {
				err = safeDelete(p)
			}
			if err != nil {
				out.Error = err.Error()
				return out
			}
			out.ReclaimedBytes += size
		}
		out.Success = true

	case model.ActionGitWorktree:
		if err := ValidateTargetPath(item.Path); err != nil {
			out.Error = err.Error()
			return out
		}
		if item.Safety == model.SafetySafe {
			// Without --force git also refuses if something changed since the check above.
			if _, err := scanner.RunCommand(5*time.Minute, item.RepoRoot, "git", "worktree", "remove", item.Path); err != nil {
				out.Error = err.Error()
				return out
			}
		} else {
			st := scanner.InspectWorktree(cfg, item.Path)
			if st.Unverified {
				out.Error = fmt.Sprintf(cfg.Tr("%s: nada foi removido (%s)", "%s: nothing was removed (%s)"), item.Name, st.Review)
				return out
			}
			if st.Dirty {
				patchPath, err := saveWorktreePatch(cfg, item)
				if err != nil {
					out.Error = fmt.Sprintf(cfg.Tr("%s: nada foi removido, porque o backup falhou: %v", "%s: nothing was removed, because the backup failed: %v"), item.Name, err)
					return out
				}
				out.PatchPath = patchPath
			}
			// The repository keeps the worktree's metadata: it holds the commits of a detached HEAD,
			// and putting the folder back from the Trash restores the worktree.
			var err error
			if cfg.UseTrash {
				out.TrashedTo, err = platform.MoveToTrash(item.Path)
			} else {
				err = safeDelete(item.Path)
			}
			if err != nil {
				out.Error = err.Error()
				return out
			}
		}
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes

	case model.ActionCommand, model.ActionGitGC:
		if item.Action == model.ActionGitGC {
			item.Command = []string{"git", "gc"} // a scan saved by an older version says --prune=now
		}
		if len(item.Command) == 0 {
			out.Error = "missing command specification"
			return out
		}
		bin := filepath.Base(item.Command[0])
		if !allowedBinaries[bin] || bin == "colima" && item.Kind == "" { // colima only runs what ReviewNow just built
			out.Error = fmt.Sprintf("command binary not allowed: %s", bin)
			return out
		}
		_, err := scanner.RunCommand(120*time.Second, item.WorkingDir, item.Command[0], item.Command[1:]...)
		if err != nil {
			out.Error = err.Error()
			return out
		}
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes

	case model.ActionEmptyTrash:
		// Measure instead of trusting item.SizeBytes: the scan is older and time-bounded.
		before := scanner.DirSize(platform.TrashDir())
		remaining := platform.EmptyTrash()
		out.ReclaimedBytes = max(before-scanner.DirSize(platform.TrashDir()), 0)
		if n := len(remaining); n > 0 {
			out.Error = fmt.Sprintf("%d item(s) could not be removed from the Trash", n)
			out.RemainingCount = n
			out.Remaining = remaining[:min(n, maxRemainingListed)]
			return out
		}
		out.Success = true

	default:
		out.Error = fmt.Sprintf("unsupported clean action: %s", item.Action)
	}

	return out
}

// trimAfterDocker measures the Colima VM before Docker frees space inside it. The function it returns gives
// that space back to the system and replaces Docker's numbers with what the disk really gained.
func trimAfterDocker(cfg model.Settings, targets []model.CleanupItem, dryRun bool) func([]model.CleanItemOutcome) {
	isDocker := func(item model.CleanupItem) bool {
		return item.Action == model.ActionCommand && len(item.Command) > 0 && item.Command[0] == "docker"
	}
	nothing := func([]model.CleanItemOutcome) {}
	if dryRun || !slices.ContainsFunc(targets, isDocker) {
		return nothing
	}
	vm := scanner.DockerVM()
	if vm == nil {
		return nothing
	}
	before := vm.Usage()
	return func(done []model.CleanItemOutcome) {
		var expected int64
		var docker []int
		for i, item := range targets {
			if isDocker(item) && done[i].Success {
				docker = append(docker, i)
				expected += done[i].ReclaimedBytes
			}
		}
		if len(docker) == 0 {
			return
		}
		err := vm.Trim(before, expected)
		gained := max(before-vm.Usage(), 0)
		left := gained
		for n, i := range docker {
			share := left
			if n < len(docker)-1 && expected > 0 {
				share = int64(float64(gained) * float64(done[i].ReclaimedBytes) / float64(expected))
			}
			left -= share
			done[i].ReclaimedBytes = share
		}
		last := &done[docker[len(docker)-1]]
		if err != nil {
			last.Note = fmt.Sprintf(cfg.Tr(
				"O Docker foi limpo, mas o Colima não devolveu todo o espaço ao sistema: %v",
				"Docker was cleaned, but Colima did not give all the space back to the system: %v"), err)
		} else if gained < expected/2 {
			last.Note = cfg.Tr(
				"O Docker foi limpo, mas o Colima ainda não devolveu todo o espaço ao sistema.",
				"Docker was cleaned, but Colima has not given all the space back to the system yet.")
		}
	}
}

// safeDelete removes a cache directory or clears contents of shared container directories.
func safeDelete(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	// Never follow symlinks blindly
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(target)
	}

	// Keep certain top-level standard directories intact and only remove their children
	base := filepath.Base(target)
	keepContainer := map[string]bool{
		"DerivedData":       true,
		"Caches":            true,
		"Logs":              true,
		"iOS DeviceSupport": true,
		"Temp":              true,
	}
	if info.IsDir() && keepContainer[base] {
		entries, err := os.ReadDir(target)
		if err != nil {
			return err
		}
		var firstErr error
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(target, e.Name())); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	}

	return os.RemoveAll(target)
}

// saveWorktreePatch writes every change and untracked file to a patch that `git apply` restores.
// On any error it leaves no patch behind.
func saveWorktreePatch(cfg model.Settings, item model.CleanupItem) (patchPath string, err error) {
	patchDir := platform.ExpandPath(cfg.PatchBackupDir)
	if patchDir == "" {
		patchDir = filepath.Join(config.ConfigDir(), "patches")
	}
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		return "", err
	}
	safeName := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(item.Name)
	patchPath = filepath.Join(patchDir, fmt.Sprintf("%s-%s.patch", safeName, time.Now().Format("20060102-150405")))
	// O_EXCL: never overwrite an earlier backup.
	f, err := os.OpenFile(patchPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer func() {
		if err == nil {
			err = f.Sync() // it may soon be the only copy
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(f.Name())
			patchPath = ""
		}
	}()
	fmt.Fprintf(f, "# Take4Prune Worktree Backup Patch\n# Worktree: %s\n# SavedAt:  %s\n", item.Path, time.Now().Format(time.RFC3339))
	fmt.Fprintf(f, "# Not saved here: files ignored by git and the full content behind filters such as Git LFS.\n\n")

	// A temporary index lets `git add` include untracked files without touching the worktree's own.
	index := patchPath + ".index"
	defer os.Remove(index)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	git := func(stdout io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = item.Path
		cmd.Env = append(os.Environ(), "PATH="+platform.CommonEnvPATH(), "GIT_INDEX_FILE="+index)
		var stderr strings.Builder
		cmd.Stdout, cmd.Stderr = stdout, &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
		return nil
	}
	if git(nil, "rev-parse", "--verify", "HEAD") == nil { // a repository without commits has no HEAD
		if err := git(nil, "read-tree", "HEAD"); err != nil {
			return "", err
		}
	}
	if err := git(nil, "add", "-A"); err != nil {
		return "", err
	}
	var files strings.Builder
	if err := git(&files, "ls-files", "-s", "-z"); err != nil {
		return "", err
	}
	if scanner.HasNestedRepo(item.Path, files.String()) {
		return "", errors.New(cfg.Tr("há outro repositório git dentro dele, que o .patch não inclui", "it contains another git repository, which the .patch cannot include"))
	}
	return patchPath, git(f, "diff", "--cached", "--binary", "--no-color", "--no-ext-diff", "--no-textconv", "-U3", "--src-prefix=a/", "--dst-prefix=b/")
}

// AppendAuditLog records a run in history.jsonl.
func AppendAuditLog(res model.CleanResult) {
	_ = os.MkdirAll(config.ConfigDir(), 0o755)
	f, err := os.OpenFile(config.HistoryPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := json.Marshal(res)
	if err != nil {
		return
	}
	_, _ = f.Write(append(data, '\n'))
}
