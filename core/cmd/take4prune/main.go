package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/cleaner"
	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	switch os.Args[1] {
	case "scan":
		cmdScan(os.Args[2:])
	case "clean":
		cmdClean(os.Args[2:])
	case "apps":
		cmdApps(os.Args[2:])
	case "leftovers":
		cmdLeftovers(os.Args[2:])
	case "uninstall":
		cmdUninstall(os.Args[2:])
	case "data":
		cmdData(os.Args[2:])
	case "history":
		cmdHistory(os.Args[2:])
	case "exclude":
		cmdExclude(os.Args[2:])
	case "status":
		cmdStatus(os.Args[2:])
	case "settings":
		cmdSettings(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("Take4Prune %s (%s/%s)\n", config.Version, platform.OSName(), platform.ArchName())
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`Take4Prune %s — Safe developer disk cleaner for macOS, Linux & Windows

Usage:
  take4prune scan [--json] [--category <id>]
  take4prune clean --safe [--dry-run] [--fresh] [--json]
  take4prune clean --ids <id1,id2,...> [--dry-run] [--json]
  take4prune apps [--app <path> [--data]] [--json]   (macOS)
  take4prune leftovers [--json]                      (macOS)
  take4prune uninstall --ids <id1,id2,...> [--dry-run] [--json]  (macOS)
  take4prune data --ids <id1,id2@days,...> [--dry-run] [--json]  (macOS)
  take4prune history [--json] [--limit <n>]
  take4prune exclude --add <path> | --remove <path> | --list
  take4prune status [--json]
  take4prune settings [--set-json <json>]
  take4prune version
`, config.Version)
}

func cmdScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	category := fs.String("category", "", "Scan only a single category ID")
	_ = fs.Parse(args)

	cfg := config.Load()
	report := scanner.RunFullScan(cfg, *category)

	if *category == "" {
		// Compute Growth Radar diff against baseline (prior scan >= 30m ago or previous snapshot)
		if baseline, err := loadScanFile(config.BaselineScanPath()); err == nil {
			report.Diff = scanner.ComputeScanDiff(report, baseline)
			// Rotate baseline if older than 24h so "What grew today" stays fresh
			if time.Since(baseline.ScannedAt) > 24*time.Hour {
				if prev, err := loadScanFile(config.LastScanCachePath()); err == nil {
					_ = saveScanFile(config.BaselineScanPath(), prev)
				}
			}
		} else if prev, err := loadScanFile(config.LastScanCachePath()); err == nil {
			report.Diff = scanner.ComputeScanDiff(report, prev)
			_ = saveScanFile(config.BaselineScanPath(), prev)
		} else {
			_ = saveScanFile(config.BaselineScanPath(), report)
		}
		_ = saveScanFile(config.LastScanCachePath(), report)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return
	}

	printHumanReport(report)
}

