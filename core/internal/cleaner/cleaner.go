package cleaner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/config"
	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
	"github.com/take4/take4prune/internal/scanner"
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

	for _, item := range targets {
		outcome := cleanItem(cfg, item, req.DryRun)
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
		appendAuditLog(res)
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

	if dryRun {
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes
		return out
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

	case model.ActionGitWorktree:
		if err := ValidateTargetPath(item.Path); err != nil {
			out.Error = err.Error()
			return out
		}
		// Always re-verify git status right before deleting!
		dirty := item.HasChanges
		if statusOut, err := scanner.RunCommand(3*time.Second, item.Path, "git", "status", "--porcelain"); err == nil {
			if strings.TrimSpace(statusOut) != "" {
				dirty = true
			}
		}
		if dirty {
			patchPath, err := saveWorktreePatch(cfg, item)
			if err != nil {
				out.Error = fmt.Sprintf("could not save backup patch, so nothing was removed: %v", err)
				return out
			}
			out.PatchPath = patchPath
		}

		// Try native git worktree remove first if repoRoot is known
		removed := false
		if item.RepoRoot != "" && scanner.CommandExists("git") {
			if _, err := scanner.RunCommand(15*time.Second, item.RepoRoot, "git", "worktree", "remove", "--force", item.Path); err == nil {
				removed = true
			}
		}
		if !removed {
			if dirty {
				dest, err := platform.MoveToTrash(item.Path)
				if err != nil {
					out.Error = err.Error()
					return out
				}
				out.TrashedTo = dest
			} else {
				if err := os.RemoveAll(item.Path); err != nil {
					out.Error = err.Error()
					return out
				}
			}
		}
		out.Success = true
		out.ReclaimedBytes = item.SizeBytes

	case model.ActionCommand, model.ActionGitGC:
		if len(item.Command) == 0 {
			out.Error = "missing command specification"
			return out
		}
		bin := filepath.Base(item.Command[0])
		if !allowedBinaries[bin] {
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

func saveWorktreePatch(cfg model.Settings, item model.CleanupItem) (string, error) {
	patchDir := platform.ExpandPath(cfg.PatchBackupDir)
	if patchDir == "" {
		patchDir = filepath.Join(config.ConfigDir(), "patches")
	}
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Take4Prune Worktree Backup Patch\n"))
	b.WriteString(fmt.Sprintf("# Worktree: %s\n", item.Path))
	b.WriteString(fmt.Sprintf("# SavedAt:  %s\n\n", time.Now().Format(time.RFC3339)))

	statusOut, err := scanner.RunCommand(5*time.Second, item.Path, "git", "status", "--porcelain")
	if err != nil {
		return "", err
	}
	b.WriteString("# git status --porcelain:\n")
	for _, line := range strings.Split(strings.TrimSpace(statusOut), "\n") {
		b.WriteString("#   " + line + "\n")
	}
	b.WriteString("\n")

	diffOut, err := scanner.RunCommand(10*time.Second, item.Path, "git", "diff", "HEAD")
	if err != nil {
		// Fallback to unstaged diff if HEAD doesn't exist yet
		diffOut, _ = scanner.RunCommand(10*time.Second, item.Path, "git", "diff")
	}
	b.WriteString(diffOut)

	safeName := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(item.Name)
	fileName := fmt.Sprintf("%s-%s.patch", safeName, time.Now().Format("20060102-150405"))
	patchPath := filepath.Join(patchDir, fileName)
	if err := os.WriteFile(patchPath, []byte(b.String()), 0o600); err != nil {
		return "", err
	}
	return patchPath, nil
}

func appendAuditLog(res model.CleanResult) {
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
