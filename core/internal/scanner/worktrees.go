package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

type agentWorktreeRoot struct {
	source string
	path   string
}

type discoveredWorktree struct {
	source string
	name   string
	path   string
}

// ScanWorktrees finds AI coding agent worktrees (Claude, Codex, Cursor, Conductor, T3, Antigravity, Orca)
// supporting both 1-level (<root>/<wt>) and 2-level (<root>/<repo>/<wt>) directory layouts.
// Only worktrees that InspectWorktree proves clean, pushed and idle are marked Safe.
func ScanWorktrees(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatWorktrees,
		Title:       "Agent worktrees",
		Description: "Workspaces and git worktrees left behind by AI coding agents.",
		Icon:        "arrow.triangle.branch",
		Order:       1,
		Available:   true,
	}

	roots := agentWorktreeRoots(cfg)

	var candidates []discoveredWorktree
	for _, r := range roots {
		entries, err := os.ReadDir(r.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			level1 := filepath.Join(r.path, e.Name())
			if hasGitMarker(level1) {
				candidates = append(candidates, discoveredWorktree{
					source: r.source,
					name:   e.Name(),
					path:   level1,
				})
				continue
			}
			// Check 2-level layout: <root>/<project>/<worktree>/.git (used by Conductor, Cursor, Codex)
			subEntries, err := os.ReadDir(level1)
			if err != nil {
				continue
			}
			foundNested := false
			for _, sub := range subEntries {
				if !sub.IsDir() || strings.HasPrefix(sub.Name(), ".") {
					continue
				}
				level2 := filepath.Join(level1, sub.Name())
				if hasGitMarker(level2) {
					foundNested = true
					candidates = append(candidates, discoveredWorktree{
						source: r.source,
						name:   e.Name() + "/" + sub.Name(),
						path:   level2,
					})
				}
			}
			// If no nested .git repos exist, surface level1 as Review (never Safe)
			if !foundNested {
				candidates = append(candidates, discoveredWorktree{
					source: r.source,
					name:   e.Name(),
					path:   level1,
				})
			}
		}
	}

	seen := map[string]bool{}
	for _, wt := range candidates {
		if seen[wt.path] || IsExcluded(wt.path, cfg.ExcludePaths) {
			continue
		}
		seen[wt.path] = true

		size := DirSizeBounded(wt.path, 3*time.Second)
		if size < 512*1024 {
			continue
		}

		st := InspectWorktree(cfg, wt.path)
		safety := model.SafetySafe
		action := model.ActionGitWorktree
		reason := cfg.Tr("parado, sem alterações e já enviado", "idle, clean and pushed")
		recreation := cfg.Tr(
			"O branch continua no repositório; o agente pode criar outro worktree quando precisar.",
			"The branch stays in the repository; the agent can create a new worktree anytime.")
		if st.Review != "" {
			safety = model.SafetyReview
			reason = st.Review
			recreation = cfg.Tr(
				"A pasta inteira é removida, inclusive arquivos ignorados pelo git, como o .env.",
				"The whole folder is removed, including files ignored by git, such as .env.")
			if info, err := os.Lstat(filepath.Join(wt.path, ".git")); err == nil && info.IsDir() {
				recreation += cfg.Tr(" O histórico do git está nela: envie os commits antes.", " It holds the git history: push your commits first.")
			}
			if st.Unverified {
				action = model.ActionTrashPath // no git to write a patch with
				recreation += cfg.Tr(" Sem o git, não há backup em .patch.", " Without git there is no .patch backup.")
			} else if st.Dirty {
				recreation += cfg.Tr(
					" Antes, as alterações e os arquivos novos são salvos em um .patch; se isso falhar, nada é removido.",
					" First, changes and new files are saved to a .patch; if that fails, nothing is removed.")
			}
		}

		cat.Items = append(cat.Items, model.CleanupItem{
			ID:           MakeItemID(model.CatWorktrees, wt.path),
			CategoryID:   model.CatWorktrees,
			Name:         wt.name,
			Subtitle:     wt.source + " · " + reason,
			Path:         wt.path,
			SizeBytes:    size,
			Safety:       safety,
			Action:       action,
			Reason:       reason,
			Recreation:   recreation,
			LastModified: &st.LastActivity,
			HasChanges:   st.Dirty,
			RepoRoot:     st.RepoRoot,
			AgentSource:  wt.source,
		})
	}

	return cat
}

