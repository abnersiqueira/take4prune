package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanAppCaches discovers safe application caches across macOS, Linux, and Windows.
func ScanAppCaches(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatAppCaches,
		Title:       "App caches",
		Description: "Temporary files and caches apps automatically rebuild.",
		Icon:        "app.badge.checkmark",
		Order:       2,
		Available:   true,
	}

	// Build set of package & dev runtime cache paths so we never double-count them in App Caches
	pkgPaths := map[string]bool{}
	for _, t := range platform.PackageCacheTargets() {
		pkgPaths[filepath.Clean(t.Path)] = true
	}
	skipByName := map[string]bool{
		"ms-playwright":    true,
		"Cypress":          true,
		"electron":         true,
		"electron-builder": true,
		"puppeteer":        true,
	}

	protected := platform.ProtectedCachePrefixes()
	cacheDir := platform.AppCacheDir()
	if entries, err := os.ReadDir(cacheDir); err == nil {
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || skipByName[name] {
				continue
			}
			fullPath := filepath.Join(cacheDir, name)
			if pkgPaths[filepath.Clean(fullPath)] || IsExcluded(fullPath, cfg.ExcludePaths) {
				continue
			}
			skip := false
			for _, prefix := range protected {
				if strings.HasPrefix(name, prefix) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}

			size := DirSizeBounded(fullPath, 2*time.Second)
			if size < 5*1024*1024 { // Only surface app caches >= 5 MB
				continue
			}
			info, _ := e.Info()
			var modTime *time.Time
			if info != nil {
				t := info.ModTime()
				modTime = &t
			}

			safety, action := model.SafetySafe, model.ActionDeletePath
			recreation := "The app recreates this cache automatically when needed."
			if hasLocalHistory(fullPath) {
				safety, action = model.SafetyReview, model.ActionTrashPath
				recreation = cfg.Tr(
					"Contém o Histórico Local da IDE, que pode ter a única cópia de código não salvo em commit.",
					"Contains the IDE's Local History, maybe the only copy of uncommitted code.")
			} else if IsExcluded(fullPath, platform.ReviewCacheDirs()) {
				safety, action = model.SafetyReview, model.ActionTrashPath
				recreation = cfg.Tr(
					"Pode ter trabalho aberto ou arquivos de recuperação de algum programa.",
					"May hold a program's open work or recovery files.")
			}

			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatAppCaches, fullPath),
				CategoryID:   model.CatAppCaches,
				Name:         name,
				Subtitle:     FriendlyPath(fullPath),
				Path:         fullPath,
				SizeBytes:    size,
				Safety:       safety,
				Action:       action,
				Reason:       "Application cache directory.",
				Recreation:   recreation,
				LastModified: modTime,
			})
		}
	}

	// Scan high-impact OS-specific developer app caches (VS Code, Cursor, Claude VM bundles, Logs)
	for _, target := range platform.ExtraAppCacheTargets(cfg) {
		if IsExcluded(target.Path, cfg.ExcludePaths) {
			continue
		}
		if _, err := os.Stat(target.Path); err != nil {
			continue
		}
		size := DirSizeBounded(target.Path, 2*time.Second)
		if size < 5*1024*1024 {
			continue
		}
		action := model.ActionDeletePath
		if target.Safety == model.SafetyReview {
			action = model.ActionTrashPath
		}
		cat.Items = append(cat.Items, model.CleanupItem{
			ID:         MakeItemID(model.CatAppCaches, target.Path),
			CategoryID: model.CatAppCaches,
			Name:       target.Name,
			Subtitle:   target.Subtitle,
			Path:       target.Path,
			SizeBytes:  size,
			Safety:     target.Safety,
			Action:     action,
			Reason:     target.Reason,
			Recreation: target.Recreation,
		})
	}

	return cat
}

// hasLocalHistory detects JetBrains and Android Studio caches, which also store Local History:
// in <dir>/<version>/LocalHistory or, for older versions, <dir>/LocalHistory.
func hasLocalHistory(dir string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() == "LocalHistory" || pathExists(filepath.Join(dir, e.Name(), "LocalHistory")) {
			return true
		}
	}
	return false
}
