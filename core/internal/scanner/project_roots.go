package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// walkProjectDirs visits the folders where projects live: the configured roots, then the ones where agents keep
// worktrees and projects. visit returns filepath.SkipDir to stay out of a folder.
func walkProjectDirs(cfg model.Settings, budget time.Duration, visit func(p, name string) error) {
	agents := []string{filepath.Join(platform.HomeDir(), ".t3", "projects")}
	for _, r := range agentWorktreeRoots(cfg) {
		agents = append(agents, r.path)
	}
	for _, roots := range [][]string{cfg.ScanRoots, agents} {
		// Each group has its own budget, so big project folders never hide what agents left.
		deadline := time.Now().Add(budget)
		for _, root := range roots {
			expanded := platform.ExpandPath(root)
			baseDepth := strings.Count(filepath.Clean(expanded), string(os.PathSeparator))
			_ = filepath.WalkDir(expanded, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if time.Now().After(deadline) {
					return fs.SkipAll
				}
				if !d.IsDir() {
					return nil
				}
				if err := visit(p, d.Name()); err != nil {
					return err
				}
				if strings.Count(filepath.Clean(p), string(os.PathSeparator))-baseDepth > 4 {
					return filepath.SkipDir
				}
				return nil
			})
		}
	}
}

// projectActivity is LatestActivityTime, except in a linked worktree: there the whole worktree counts, because an
// agent may be working in another folder of it.
func projectActivity(dir string) time.Time {
	latest := LatestActivityTime(dir)
	if top := linkedWorktree(dir); top != "" {
		for _, t := range []time.Time{LatestActivityTime(top), gitActivity(linkedGitDir(top))} {
			if t.After(latest) {
				latest = t
			}
		}
	}
	return latest
}

// linkedWorktree returns the linked git worktree that contains dir, or "" if it is in an ordinary repository.
func linkedWorktree(dir string) string {
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if info, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			if info.Mode().IsRegular() {
				return d
			}
			return ""
		}
	}
	return ""
}

// linkedGitDir reads where a linked worktree keeps its git metadata.
func linkedGitDir(worktree string) string {
	data, _ := os.ReadFile(filepath.Join(worktree, ".git"))
	dir := strings.TrimSpace(strings.TrimPrefix(string(data), "gitdir:"))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(worktree, dir)
	}
	return dir
}

// gitActivity returns the last time git changed a worktree's metadata.
// Not logs/HEAD: git gc rewrites it in every worktree.
func gitActivity(gitDir string) time.Time {
	var latest time.Time
	for _, name := range []string{"HEAD", "index", "COMMIT_EDITMSG"} {
		if info, err := os.Stat(filepath.Join(gitDir, name)); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

// idleLimit returns when a project must have been touched for the last time to count as idle.
func idleLimit(cfg model.Settings) time.Time {
	days := cfg.IdleProjectDays
	if days <= 0 {
		days = 14
	}
	return time.Now().AddDate(0, 0, -days)
}