// agentWorktreeRoots lists where agents create worktrees.
func agentWorktreeRoots(cfg model.Settings) []agentWorktreeRoot {
	home := platform.HomeDir()
	roots := []agentWorktreeRoot{
		{source: "Claude Code", path: filepath.Join(home, ".claude", "worktrees")},
		{source: "Codex", path: filepath.Join(home, ".codex", "worktrees")},
		{source: "Cursor", path: filepath.Join(home, ".cursor", "worktrees")},
		{source: "T3 Code", path: filepath.Join(home, ".t3", "worktrees")},
		{source: "Conductor", path: filepath.Join(home, "conductor", "workspaces")},
		{source: "Conductor", path: filepath.Join(home, ".conductor", "workspaces")},
		{source: "Orca", path: filepath.Join(home, ".orca", "worktrees")},
		{source: "Orca", path: filepath.Join(home, "orca", "workspaces")},
		{source: "Antigravity", path: filepath.Join(home, ".gemini", "antigravity", "worktrees")},
	}

	// Also discover project-local .claude/worktrees inside configured ScanRoots
	for _, root := range cfg.ScanRoots {
		expanded := platform.ExpandPath(root)
		entries, err := os.ReadDir(expanded)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			wtDir := filepath.Join(expanded, e.Name(), ".claude", "worktrees")
			if info, err := os.Stat(wtDir); err == nil && info.IsDir() {
				roots = append(roots, agentWorktreeRoot{source: "Claude Code (" + e.Name() + ")", path: wtDir})
			}
		}
	}
	return roots
}

func hasGitMarker(dir string) bool {
	return pathExists(filepath.Join(dir, ".git"))
}

func pathExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// WorktreeState describes what removing a worktree could destroy.
type WorktreeState struct {
	Review       string // why it needs review; empty only when every check proved it safe
	Unverified   bool   // git gave no usable answer
	Dirty        bool   // has changes or untracked files that a patch can save
	RepoRoot     string // where to run `git worktree remove`
	LastActivity time.Time
}

// InspectWorktree decides whether dir is safe to remove. Any git error or doubt means review.
func InspectWorktree(cfg model.Settings, dir string) WorktreeState {
	st := WorktreeState{LastActivity: LatestActivityTime(dir)}
	st.Review = st.inspect(cfg, dir)
	return st
}

func (st *WorktreeState) inspect(cfg model.Settings, dir string) string {
	unverified := func() string {
		st.Unverified = true
		return cfg.Tr("não foi possível verificar o git", "could not verify git")
	}
	git := func(args ...string) (string, error) {
		// Without optional locks, scanning neither touches the index nor gets in the way of a running agent.
		return RunCommand(5*time.Second, dir, "git", append([]string{"--no-optional-locks"}, args...)...)
	}

	if !hasGitMarker(dir) {
		st.Unverified = true
		return cfg.Tr("pasta sem dados do git", "folder without git data")
	}
	out, err := git("rev-parse", "--show-toplevel", "--git-dir", "--git-common-dir")
	paths := strings.Split(strings.TrimSpace(out), "\n")
	if err != nil || len(paths) != 3 {
		return unverified()
	}
	for i, p := range paths {
		if !filepath.IsAbs(p) {
			paths[i] = filepath.Join(dir, p)
		}
	}
	gitDir, commonDir := paths[1], paths[2]
	// With a broken .git, git answers for whatever repository contains the folder.
	if !sameFile(paths[0], dir) {
		return unverified()
	}
	st.RepoRoot = commonDir // a bare repository
	if filepath.Base(commonDir) == ".git" {
		st.RepoRoot = filepath.Dir(commonDir)
	}
	// A linked worktree's .git is a file, so LatestActivityTime cannot see its metadata.
	if t := gitActivity(gitDir); t.After(st.LastActivity) {
		st.LastActivity = t
	}

	// Explicit flags, because the user's config can hide untracked files.
	status, err := git("status", "--porcelain", "-z", "--untracked-files=normal", "--ignored=traditional", "--ignore-submodules=none")
	if err != nil {
		return unverified()
	}
	files, err := git("ls-files", "-v", "-s", "-z")
	if err != nil {
		return unverified()
	}
	ignored := ""
	for _, entry := range strings.Split(status, "\x00") {
		if p, ok := strings.CutPrefix(entry, "!! "); ok {
			full := filepath.Join(dir, p)
			if ignored == "" && (!isRegenerable(full) || holdsRepo(full)) {
				ignored = p
			}
		} else if entry != "" {
			st.Dirty = true
		}
	}
	for _, entry := range strings.Split(files, "\x00") {
		// Lowercase (assume-unchanged) and S (skip-worktree) hide edits from git status.
		if entry != "" && (entry[0] == 'S' || entry[0] >= 'a' && entry[0] <= 'z') {
			st.Dirty = true
		}
	}

	if sameFile(gitDir, commonDir) {
		return cfg.Tr("repositório independente", "standalone repository")
	}
	if st.Dirty {
		return cfg.Tr("alterações ou arquivos fora de commit", "uncommitted changes or files")
	}
	if ignored != "" {
		return cfg.Tr("arquivo ignorado pelo git: ", "file ignored by git: ") + ignored
	}
	if HasNestedRepo(dir, files) {
		return cfg.Tr("contém outro repositório git", "contains another git repository")
	}
	if pathExists(filepath.Join(gitDir, "locked")) {
		return cfg.Tr("bloqueado com git worktree lock", "locked with git worktree lock")
	}
	for _, name := range []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG"} {
		if pathExists(filepath.Join(gitDir, name)) {
			return cfg.Tr("operação do git pela metade", "unfinished git operation")
		}
	}

	out, err = git("rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return unverified()
	}
	if n := strings.TrimSpace(out); n != "0" {
		return cfg.Tr("commits não enviados: ", "unpushed commits: ") + n
	}
	// Commits made on a detached HEAD and left behind live only in this worktree's reflog.
	// Those also in the branch's reflog (amends, resets) survive the removal.
	log, err := git("log", "-g", "--format=%H", "HEAD")
	if err != nil {
		return unverified()
	}
	branchLog := ""
	if branch, err := git("symbolic-ref", "-q", "HEAD"); err == nil {
		if branchLog, err = git("log", "-g", "--format=%H", strings.TrimSpace(branch)); err != nil {
			return unverified()
		}
	}
	args := []string{"rev-list", "--count"}
	for _, sha := range strings.Fields(log) {
		if !strings.Contains(branchLog, sha) {
			args = append(args, sha)
		}
	}
	if len(args) > 2 {
		out, err = git(append(args, "--not", "--branches", "--tags", "--remotes")...)
		if err != nil {
			return unverified()
		}
		if n := strings.TrimSpace(out); n != "0" {
			return cfg.Tr("commits fora de qualquer branch: ", "commits outside any branch: ") + n
		}
	}

	days := cfg.WorktreeAutoDays
	if days <= 0 {
		days = 7
	}
	days = min(days, 36500) // a larger value would overflow time.Duration
	idle := max(time.Duration(days)*24*time.Hour, time.Duration(cfg.WorktreeRecentHours)*time.Hour)
	if st.LastActivity.IsZero() || time.Since(st.LastActivity) < idle {
		return fmt.Sprintf(cfg.Tr("usado há menos de %d dia(s)", "used less than %d day(s) ago"), int(idle.Hours()+23)/24)
	}
	return ""
}

