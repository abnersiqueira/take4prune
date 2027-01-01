package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// builderMarker is the file electron-builder leaves in its output folder.
const builderMarker = "builder-debug.yml"

var (
	builderPackage  = regexp.MustCompile(`(?i)\.(dmg|zip|pkg|exe|msi|appx|appimage|deb|rpm|snap|flatpak|pacman|7z|tar\.gz|tar\.xz)$`)
	builderSidecar  = regexp.MustCompile(`(?i)\.(blockmap|sha256|sha512|sig|asc)$`)
	fileVersion     = regexp.MustCompile(`(?:^|[^0-9.])(\d+\.\d+\.\d+(?:-(?:alpha|beta|rc|next|canary|nightly|dev|pre|preview)(?:[.-]?\d+)*)?)(?:[^0-9]|$)`)
	manifestVersion = regexp.MustCompile(`(?m)^version:\s*['"]?([^'"\s]+)`)
	manifestFile    = regexp.MustCompile(`(?m)^\s*(?:-\s*)?(?:url|path):\s*['"]?([^'"\r\n]+)`)
)

// oldBuilderVersions offers, for each electron-builder output folder that git ignores, the installers of
// every version below the newest one.
func oldBuilderVersions(cfg model.Settings) []model.CleanupItem {
	var items []model.CleanupItem
	seen := map[string]bool{}
	walkProjectDirs(cfg, 5*time.Second, func(p, name string) error {
		if name == ".git" || name == "node_modules" || name == ".venv" || name == "Library" {
			return filepath.SkipDir
		}
		if seen[p] || !pathExists(filepath.Join(p, builderMarker)) {
			return nil
		}
		seen[p] = true
		items = append(items, builderVersionItems(cfg, p)...)
		return filepath.SkipDir
	})
	return items
}

func builderVersionItems(cfg model.Settings, dir string) []model.CleanupItem {
	if _, err := RunCommand(5*time.Second, dir, "git", "check-ignore", "-q", "."); err != nil || !pathExists(filepath.Join(dir, builderMarker)) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type release struct{ product, version string }
	byRelease := map[release][]string{}
	newest := map[string]string{} // by product
	for _, e := range entries {
		name := builderSidecar.ReplaceAllString(e.Name(), "")
		m := fileVersion.FindStringSubmatchIndex(name)
		if !e.Type().IsRegular() || m == nil || !builderPackage.MatchString(name) {
			continue
		}
		r := release{productKey(name[:m[2]]), name[m[2]:m[3]]}
		byRelease[r] = append(byRelease[r], e.Name())
		if newest[r.product] == "" || compareVersions(r.version, newest[r.product]) > 0 {
			newest[r.product] = r.version
		}
	}

	var items []model.CleanupItem
	for r, files := range byRelease {
		version, newest := r.version, newest[r.product]
		if compareVersions(version, newest) >= 0 {
			continue
		}
		manifests, ok := manifestsOf(dir, entries, version, files)
		if !ok {
			continue
		}
		var size, largest int64
		var main string
		var newestFile time.Time
		paths := []string{}
		skip := false
		for _, name := range append(files, manifests...) {
			p := filepath.Join(dir, name)
			info, err := os.Lstat(p)
			if err != nil || touchesExcluded(p, cfg.ExcludePaths) {
				skip = true
				break
			}
			paths = append(paths, p)
			used := platform.FileUsage(info)
			size += used
			if used >= largest {
				main, largest = p, used
			}
			if info.ModTime().After(newestFile) {
				newestFile = info.ModTime()
			}
		}
		if skip || size < 5*1024*1024 {
			continue
		}
		recreation := cfg.Tr(
			"Gere de novo a partir do código dessa versão. Guarde o que você ainda distribui.",
			"Build it again from that version's source. Keep what you still distribute.")
		if len(manifests) > 0 {
			recreation = fmt.Sprintf(cfg.Tr(
				"É a última versão de algum sistema ou canal: o %s aponta para ela e sai junto. ",
				"It is the latest version for some system or channel: %s points to it and goes too. "), strings.Join(manifests, ", ")) + recreation
		}
		slices.Sort(paths)
		items = append(items, model.CleanupItem{
			ID:           MakeItemID(model.CatInstallers, dir+"::"+r.product+"::"+version),
			CategoryID:   model.CatInstallers,
			Kind:         kindInstaller,
			Name:         projectOf(dir) + " " + version,
			Subtitle:     fmt.Sprintf(cfg.Tr("%d arquivo(s) · mais nova: %s · %s", "%d file(s) · newest: %s · %s"), len(paths), newest, FriendlyPath(dir)),
			Path:         main,
			Paths:        paths,
			SizeBytes:    size,
			Safety:       model.SafetyReview,
			Action:       model.ActionTrashPaths,
			Reason:       cfg.Tr("Instaladores de uma versão anterior.", "Installers of an earlier version."),
			Recreation:   recreation,
			LastModified: &newestFile,
		})
	}
	return items
}

// productKey makes "My App Setup 1.0.0.exe", "My App-1.0.0.dmg" and "my-app_1.0.0_amd64.deb" the same product.
func productKey(prefix string) string {
	key := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '_' || r == '.' {
			return -1
		}
		return r
	}, strings.ToLower(prefix))
	for _, suffix := range []string{"setup", "portable", "installer"} {
		key = strings.TrimSuffix(key, suffix)
	}
	return key
}

// manifestsOf returns the update manifests (latest*.yml) of a version, which would point to nothing once its
// files are gone. ok is false when one also lists a file that stays.
func manifestsOf(dir string, entries []os.DirEntry, version string, files []string) (manifests []string, ok bool) {
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".yml" || e.Name() == builderMarker {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, false
		}
		listed, gone := 0, 0
		for _, m := range manifestFile.FindAllStringSubmatch(string(data), -1) {
			name := strings.TrimSpace(m[1])
			if slices.Contains(files, name) {
				gone++
			} else if pathExists(filepath.Join(dir, name)) {
				listed++
			}
		}
		m := manifestVersion.FindStringSubmatch(string(data))
		if gone == 0 && (m == nil || m[1] != version) {
			continue
		}
		if listed > 0 {
			return nil, false
		}
		manifests = append(manifests, e.Name())
	}
	return manifests, true
}

// projectOf names the closest folder above dir with a package.json.
func projectOf(dir string) string {
	for d := filepath.Dir(dir); d != filepath.Dir(d); d = filepath.Dir(d) {
		if pathExists(filepath.Join(d, "package.json")) {
			return filepath.Base(d)
		}
	}
	return filepath.Base(filepath.Dir(dir))
}

// holdsBuilderInstallers reports whether dir, or a folder right inside it, is electron-builder output.
func holdsBuilderInstallers(dir string) bool {
	direct, _ := filepath.Glob(filepath.Join(dir, builderMarker))
	nested, _ := filepath.Glob(filepath.Join(dir, "*", builderMarker))
	return len(direct)+len(nested) > 0
}
