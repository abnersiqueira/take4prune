package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanElectronCaches targets heavy GPUCache, Code Cache, and Service Worker CacheStorage
// inside popular Electron apps & Chromium browsers (Slack, Discord, Figma, Spotify, Notion, etc.).
func ScanElectronCaches(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatElectronCaches,
		Title:       "Electron & browser caches",
		Description: "Code Cache, GPUCache, and Service Worker bloat in Slack, Discord, Figma, Notion, and browsers.",
		Icon:        "globe",
		Order:       3,
		Available:   true,
	}

	home := platform.HomeDir()
	var baseDir string
	switch runtime.GOOS {
	case "darwin":
		baseDir = filepath.Join(home, "Library", "Application Support")
	case "windows":
		baseDir = os.Getenv("APPDATA")
	default:
		baseDir = filepath.Join(home, ".config")
	}

	apps := []string{
		"Slack",
		"discord",
		"Discord",
		"Figma",
		"Spotify",
		"Notion",
		"Linear",
		"Microsoft Teams",
		"WhatsApp",
		"Postman",
		"Insomnia",
		"Obsidian",
		"Cursor",
		"Code",
		"Windsurf",
		"Claude",
	}

	subCaches := []struct {
		rel   string
		label string
	}{
		{"Code Cache", "Code Cache"},
		{"GPUCache", "GPU Cache"},
		{"Cache", "HTTP Cache"},
		{filepath.Join("Service Worker", "CacheStorage"), "Service Worker Cache"},
		{"DawnGraphiteCache", "GPU Shader Cache"},
		{"DawnWebGPUCache", "WebGPU Cache"},
	}

	seen := map[string]bool{}
	for _, app := range apps {
		appDir := filepath.Join(baseDir, app)
		if _, err := os.Stat(appDir); err != nil {
			continue
		}
		for _, sub := range subCaches {
			p := filepath.Join(appDir, sub.rel)
			cleanP := filepath.Clean(p)
			if seen[cleanP] || IsExcluded(cleanP, cfg.ExcludePaths) {
				continue
			}
			// Avoid duplicating VS Code Cache already covered by AppCachesScanner
			if app == "Code" && sub.rel == "Cache" && runtime.GOOS == "darwin" {
				continue
			}
			if _, err := os.Stat(cleanP); err != nil {
				continue
			}
			seen[cleanP] = true

			size := DirSizeBounded(cleanP, 1500*time.Millisecond)
			if size < 10*1024*1024 { // >= 10 MB
				continue
			}
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatElectronCaches, cleanP),
				CategoryID: model.CatElectronCaches,
				Name:       app + " · " + sub.label,
				Subtitle:   FriendlyPath(cleanP),
				Path:       cleanP,
				SizeBytes:  size,
				Safety:     model.SafetySafe,
				Action:     model.ActionDeletePath,
				Reason:     "Transient Chromium/Electron cache directory.",
				Recreation: "Rebuilt automatically next time " + app + " opens.",
			})
		}
	}

	return cat
}