func sameFile(a, b string) bool {
	ai, errA := os.Stat(a)
	bi, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ai, bi)
}

// HasNestedRepo reports whether `git ls-files -s -z` output has a gitlink checked out under dir.
func HasNestedRepo(dir, files string) bool {
	for _, entry := range strings.Split(files, "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		if strings.Contains(meta, "160000 ") && hasGitMarker(filepath.Join(dir, path)) {
			return true
		}
	}
	return false
}

// isRegenerable accepts only what the other categories already treat as recreated by tools.
func isRegenerable(p string) bool {
	name := filepath.Base(p)
	switch name {
	case "node_modules", ".DS_Store":
		return true
	case ".venv", "venv":
		return pathExists(filepath.Join(p, "pyvenv.cfg"))
	}
	for _, rule := range buildRules {
		if name == rule.dirName && !holdsBuilderInstallers(p) && (rule.markerFile == "" || pathExists(filepath.Join(filepath.Dir(p), rule.markerFile))) {
			return true
		}
	}
	return false
}

// NotSafeNow re-checks an item that a scan marked safe, since that scan may be old.
// It returns why the item no longer qualifies, or "" if it still does.
func NotSafeNow(cfg model.Settings, item model.CleanupItem) string {
	if touchesExcluded(item.Path, cfg.ExcludePaths) {
		return cfg.Tr("está na lista de ignorados ou contém um item dela", "it is on the ignored list or contains something that is")
	}
	switch item.CategoryID {
	case model.CatWorktrees:
		return InspectWorktree(cfg, item.Path).Review
	case model.CatNodeModules, model.CatDevRuntimes, model.CatBuildOutput:
		if linkedWorktree(filepath.Dir(item.Path)) != "" && projectActivity(filepath.Dir(item.Path)).After(idleLimit(cfg)) {
			return cfg.Tr("o worktree voltou a ser usado", "the worktree is in use again")
		}
		return userFilesIn(cfg, item.Path)
	case model.CatElectronCaches:
		if open, ok := chromiumAppOpen(item.Path); open {
			return appIsOpen(cfg)
		} else if !ok {
			return cfg.Tr("não foi possível saber se o app está aberto", "could not tell whether the app is open")
		}
	case model.CatAppCaches:
		if hasLocalHistory(item.Path) {
			return cfg.Tr("contém o Histórico Local da IDE", "it contains the IDE's Local History")
		}
		if IsExcluded(item.Path, platform.ReviewCacheDirs()) {
			return cfg.Tr("pode guardar dados seus", "it may hold your data")
		}
	case model.CatDocker:
		if item.ID == MakeItemID(model.CatDocker, "docker:containers") {
			return cfg.Tr("containers parados podem guardar dados", "stopped containers may hold data")
		}
	}
	return ""
}
