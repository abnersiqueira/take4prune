package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

var installerExts = map[string]bool{
	".dmg":      true,
	".pkg":      true,
	".iso":      true,
	".msi":      true,
	".appimage": true,
	".deb":      true,
	".rpm":      true,
}

// ScanInstallers detects forgotten disk images and installers (.dmg, .pkg, .iso, .msi, .deb)
// in Downloads and Desktop older than InstallerOldDays (default 7 days). Always Review.
func ScanInstallers(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:    model.CatInstallers,
		Title: "Old installers",
		Description: cfg.Tr(
			"Arquivos .dmg, .pkg, .iso e outros instaladores esquecidos em Downloads, e versões antigas geradas pelo electron-builder.",
			"Downloaded .dmg, .pkg, .iso, and installer packages left behind in Downloads, and older versions built with electron-builder."),
		Icon:      "opticaldisc",
		Order:     5,
		Available: true,
	}

	oldDays := cfg.InstallerOldDays
	if oldDays <= 0 {
		oldDays = 7
	}
	cutoff := time.Now().Add(-time.Duration(oldDays) * 24 * time.Hour)
	home := platform.HomeDir()
	dirs := []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Desktop"),
	}

	const minInstallerBytes = 20 * 1024 * 1024 // 20 MB

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !installerExts[ext] {
				continue
			}
			fullPath := filepath.Join(dir, e.Name())
			if IsExcluded(fullPath, cfg.ExcludePaths) {
				continue
			}
			info, err := e.Info()
			if err != nil || info.Size() < minInstallerBytes {
				continue
			}
			if info.ModTime().After(cutoff) {
				continue
			}
			daysOld := int(time.Since(info.ModTime()).Hours() / 24)
			mod := info.ModTime()
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatInstallers, fullPath),
				CategoryID:   model.CatInstallers,
				Name:         e.Name(),
				Subtitle:     fmt.Sprintf("%d days old · %s", daysOld, FriendlyPath(dir)),
				Path:         fullPath,
				SizeBytes:    info.Size(),
				Safety:       model.SafetyReview,
				Action:       model.ActionTrashPath,
				Reason:       fmt.Sprintf("Installer package downloaded %d days ago.", daysOld),
				Recreation:   "Once the app is installed you rarely need the installer file.",
				LastModified: &mod,
			})
		}
	}

	cat.Items = append(cat.Items, oldBuilderVersions(cfg)...)
	return cat
}