func cmdClean(args []string) {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	safeOnly := fs.Bool("safe", false, "Clean all safe-to-reclaim items")
	idsFlag := fs.String("ids", "", "Comma-separated item IDs to clean")
	dryRun := fs.Bool("dry-run", false, "Preview without deleting anything")
	asJSON := fs.Bool("json", false, "Output JSON")
	fresh := fs.Bool("fresh", false, "Force a fresh scan before cleaning")
	_ = fs.Parse(args)

	if !*safeOnly && strings.TrimSpace(*idsFlag) == "" {
		fmt.Fprintln(os.Stderr, "Error: pass --safe or --ids <id1,id2>")
		os.Exit(1)
	}

	cfg := config.Load()
	var report model.ScanReport
	var err error
	if !*fresh {
		report, err = loadScanFile(config.LastScanCachePath())
	}
	if *fresh || err != nil {
		report = scanner.RunFullScan(cfg, "")
		_ = saveScanFile(config.LastScanCachePath(), report)
	}

	var ids []string
	if strings.TrimSpace(*idsFlag) != "" {
		for _, part := range strings.Split(*idsFlag, ",") {
			if p := strings.TrimSpace(part); p != "" {
				ids = append(ids, p)
			}
		}
	}

	res := cleaner.Execute(cfg, report, model.CleanRequest{
		SafeOnly: *safeOnly,
		ItemIDs:  ids,
		DryRun:   *dryRun,
	})

	// After a real clean, refresh baseline so Growth Radar measures growth *after* cleaning
	if !*dryRun && (res.CleanedCount > 0 || res.ReclaimedBytes > 0) {
		freshReport := scanner.RunFullScan(cfg, "")
		_ = saveScanFile(config.BaselineScanPath(), freshReport)
		_ = saveScanFile(config.LastScanCachePath(), freshReport)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return
	}

	mode := "Cleaned"
	if res.DryRun {
		mode = "[DRY RUN] Would clean"
	}
	fmt.Printf("%s %d item(s) — reclaimed %s (%d failed)\n", mode, res.CleanedCount, formatBytes(res.ReclaimedBytes), res.FailedCount)
	for _, o := range res.Outcomes {
		status := "OK"
		if !o.Success {
			status = "ERR: " + o.Error
		}
		extra := ""
		if o.PatchPath != "" {
			extra = " [patch saved: " + o.PatchPath + "]"
		}
		if o.TrashedTo != "" {
			extra += " [trashed]"
		}
		fmt.Printf("  - %-36s %10s  %s%s\n", o.Name, formatBytes(o.ReclaimedBytes), status, extra)
		if o.Note != "" {
			fmt.Printf("      note: %s\n", o.Note)
		}
		for _, r := range o.Remaining {
			fmt.Printf("      left: %s (%s)\n", r.Name, r.Reason)
		}
		if more := o.RemainingCount - len(o.Remaining); more > 0 {
			fmt.Printf("      ... and %d more\n", more)
		}
	}
}

func cmdHistory(args []string) {
	fs := flag.NewFlagSet("history", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	limit := fs.Int("limit", 30, "Max recent runs")
	_ = fs.Parse(args)

	summary := cleaner.ReadHistory(*limit)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(summary)
		return
	}
	fmt.Printf("Take4Prune History: %s reclaimed across %d run(s) (%d items, %d patches)\n",
		formatBytes(summary.TotalReclaimedBytes), summary.RunsCount, summary.TotalCleanedItems, summary.PatchCount)
	for _, run := range summary.RecentRuns {
		fmt.Printf("  %s  %-10s  %d item(s)\n", run.FinishedAt.Format("2006-01-02 15:04"), formatBytes(run.ReclaimedBytes), run.CleanedCount)
	}
}

func cmdExclude(args []string) {
	fs := flag.NewFlagSet("exclude", flag.ExitOnError)
	addPath := fs.String("add", "", "Path to exclude from scanning/cleaning")
	removePath := fs.String("remove", "", "Path to remove from exclusions")
	_ = fs.Parse(args)

	cfg := config.Load()
	if p := strings.TrimSpace(*addPath); p != "" {
		clean := filepath.Clean(platform.ExpandPath(p))
		exists := false
		for _, ex := range cfg.ExcludePaths {
			if filepath.Clean(platform.ExpandPath(ex)) == clean {
				exists = true
				break
			}
		}
		if !exists {
			cfg.ExcludePaths = append(cfg.ExcludePaths, clean)
			_ = config.Save(cfg)
		}
	}
	if p := strings.TrimSpace(*removePath); p != "" {
		clean := filepath.Clean(platform.ExpandPath(p))
		filtered := make([]string, 0, len(cfg.ExcludePaths))
		for _, ex := range cfg.ExcludePaths {
			if filepath.Clean(platform.ExpandPath(ex)) != clean {
				filtered = append(filtered, ex)
			}
		}
		cfg.ExcludePaths = filtered
		_ = config.Save(cfg)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(cfg)
}

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)

	info := struct {
		Version        string         `json:"version"`
		OS             string         `json:"os"`
		Arch           string         `json:"arch"`
		FullDiskAccess bool           `json:"full_disk_access"`
		Disk           model.DiskInfo `json:"disk"`
	}{
		Version:        config.Version,
		OS:             platform.OSName(),
		Arch:           platform.ArchName(),
		FullDiskAccess: platform.HasFullDiskAccess(),
		Disk:           platform.GetDiskInfo(),
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(info)
		return
	}
	fmt.Printf("Take4Prune %s (%s/%s)\n", info.Version, info.OS, info.Arch)
	fmt.Printf("Disk (%s): %s free of %s\n", info.Disk.MountPoint, formatBytes(int64(info.Disk.FreeBytes)), formatBytes(int64(info.Disk.TotalBytes)))
	fmt.Printf("Full Disk Access: %v\n", info.FullDiskAccess)
}

