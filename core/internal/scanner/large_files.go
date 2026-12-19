package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
)

// ScanLargeFiles locates large user files (>= LargeFileMinMB) in Downloads, Desktop, Documents, Movies.
// Large files are ALWAYS classified as Review and moved to Trash when cleaned.
func ScanLargeFiles(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatLargeFiles,
		Title:       "Large files",
		Description: "Large archives, installers, videos, and disk images in your user folders.",
		Icon:        "doc.zipper",
		Order:       3,
		Available:   true,
	}

	minBytes := cfg.LargeFileMinMB * 1024 * 1024
	if minBytes <= 0 {
		minBytes = 250 * 1024 * 1024
	}

	seen := map[string]bool{}
	skipDirs := map[string]bool{
		"node_modules": true,
		".git":         true,
		".venv":        true,
		"Library":      true,
		".Trash":       true,
	}

	deadline := time.Now().Add(4 * time.Second)
	for _, dir := range platform.LargeFileScanDirs() {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		baseDepth := strings.Count(filepath.Clean(dir), string(os.PathSeparator))
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if time.Now().After(deadline) {
				return fs.SkipAll
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if skipDirs[name] || (p != dir && strings.HasPrefix(name, ".")) {
					return filepath.SkipDir
				}
				// Skip macOS .app / .photoslibrary bundles as directories
				if strings.HasSuffix(name, ".app") || strings.HasSuffix(name, ".photoslibrary") || strings.HasSuffix(name, ".vmwarevm") {
					return filepath.SkipDir
				}
				depth := strings.Count(filepath.Clean(p), string(os.PathSeparator)) - baseDepth
				if depth > 4 {
					return filepath.SkipDir
				}
				return nil
			}
			if seen[p] || IsExcluded(p, cfg.ExcludePaths) {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() < minBytes {
				return nil
			}
			seen[p] = true
			mod := info.ModTime()
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatLargeFiles, p),
				CategoryID:   model.CatLargeFiles,
				Name:         d.Name(),
				Subtitle:     FriendlyPath(filepath.Dir(p)),
				Path:         p,
				SizeBytes:    info.Size(),
				Safety:       model.SafetyReview,
				Action:       model.ActionTrashPath,
				Reason:       "Large user file — always review before removing.",
				Recreation:   "Moves to Trash so you can restore it until you empty the Trash.",
				LastModified: &mod,
			})
			return nil
		})
	}

	return cat
}
