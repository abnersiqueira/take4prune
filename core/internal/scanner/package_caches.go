package scanner

import (
	"os"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanPackageCaches inspects Homebrew, npm, pnpm, Yarn, Bun, pip, uv, Cargo, Go, CocoaPods, Gradle, Maven.
func ScanPackageCaches(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatPackageCaches,
		Title:       "Package caches",
		Description: "Downloaded archives from Homebrew, npm, pnpm, pip, Cargo, Go and more.",
		Icon:        "archivebox",
		Order:       4,
		Available:   true,
	}

	for _, t := range platform.PackageCacheTargets() {
		if IsExcluded(t.Path, cfg.ExcludePaths) {
			continue
		}
		info, err := os.Stat(t.Path)
		if err != nil {
			continue
		}
		size := DirSizeBounded(t.Path, 3*time.Second)
		if size < MinReportSizeBytes {
			continue
		}

		action := model.ActionDeletePath
		var cmd []string
		if len(t.Command) > 0 && CommandExists(t.Command[0]) {
			action = model.ActionCommand
			cmd = t.Command
		}
		mod := info.ModTime()

		cat.Items = append(cat.Items, model.CleanupItem{
			ID:           MakeItemID(model.CatPackageCaches, t.Path),
			CategoryID:   model.CatPackageCaches,
			Name:         t.Name,
			Subtitle:     t.Subtitle,
			Path:         t.Path,
			SizeBytes:    size,
			Safety:       t.Safety,
			Action:       action,
			Command:      cmd,
			Reason:       t.Reason,
			Recreation:   t.Recreation,
			LastModified: &mod,
		})
	}

	return cat
}
