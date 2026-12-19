package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
)

// ScanOldProjects finds top-level project repositories untouched for >= OldProjectDays (default 90 days).
// Always classified as Review and moved to Trash (never permanently deleted).
func ScanOldProjects(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatOldProjects,
		Title:       "Old projects",
		Description: "Repositories and projects you haven't modified in months.",
		Icon:        "clock.arrow.circlepath",
		Order:       10,
		Available:   true,
	}

	oldDays := cfg.OldProjectDays
	if oldDays <= 0 {
		oldDays = 90
	}
	cutoff := time.Now().Add(-time.Duration(oldDays) * 24 * time.Hour)
	seen := map[string]bool{}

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
			fullPath := filepath.Join(expanded, e.Name())
			if seen[fullPath] || IsExcluded(fullPath, cfg.ExcludePaths) {
				continue
			}
			// Only consider directories that look like a software project
			if !isProjectDir(fullPath) {
				continue
			}
			seen[fullPath] = true

			lastMod := LatestActivityTime(fullPath)
			if lastMod.IsZero() || lastMod.After(cutoff) {
				continue
			}

			size := DirSizeBounded(fullPath, 2*time.Second)
			if size < 25*1024*1024 { // Only surface old projects >= 25 MB
				continue
			}
			daysOld := int(time.Since(lastMod).Hours() / 24)
			t := lastMod

			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatOldProjects, fullPath),
				CategoryID:   model.CatOldProjects,
				Name:         e.Name(),
				Subtitle:     fmt.Sprintf("Untouched %d days · %s", daysOld, FriendlyPath(expanded)),
				Path:         fullPath,
				SizeBytes:    size,
				Safety:       model.SafetyReview,
				Action:       model.ActionTrashPath,
				Reason:       fmt.Sprintf("Project hasn't been touched for %d days.", daysOld),
				Recreation:   "Moves to Trash until emptied; check that your work is pushed to a git remote.",
				LastModified: &t,
			})
		}
	}

	return cat
}

func isProjectDir(dir string) bool {
	markers := []string{".git", "package.json", "Cargo.toml", "go.mod", "pyproject.toml", "Package.swift", "pom.xml", "build.gradle"}
	for _, m := range markers {
		if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
			return true
		}
	}
	return false
}
