package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanDevRuntimes discovers Playwright/Puppeteer/Cypress/Electron browser caches,
// idle Python virtualenvs (.venv / venv), and old unused NVM Node.js versions.
func ScanDevRuntimes(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatDevRuntimes,
		Title:       "Dev runtimes & browsers",
		Description: "Playwright/Puppeteer/Cypress binaries, idle Python .venv folders, and old Node versions.",
		Icon:        "terminal",
		Order:       7,
		Available:   true,
	}

	home := platform.HomeDir()
	var cacheTargets []struct {
		name       string
		path       string
		recreation string
	}

	switch runtime.GOOS {
	case "darwin":
		cacheTargets = append(cacheTargets,
			struct{ name, path, recreation string }{
				"Playwright browsers",
				filepath.Join(home, "Library", "Caches", "ms-playwright"),
				"Run `npx playwright install` to download browser binaries again.",
			},
			struct{ name, path, recreation string }{
				"Cypress binaries",
				filepath.Join(home, "Library", "Caches", "Cypress"),
				"Cypress downloads its binary automatically on next install.",
			},
			struct{ name, path, recreation string }{
				"Electron binary cache",
				filepath.Join(home, "Library", "Caches", "electron"),
				"Electron re-downloads prebuilt binaries on install.",
			},
			struct{ name, path, recreation string }{
				"electron-builder cache",
				filepath.Join(home, "Library", "Caches", "electron-builder"),
				"electron-builder fetches signing/packaging tools again on build.",
			},
		)
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		cacheTargets = append(cacheTargets,
			struct{ name, path, recreation string }{
				"Playwright browsers",
				filepath.Join(localAppData, "ms-playwright"),
				"Run `npx playwright install` to download browser binaries again.",
			},
			struct{ name, path, recreation string }{
				"Cypress binaries",
				filepath.Join(localAppData, "Cypress", "Cache"),
				"Cypress downloads its binary automatically on next install.",
			},
		)
	default:
		cacheDir := platform.AppCacheDir()
		cacheTargets = append(cacheTargets,
			struct{ name, path, recreation string }{
				"Playwright browsers",
				filepath.Join(cacheDir, "ms-playwright"),
				"Run `npx playwright install` to download browser binaries again.",
			},
			struct{ name, path, recreation string }{
				"Cypress binaries",
				filepath.Join(cacheDir, "Cypress"),
				"Cypress downloads its binary automatically on next install.",
			},
			struct{ name, path, recreation string }{
				"Electron binary cache",
				filepath.Join(cacheDir, "electron"),
				"Electron re-downloads prebuilt binaries on install.",
			},
		)
	}

	// Cross-platform Puppeteer cache
	cacheTargets = append(cacheTargets, struct{ name, path, recreation string }{
		"Puppeteer browsers",
		filepath.Join(home, ".cache", "puppeteer"),
		"Puppeteer downloads Chrome/Firefox again on demand.",
	})

	for _, t := range cacheTargets {
		if IsExcluded(t.path, cfg.ExcludePaths) {
			continue
		}
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		size := DirSizeBounded(t.path, 3*time.Second)
		if size < 5*1024*1024 {
			continue
		}
		cat.Items = append(cat.Items, model.CleanupItem{
			ID:         MakeItemID(model.CatDevRuntimes, t.path),
			CategoryID: model.CatDevRuntimes,
			Name:       t.name,
			Subtitle:   FriendlyPath(t.path),
			Path:       t.path,
			SizeBytes:  size,
			Safety:     model.SafetySafe,
			Action:     model.ActionDeletePath,
			Reason:     "Cached headless browser / runtime download.",
			Recreation: t.recreation,
		})
	}

	// Idle Python .venv / venv folders inside ScanRoots
	idleDays := cfg.IdleProjectDays
	if idleDays <= 0 {
		idleDays = 14
	}
	cutoff := time.Now().Add(-time.Duration(idleDays) * 24 * time.Hour)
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
			if name == ".git" || name == "node_modules" || name == "target" || name == "Library" {
				return filepath.SkipDir
			}
			if name == ".venv" || name == "venv" {
				// Confirm it's a real Python virtualenv (pyvenv.cfg)
				if _, err := os.Stat(filepath.Join(p, "pyvenv.cfg")); err != nil {
					return filepath.SkipDir
				}
				if seen[p] || IsExcluded(p, cfg.ExcludePaths) {
					return filepath.SkipDir
				}
				seen[p] = true

				parent := filepath.Dir(p)
				lastMod := LatestActivityTime(parent)
				if !lastMod.IsZero() && lastMod.After(cutoff) {
					return filepath.SkipDir
				}
				size := DirSizeBounded(p, 2*time.Second)
				if size < 10*1024*1024 {
					return filepath.SkipDir
				}
				daysIdle := int(time.Since(lastMod).Hours() / 24)
				t := lastMod
				cat.Items = append(cat.Items, model.CleanupItem{
					ID:           MakeItemID(model.CatDevRuntimes, p),
					CategoryID:   model.CatDevRuntimes,
					Name:         filepath.Base(parent) + "/" + name,
					Subtitle:     fmt.Sprintf("Idle Python venv (%d days) · %s", daysIdle, FriendlyPath(parent)),
					Path:         p,
					SizeBytes:    size,
					Safety:       model.SafetySafe,
					Action:       model.ActionDeletePath,
					Reason:       fmt.Sprintf("Python virtualenv in a project idle for %d days.", daysIdle),
					Recreation:   "Recreate anytime with `uv sync` or `python -m venv .venv && pip install -r requirements.txt`.",
					LastModified: &t,
				})
				return filepath.SkipDir
			}

			depth := strings.Count(filepath.Clean(p), string(os.PathSeparator)) - baseDepth
			if depth > 4 {
				return filepath.SkipDir
			}
			return nil
		})
	}
	reviewUserFiles(cfg, cat.Items)

	// Old NVM Node versions (keep currently active version untouched!)
	nvmDir := filepath.Join(home, ".nvm", "versions", "node")
	if entries, err := os.ReadDir(nvmDir); err == nil && len(entries) > 1 {
		activeNode := ""
		if out, err := RunCommand(2*time.Second, "", "node", "-v"); err == nil {
			activeNode = strings.TrimSpace(out)
		}
		for _, e := range entries {
			if !e.IsDir() || e.Name() == activeNode {
				continue
			}
			fullPath := filepath.Join(nvmDir, e.Name())
			if IsExcluded(fullPath, cfg.ExcludePaths) {
				continue
			}
			size := DirSizeBounded(fullPath, 1500*time.Millisecond)
			if size < 20*1024*1024 {
				continue
			}
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatDevRuntimes, fullPath),
				CategoryID: model.CatDevRuntimes,
				Name:       "Node " + e.Name() + " (nvm)",
				Subtitle:   fmt.Sprintf("Inactive version (active: %s)", activeNode),
				Path:       fullPath,
				SizeBytes:  size,
				Safety:     model.SafetyReview,
				Action:     model.ActionTrashPath,
				Reason:     "Older Node.js runtime installed via nvm (not your active default).",
				Recreation: "Reinstall anytime with `nvm install " + e.Name() + "`.",
			})
		}
	}

	return cat
}