func cmdSettings(args []string) {
	fs := flag.NewFlagSet("settings", flag.ExitOnError)
	setJSON := fs.String("set-json", "", "Save settings from JSON string")
	_ = fs.Parse(args)

	if *setJSON != "" {
		var cfg model.Settings
		if err := json.Unmarshal([]byte(*setJSON), &cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Invalid settings JSON: %v\n", err)
			os.Exit(1)
		}
		if err := config.Save(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Failed saving settings: %v\n", err)
			os.Exit(1)
		}
		// Keep macOS LaunchAgent in sync with AutoCleanSafeDaily toggle
		_ = config.SyncAutoCleanSchedule(cfg.AutoCleanSafeDaily, "")
	}
	cfg := config.Load()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(cfg)
}

func saveScanFile(path string, report model.ScanReport) error {
	if err := os.MkdirAll(config.ConfigDir(), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func loadScanFile(path string) (model.ScanReport, error) {
	var rep model.ScanReport
	data, err := os.ReadFile(path)
	if err != nil {
		return rep, err
	}
	err = json.Unmarshal(data, &rep)
	return rep, err
}

func printHumanReport(r model.ScanReport) {
	fmt.Printf("\nTake4Prune %s (%s/%s) — scanned in %dms\n", r.Version, r.OS, r.Arch, r.DurationMs)
	fmt.Printf("Disk: %s free of %s\n", formatBytes(int64(r.Disk.FreeBytes)), formatBytes(int64(r.Disk.TotalBytes)))
	fmt.Printf("Safe to reclaim: ~%s  |  To review: %s\n", formatBytes(r.SafeTotalBytes), formatBytes(r.ReviewBytes))
	if r.Diff != nil && len(r.Diff.TopGrowth) > 0 {
		var parts []string
		for _, g := range r.Diff.TopGrowth {
			parts = append(parts, fmt.Sprintf("+%s %s", formatBytes(g.DeltaBytes), g.Title))
		}
		fmt.Printf("Growth since %s: %s\n", r.Diff.BaselineAt.Format("15:04"), strings.Join(parts, " · "))
	}
	fmt.Println()
	for _, cat := range r.Categories {
		if cat.ItemCount == 0 {
			fmt.Printf("  %-26s  Nothing to clean\n", cat.Title)
			continue
		}
		fmt.Printf("  %-26s  %10s  (%s safe · %s review · %d items)\n",
			cat.Title, formatBytes(cat.TotalBytes), formatBytes(cat.SafeBytes), formatBytes(cat.ReviewBytes), cat.ItemCount)
	}
	fmt.Println()
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "0 KB"
	}
	const unit = 1000.0
	f := float64(b)
	switch {
	case f >= unit*unit*unit:
		return fmt.Sprintf("%.2f GB", f/(unit*unit*unit))
	case f >= unit*unit:
		return fmt.Sprintf("%.1f MB", f/(unit*unit))
	case f >= unit:
		return fmt.Sprintf("%.0f KB", f/unit)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
