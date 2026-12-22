package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanGitDebris finds repositories with large loose/unpacked .git/objects or stale tmp pack files
// that can be safely compacted with `git gc`.
func ScanGitDebris(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatGitDebris,
		Title:       "Git debris",
		Description: "Unpacked loose git objects and bloated .git directories that can be compacted.",
		Icon:        "chevron.left.forwardslash.chevron.right",
		Order:       9,
		Available:   CommandExists("git"),
	}
	if !cat.Available {
		return cat
	}

	deadline := time.Now().Add(4 * time.Second)
	seen := map[string]bool{}

	for _, root := range cfg.ScanRoots {
		expanded := platform.ExpandPath(root)
		if _, err := os.Stat(expanded); err != nil {
			continue
		}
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
			name := d.Name()
			if name == "node_modules" || name == "target" || name == ".venv" || name == "Library" {
				return filepath.SkipDir
			}
			if name == ".git" {
				repoDir := filepath.Dir(p)
				if seen[repoDir] || IsExcluded(repoDir, cfg.ExcludePaths) {
					return filepath.SkipDir
				}
				seen[repoDir] = true

				// Measure loose objects (2-char hex subdirectories inside .git/objects)
				objectsDir := filepath.Join(p, "objects")
				entries, err := os.ReadDir(objectsDir)
				if err != nil {
					return filepath.SkipDir
				}
				var looseBytes int64
				var looseDirs int
				for _, e := range entries {
					n := e.Name()
					if e.IsDir() && len(n) == 2 && n != "in" {
						looseDirs++
						looseBytes += DirSizeBounded(filepath.Join(objectsDir, n), 300*time.Millisecond)
					}
				}
				if looseBytes >= 15*1024*1024 {
					cat.Items = append(cat.Items, model.CleanupItem{
						ID:         MakeItemID(model.CatGitDebris, repoDir),
						CategoryID: model.CatGitDebris,
						Name:       filepath.Base(repoDir) + " (.git)",
						Subtitle:   fmt.Sprintf("%d loose object shards · %s", looseDirs, FriendlyPath(repoDir)),
						Path:       p,
						RepoRoot:   repoDir,
						WorkingDir: repoDir,
						SizeBytes:  looseBytes,
						Safety:     model.SafetySafe,
						Action:     model.ActionGitGC,
						Command:    []string{"git", "gc"},
						Reason:     "Loose git objects can be safely compressed into packfiles without losing history.",
						Recreation: "All commits, branches, and tags stay intact; only unreachable objects older than git's own grace period are pruned.",
					})
				}
				return filepath.SkipDir
			}

			depth := strings.Count(filepath.Clean(p), string(os.PathSeparator)) - baseDepth
			if depth > 3 {
				return filepath.SkipDir
			}
			return nil
		})
	}

	return cat
}
