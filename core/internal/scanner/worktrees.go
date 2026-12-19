package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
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
// Only clean, pushed, idle worktrees are marked Safe; dirty, unpushed, recent, or uncertain ones are Review.
func ScanWorktrees(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatWorktrees,
		Title:       "Agent worktrees",
		Description: "Workspaces and git worktrees left behind by AI coding agents.",
		Icon:        "arrow.triangle.branch",
		Order:       1,
		Available:   true,
	}

	home := platform.HomeDir()
	roots := []agentWorktreeRoot{
		{source: "Claude Code", path: filepath.Join(home, ".claude", "worktrees")},
		{source: "Codex", path: filepath.Join(home, ".codex", "worktrees")},
		{source: "Cursor", path: filepath.Join(home, ".cursor", "worktrees")},
		{source: "T3 Code", path: filepath.Join(home, ".t3", "worktrees")},
		{source: "Conductor", path: filepath.Join(home, "conductor", "workspaces")},
		{source: "Conductor", path: filepath.Join(home, ".conductor", "workspaces")},
		{source: "Orca", path: filepath.Join(home, ".orca", "worktrees")},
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
	recentCutoff := time.Now().Add(-time.Duration(cfg.WorktreeRecentHours) * time.Hour)

	for _, wt := range candidates {
		if seen[wt.path] || IsExcluded(wt.path, cfg.ExcludePaths) {
			continue
		}
		seen[wt.path] = true

		size := DirSizeBounded(wt.path, 3*time.Second)
		if size < 512*1024 {
			continue
		}

		mtime := LatestActivityTime(wt.path)
		isRecent := !mtime.IsZero() && mtime.After(recentCutoff)
		gitInfo := inspectWorktreeGit(wt.path)

		safety := model.SafetySafe
		action := model.ActionGitWorktree
		reason := fmt.Sprintf("Idle %s worktree with clean git state.", wt.source)
		recreation := "The branch stays in the repository; the agent can create a new worktree anytime."
		subtitle := wt.source + " · " + FriendlyPath(wt.path)

		if !gitInfo.isGit {
			safety = model.SafetyReview
			action = model.ActionTrashPath
			reason = fmt.Sprintf("%s folder without git metadata — review before removing.", wt.source)
			recreation = "Moves to Trash so you can restore it until you empty the Trash."
			subtitle = wt.source + " · non-git workspace"
		} else if gitInfo.statusUnknown {
			safety = model.SafetyReview
			reason = "Could not verify git status — marked for review to keep your changes safe."
			recreation = "Moves to Trash or saves a patch backup before removal."
			subtitle = wt.source + " · status unverified"
		} else if gitInfo.dirty {
			safety = model.SafetyReview
			reason = fmt.Sprintf("%s worktree has uncommitted changes.", wt.source)
			recreation = "Take4Prune saves a .patch backup before removal; if backup fails, nothing is removed."
			subtitle = wt.source + " · uncommitted changes"
		} else if gitInfo.unpushedCommits > 0 {
			safety = model.SafetyReview
			reason = fmt.Sprintf("Worktree has %d unpushed commit(s).", gitInfo.unpushedCommits)
			recreation = "Review or push commits before removing this worktree."
			subtitle = fmt.Sprintf("%s · %d unpushed commit(s)", wt.source, gitInfo.unpushedCommits)
		} else if isRecent {
			safety = model.SafetyReview
			reason = fmt.Sprintf("Modified within the last %d hours — may still be active.", cfg.WorktreeRecentHours)
			recreation = "Check that no agent is currently running in this worktree."
			subtitle = wt.source + " · recently active"
		}

		t := mtime
		cat.Items = append(cat.Items, model.CleanupItem{
			ID:           MakeItemID(model.CatWorktrees, wt.path),
			CategoryID:   model.CatWorktrees,
			Name:         wt.name,
			Subtitle:     subtitle,
			Path:         wt.path,
			SizeBytes:    size,
			Safety:       safety,
			Action:       action,
			Reason:       reason,
			Recreation:   recreation,
			LastModified: &t,
			HasChanges:   gitInfo.dirty,
			RepoRoot:     gitInfo.repoRoot,
			AgentSource:  wt.source,
		})
	}

	return cat
}

func hasGitMarker(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

type worktreeGitInfo struct {
	isGit           bool
	dirty           bool
	statusUnknown   bool
	unpushedCommits int
	repoRoot        string
}

// inspectWorktreeGit checks uncommitted changes, unpushed commits, and parent git repo root.
func inspectWorktreeGit(dir string) worktreeGitInfo {
	if !hasGitMarker(dir) {
		return worktreeGitInfo{isGit: false}
	}
	info := worktreeGitInfo{isGit: true}
	if !CommandExists("git") {
		info.statusUnknown = true
		return info
	}

	out, err := RunCommand(3*time.Second, dir, "git", "status", "--porcelain")
	if err != nil {
		info.statusUnknown = true
		return info
	}
	info.dirty = strings.TrimSpace(out) != ""

	// Check unpushed commits against upstream if configured
	if revOut, err := RunCommand(2*time.Second, dir, "git", "rev-list", "--count", "@{u}..HEAD"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(revOut)); err == nil && n > 0 {
			info.unpushedCommits = n
		}
	}

	commonDir, err := RunCommand(2*time.Second, dir, "git", "rev-parse", "--git-common-dir")
	if err == nil {
		cd := strings.TrimSpace(commonDir)
		if !filepath.IsAbs(cd) {
			cd = filepath.Clean(filepath.Join(dir, cd))
		}
		if filepath.Base(cd) == ".git" {
			info.repoRoot = filepath.Dir(cd)
		}
	}
	return info
}
