package scanner

import (
	"sort"
	"sync"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScannerFunc scans one category given the user settings.
type ScannerFunc func(cfg model.Settings) model.CategoryReport

// RunFullScan executes all 16 Take4Prune scanners concurrently and returns a complete ScanReport.
func RunFullScan(cfg model.Settings, onlyCategory string) model.ScanReport {
	start := time.Now()

	// Only ScanTrash may offer the Trash; a scan root such as the home folder also contains it.
	cfg.ExcludePaths = append([]string{platform.TrashDir()}, cfg.ExcludePaths...)

	scanners := []struct {
		id model.CategoryID
		fn ScannerFunc
	}{
		{model.CatWorktrees, ScanWorktrees},
		{model.CatAppCaches, ScanAppCaches},
		{model.CatElectronCaches, ScanElectronCaches},
		{model.CatLargeFiles, ScanLargeFiles},
		{model.CatInstallers, ScanInstallers},
		{model.CatPackageCaches, ScanPackageCaches},
		{model.CatDevRuntimes, ScanDevRuntimes},
		{model.CatDocker, ScanDocker},
		{model.CatNodeModules, ScanNodeModules},
		{model.CatBuildOutput, ScanBuildOutput},
		{model.CatXcode, ScanXcode},
		{model.CatTMSnapshots, ScanTMSnapshots},
		{model.CatGitDebris, ScanGitDebris},
		{model.CatOldProjects, ScanOldProjects},
		{model.CatAIModels, ScanAIModels},
		{model.CatTrash, ScanTrash},
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		reports = make([]model.CategoryReport, 0, len(scanners))
	)

	for _, sc := range scanners {
		if onlyCategory != "" && string(sc.id) != onlyCategory {
			continue
		}
		wg.Add(1)
		go func(fn ScannerFunc) {
			defer wg.Done()
			rep := FinalizeCategory(fn(cfg))
			mu.Lock()
			reports = append(reports, rep)
			mu.Unlock()
		}(sc.fn)
	}
	wg.Wait()

	// Sort: non-empty categories first (by TotalBytes desc), then empty categories in canonical Order
	sort.Slice(reports, func(i, j int) bool {
		iEmpty := reports[i].TotalBytes == 0 && reports[i].ItemCount == 0
		jEmpty := reports[j].TotalBytes == 0 && reports[j].ItemCount == 0
		if iEmpty != jEmpty {
			return !iEmpty
		}
		if !iEmpty && reports[i].TotalBytes != reports[j].TotalBytes {
			return reports[i].TotalBytes > reports[j].TotalBytes
		}
		return reports[i].Order < reports[j].Order
	})

	var safeTotal, reviewTotal int64
	for _, r := range reports {
		safeTotal += r.SafeBytes
		reviewTotal += r.ReviewBytes
	}

	return model.ScanReport{
		Version:         config.Version,
		OS:              platform.OSName(),
		Arch:            platform.ArchName(),
		ScannedAt:       time.Now(),
		DurationMs:      time.Since(start).Milliseconds(),
		FullDiskAccess:  platform.HasFullDiskAccess(),
		Disk:            platform.GetDiskInfo(),
		SafeTotalBytes:  safeTotal,
		ReviewBytes:     reviewTotal,
		GrandTotalBytes: safeTotal + reviewTotal,
		Categories:      reports,
	}
}

// ComputeScanDiff compares the current scan against a prior baseline scan for Growth Radar.
func ComputeScanDiff(current model.ScanReport, baseline model.ScanReport) *model.ScanDiff {
	if baseline.ScannedAt.IsZero() {
		return nil
	}

	baseByID := map[model.CategoryID]int64{}
	for _, cat := range baseline.Categories {
		baseByID[cat.ID] = cat.TotalBytes
	}

	var growth []model.CategoryDelta
	for _, cat := range current.Categories {
		prev := baseByID[cat.ID]
		delta := cat.TotalBytes - prev
		if delta >= 10*1024*1024 { // surface >= 10 MB growth
			growth = append(growth, model.CategoryDelta{
				CategoryID: cat.ID,
				Title:      cat.Title,
				DeltaBytes: delta,
			})
		}
	}
	sort.Slice(growth, func(i, j int) bool {
		return growth[i].DeltaBytes > growth[j].DeltaBytes
	})
	if len(growth) > 3 {
		growth = growth[:3]
	}
	if growth == nil {
		growth = []model.CategoryDelta{}
	}

	return &model.ScanDiff{
		BaselineAt:            baseline.ScannedAt,
		DiskFreeDeltaBytes:    int64(current.Disk.FreeBytes) - int64(baseline.Disk.FreeBytes),
		ReclaimableDeltaBytes: current.GrandTotalBytes - baseline.GrandTotalBytes,
		TopGrowth:             growth,
	}
}
