package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

const AppName = "Take4Prune"

// Version is the only place to change it: the macOS build reads it from here.
const Version = "0.3.0"

// ConfigDir returns ~/.take4prune.
func ConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".take4prune"
	}
	return filepath.Join(home, ".take4prune")
}

// ConfigPath returns the JSON settings file path.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "settings.json")
}

// HistoryPath returns the JSONL audit log path.
func HistoryPath() string {
	return filepath.Join(ConfigDir(), "history.jsonl")
}

// LastScanCachePath stores the most recent scan report so IDs can be referenced cleanly.
func LastScanCachePath() string {
	return filepath.Join(ConfigDir(), "last_scan.json")
}

// BaselineScanPath stores the comparison baseline for Growth Radar ("What grew?").
func BaselineScanPath() string {
	return filepath.Join(ConfigDir(), "baseline_scan.json")
}

// DefaultSettings produces sensible, conservative defaults for developers.
func DefaultSettings() model.Settings {
	home, _ := os.UserHomeDir()
	var roots []string
	candidates := []string{
		filepath.Join(home, "Projects"),
		filepath.Join(home, "Developer"),
		filepath.Join(home, "Code"),
		filepath.Join(home, "Workspace"),
		filepath.Join(home, "Work"),
		filepath.Join(home, "Repos"),
		filepath.Join(home, "src"),
		filepath.Join(home, "dev"),
		filepath.Join(home, "Sites"),
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Documents"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			roots = append(roots, c)
		}
	}
	if len(roots) == 0 && home != "" {
		roots = []string{home}
	}

	return model.Settings{
		ScanRoots:           roots,
		WorktreeRecentHours: 4,
		WorktreeAutoDays:    7,
		IdleProjectDays:     14,
		OldProjectDays:      90,
		LargeFileMinMB:      250,
		InstallerOldDays:    7,
		BuildxKeepGB:        2,
		AutoCleanSafeDaily:  false,
		LowDiskAlerts:       true,
		LowDiskThresholdGB:  10,
		Language:            "auto",
		MenuBarDisplay:      "safe",
		PatchBackupDir:      filepath.Join(ConfigDir(), "patches"),
		ExcludePaths:        []string{},
	}
}

// Load reads settings from disk, filling missing values with defaults.
func Load() model.Settings {
	def := DefaultSettings()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return def
	}
	// Start from defaults so newly introduced boolean defaults (e.g. LowDiskAlerts=true) apply on upgrade
	cfg := def
	if err := json.Unmarshal(data, &cfg); err != nil {
		return def
	}
	if len(cfg.ScanRoots) == 0 {
		cfg.ScanRoots = def.ScanRoots
	}
	if cfg.WorktreeRecentHours <= 0 {
		cfg.WorktreeRecentHours = def.WorktreeRecentHours
	}
	if cfg.WorktreeAutoDays <= 0 {
		cfg.WorktreeAutoDays = def.WorktreeAutoDays
	}
	if cfg.IdleProjectDays <= 0 {
		cfg.IdleProjectDays = def.IdleProjectDays
	}
	if cfg.OldProjectDays <= 0 {
		cfg.OldProjectDays = def.OldProjectDays
	}
	if cfg.LargeFileMinMB <= 0 {
		cfg.LargeFileMinMB = def.LargeFileMinMB
	}
	if cfg.InstallerOldDays <= 0 {
		cfg.InstallerOldDays = def.InstallerOldDays
	}
	if cfg.BuildxKeepGB < 0 {
		cfg.BuildxKeepGB = def.BuildxKeepGB
	}
	if cfg.LowDiskThresholdGB <= 0 {
		cfg.LowDiskThresholdGB = def.LowDiskThresholdGB
	}
	if cfg.Language == "" {
		cfg.Language = "auto"
	}
	if cfg.MenuBarDisplay == "" {
		cfg.MenuBarDisplay = "safe"
	}
	if cfg.PatchBackupDir == "" {
		cfg.PatchBackupDir = def.PatchBackupDir
	}
	if cfg.ExcludePaths == nil {
		cfg.ExcludePaths = []string{}
	}
	return cfg
}

// Save persists settings to disk atomically.
func Save(cfg model.Settings) error {
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	if cfg.ExcludePaths == nil {
		cfg.ExcludePaths = []string{}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := ConfigPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, ConfigPath())
}
