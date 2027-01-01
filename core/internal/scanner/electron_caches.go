package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// chromiumCaches are the only folders of a Chromium profile that are ever offered. files are names that
// Chromium itself creates inside: an app may keep its own data in a folder with the same name.
var chromiumCaches = []struct {
	rel   string
	label string
	files []string
}{
	{"Code Cache", "Code Cache", []string{"js", "wasm"}},
	{"GPUCache", "GPU Cache", []string{"data_0"}},
	{filepath.Join("Cache", "Cache_Data"), "HTTP Cache", nil},
	{"Cache", "HTTP Cache", []string{"data_0"}}, // the layout before Cache_Data
	{filepath.Join("Service Worker", "CacheStorage"), "Service Worker Cache", nil},
	{"DawnGraphiteCache", "GPU Shader Cache", []string{"data_0"}},
	{"DawnWebGPUCache", "WebGPU Cache", []string{"data_0"}},
}

// ScanElectronCaches finds the caches of every Electron app and Chromium browser by the structure of their data
// folder. Apps that are open go to Review, and the clean refuses them until they quit.
func ScanElectronCaches(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:    model.CatElectronCaches,
		Title: "Electron & browser caches",
		Description: cfg.Tr(
			"Code Cache, GPUCache e Service Worker de apps Electron e navegadores.",
			"Code Cache, GPUCache, and Service Worker bloat in Electron apps and browsers."),
		Icon:      "globe",
		Order:     3,
		Available: true,
	}

	type app struct{ name, base, dir string }
	var apps []app
	for _, base := range chromiumBases() {
		for _, dir := range chromiumDirs(base, 3) {
			rel, _ := filepath.Rel(base, dir)
			apps = append(apps, app{chromiumAppName(rel), base, dir})
		}
	}
	if len(apps) == 0 {
		return cat
	}
	open, known := openFiles()

	for _, app := range apps {
		safety, recreation := model.SafetySafe, cfg.Tr("O app recria quando abrir de novo.", "Rebuilt automatically next time the app opens.")
		if !known {
			safety, recreation = model.SafetyReview, cfg.Tr("Feche o app antes de limpar.", "Quit the app before cleaning.")
		} else if anyInside(open, app.dir) {
			safety, recreation = model.SafetyReview, cfg.Tr(
				"O app está aberto. Feche-o antes: com ele aberto, nada é removido.",
				"The app is open. Quit it first: nothing is removed while it is open.")
		}
		for _, profile := range chromiumProfiles(app.dir) {
			name := app.name
			if filepath.Dir(profile) == app.dir { // a browser profile; partition names are long ids
				name += " (" + filepath.Base(profile) + ")"
			}
			for _, cache := range chromiumCaches {
				p := filepath.Join(profile, cache.rel)
				if IsExcluded(p, cfg.ExcludePaths) || !isChromiumCache(p, cache.files) {
					continue
				}
				shown, _ := filepath.Rel(app.base, p) // the row has no room for the full path
				size := DirSizeBounded(p, 1500*time.Millisecond)
				if size < 10*1024*1024 { // >= 10 MB
					continue
				}
				cat.Items = append(cat.Items, model.CleanupItem{
					ID:         MakeItemID(model.CatElectronCaches, p),
					CategoryID: model.CatElectronCaches,
					Name:       name + " · " + cache.label,
					Subtitle:   shown,
					Path:       p,
					SizeBytes:  size,
					Safety:     safety,
					Action:     model.ActionDeletePath,
					Reason:     cfg.Tr("Cache temporário do Chromium.", "Transient Chromium/Electron cache directory."),
					Recreation: recreation,
				})
			}
		}
	}

	return cat
}

// chromiumBases lists where apps keep their data folders.
func chromiumBases() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{filepath.Join(platform.HomeDir(), "Library", "Application Support")}
	case "windows":
		return []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")}
	}
	return []string{filepath.Join(platform.HomeDir(), ".config")}
}

// chromiumDirs finds the data folders of Chromium apps up to depth levels below dir.
func chromiumDirs(dir string, depth int) []string {
	if !filepath.IsAbs(dir) {
		return nil
	}
	var found []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if !e.IsDir() {
			continue
		}
		if isChromiumDir(p) {
			found = append(found, p)
		} else if depth > 1 {
			found = append(found, chromiumDirs(p, depth-1)...)
		}
	}
	return found
}

// isChromiumDir recognizes a data folder by files that Chromium always creates.
func isChromiumDir(dir string) bool {
	if pathExists(filepath.Join(dir, "Local State")) {
		return true
	}
	return pathExists(filepath.Join(dir, "Local Storage", "leveldb")) &&
		(pathExists(filepath.Join(dir, "Cookies")) || pathExists(filepath.Join(dir, "Network", "Cookies")) || pathExists(filepath.Join(dir, "Preferences")))
}

// chromiumProfiles returns dir itself, the sessions Electron apps keep in Partitions, and browser profiles.
func chromiumProfiles(dir string) []string {
	profiles := []string{dir}
	partitions, _ := os.ReadDir(filepath.Join(dir, "Partitions"))
	for _, e := range partitions {
		if e.IsDir() {
			profiles = append(profiles, filepath.Join(dir, "Partitions", e.Name()))
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && pathExists(filepath.Join(dir, e.Name(), "Preferences")) {
			profiles = append(profiles, filepath.Join(dir, e.Name()))
		}
	}
	return profiles
}

func isChromiumCache(dir string, files []string) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	return files == nil || slices.ContainsFunc(files, func(name string) bool { return pathExists(filepath.Join(dir, name)) })
}

// chromiumAppName turns "Slack", "Google/Chrome" or "com.example.app/electron" into something readable.
func chromiumAppName(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	switch strings.ToLower(parts[len(parts)-1]) {
	case "electron", "user data", "chromium", "browser", "cef_cache":
		if len(parts) > 1 {
			return parts[len(parts)-2]
		}
	}
	return parts[len(parts)-1]
}

// chromiumAppOpen reports whether the app that owns a cache is open. ok is false when it cannot tell.
func chromiumAppOpen(cache string) (open, ok bool) {
	files, ok := openFiles()
	if !ok {
		return false, false
	}
	// The outermost data folder: a browser shares it among all profiles.
	owner := cache
	for d := filepath.Dir(cache); d != filepath.Dir(d); d = filepath.Dir(d) {
		if isChromiumDir(d) {
			owner = d
		}
	}
	return anyInside(files, owner), true
}

func appIsOpen(cfg model.Settings) string {
	return cfg.Tr("o app está aberto; feche-o e tente de novo", "the app is open; quit it and try again")
}
