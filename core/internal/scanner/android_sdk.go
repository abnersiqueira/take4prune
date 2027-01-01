package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

func androidSDKRoots() []string {
	home := platform.HomeDir()
	candidates := []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT")}
	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates, filepath.Join(home, "Library", "Android", "sdk"))
	case "windows":
		candidates = append(candidates, filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"))
	default:
		candidates = append(candidates, filepath.Join(home, "Android", "Sdk"))
	}
	for _, prefix := range []string{os.Getenv("HOMEBREW_PREFIX"), "/opt/homebrew", "/usr/local"} {
		if prefix != "" {
			candidates = append(candidates, filepath.Join(prefix, "share", "android-commandlinetools"))
		}
	}
	var roots []string
	seen := map[string]bool{}
	for _, c := range candidates {
		real, err := filepath.EvalSymlinks(c)
		if c == "" || err != nil || !filepath.IsAbs(real) || seen[real] {
			continue
		}
		seen[real] = true
		roots = append(roots, real)
	}
	return roots
}

// androidImagesInUse returns the system image of every virtual device (AVD), as written in its config.ini.
// ok is false if any device cannot be read.
func androidImagesInUse() (images []string, devices int, ok bool) {
	home := platform.HomeDir()
	// The emulator uses only one of these, but an app opened from Finder does not see the shell's variables.
	dirs := []string{os.Getenv("ANDROID_AVD_HOME"), filepath.Join(home, ".android", "avd")}
	for _, name := range []string{"ANDROID_USER_HOME", "ANDROID_EMULATOR_HOME"} {
		if v := os.Getenv(name); v != "" {
			dirs = append(dirs, filepath.Join(v, "avd"))
		}
	}
	if v := os.Getenv("ANDROID_SDK_HOME"); v != "" {
		dirs = append(dirs, filepath.Join(v, ".android", "avd"))
	}
	devicesSeen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, 0, false
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			switch filepath.Ext(e.Name()) {
			case ".avd":
				devicesSeen[p] = true
			case ".ini": // points to a device that may live somewhere else
				values, err := iniValues(p, "path")
				if err != nil || len(values) != 1 {
					return nil, 0, false
				}
				devicesSeen[filepath.Clean(values[0])] = true
			}
		}
	}
	for device := range devicesSeen {
		values, err := iniValues(filepath.Join(device, "config.ini"), "image.sysdir.")
		if err != nil || len(values) == 0 {
			return nil, 0, false
		}
		images = append(images, values...)
	}
	return images, len(devicesSeen), true
}

// iniValues returns the non-empty values of the keys that start with prefix.
func iniValues(path, prefix string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var values []string
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		// "path" must not match "path.rel", which repeats it.
		if value != "" && (key == prefix || strings.HasSuffix(prefix, ".") && strings.HasPrefix(key, prefix)) {
			values = append(values, value)
		}
	}
	return values, nil
}

// androidItems offers the system images no virtual device uses and, without any device, the emulator.
func androidItems(cfg model.Settings) []model.CleanupItem {
	roots := androidSDKRoots()
	if len(roots) == 0 {
		return nil
	}
	used, devices, ok := androidImagesInUse()
	if !ok {
		return nil
	}
	inUse := func(image string) bool { // image is system-images/<api>/<tag>/<abi>
		for _, u := range used {
			u = strings.Trim(strings.ReplaceAll(u, `\`, "/"), "/")
			if strings.HasSuffix(strings.ToLower("/"+u), strings.ToLower("/"+image)) {
				return true
			}
		}
		return false
	}

	var items []model.CleanupItem
	add := func(path, name, reason, recreation string) {
		// Only what sdkmanager installed: it can download that again, unlike an image the user built.
		if !pathExists(filepath.Join(path, "package.xml")) || touchesExcluded(path, cfg.ExcludePaths) {
			return
		}
		size := DirSizeBounded(path, 3*time.Second)
		if size < 5*1024*1024 {
			return
		}
		items = append(items, model.CleanupItem{
			ID:         MakeItemID(model.CatDevRuntimes, path),
			CategoryID: model.CatDevRuntimes,
			Kind:       kindAndroid,
			Name:       name,
			Subtitle:   reason + " · " + FriendlyPath(path),
			Path:       path,
			SizeBytes:  size,
			Safety:     model.SafetyReview,
			Action:     model.ActionTrashPath,
			Reason:     reason,
			Recreation: recreation,
		})
	}
	for _, root := range roots {
		paths, _ := filepath.Glob(filepath.Join(root, "system-images", "*", "*", "*"))
		for _, p := range paths {
			rel, err := filepath.Rel(root, p)
			if err != nil || inUse(filepath.ToSlash(rel)) {
				continue
			}
			image := strings.TrimPrefix(filepath.ToSlash(rel), "system-images/")
			add(p, "Android "+strings.TrimPrefix(image, "android-"),
				cfg.Tr("Nenhum dispositivo virtual usa", "No virtual device uses it"),
				cfg.Tr("Para baixar de novo: ", "To download it again: ")+"sdkmanager \"system-images;"+strings.ReplaceAll(image, "/", ";")+"\"")
		}
		if devices == 0 {
			add(filepath.Join(root, "emulator"), "Android Emulator",
				cfg.Tr("Nenhum dispositivo virtual encontrado", "No virtual device found"),
				cfg.Tr("Para baixar de novo: ", "To download it again: ")+"sdkmanager emulator")
		}
	}
	return items
}
