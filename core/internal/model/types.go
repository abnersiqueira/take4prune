package model

import (
	"os"
	"strings"
	"time"
)

// SafetyLevel distinguishes automatically regeneratable items from user-owned items.
type SafetyLevel string

const (
	SafetySafe   SafetyLevel = "safe"
	SafetyReview SafetyLevel = "review"
)

// CleanActionType describes how an item should be removed or pruned.
type CleanActionType string

const (
	ActionDeletePath  CleanActionType = "delete_path"  // Safe cache deletion
	ActionTrashPath   CleanActionType = "trash_path"   // The user's own files: deleted, or moved to the Trash with UseTrash
	ActionTrashPaths  CleanActionType = "trash_paths"  // Like ActionTrashPath, for each of Paths
	ActionGitWorktree CleanActionType = "git_worktree" // Remove if still safe; otherwise save patch if dirty, then as ActionTrashPath
	ActionCommand     CleanActionType = "command"      // Run safe CLI prune command (e.g. docker, pnpm, xcrun, tmutil)
	ActionEmptyTrash  CleanActionType = "empty_trash"  // Permanently empty OS Trash
	ActionGitGC       CleanActionType = "git_gc"       // Run git gc in repo
)

// CategoryID uniquely identifies each of the 16 Take4Prune cleanup categories.
type CategoryID string

const (
	CatWorktrees      CategoryID = "worktrees"
	CatAppCaches      CategoryID = "app_caches"
	CatElectronCaches CategoryID = "electron_caches"
	CatLargeFiles     CategoryID = "large_files"
	CatInstallers     CategoryID = "installers"
	CatPackageCaches  CategoryID = "package_caches"
	CatDevRuntimes    CategoryID = "dev_runtimes"
	CatDocker         CategoryID = "docker"
	CatNodeModules    CategoryID = "node_modules"
	CatBuildOutput    CategoryID = "build_output"
	CatXcode          CategoryID = "xcode"
	CatTMSnapshots    CategoryID = "tm_snapshots"
	CatGitDebris      CategoryID = "git_debris"
	CatOldProjects    CategoryID = "old_projects"
	CatAIModels       CategoryID = "ai_models"
	CatTrash          CategoryID = "trash"
)

// Targets lists every path the item removes.
func (it CleanupItem) Targets() []string {
	if len(it.Paths) > 0 {
		return it.Paths
	}
	if it.Path == "" {
		return nil
	}
	return []string{it.Path}
}

// CleanupItem represents a single scannable & cleanable target.
type CleanupItem struct {
	ID           string          `json:"id"`
	CategoryID   CategoryID      `json:"category_id"`
	Name         string          `json:"name"`
	Subtitle     string          `json:"subtitle"`
	Path         string          `json:"path,omitempty"`
	Paths        []string        `json:"paths,omitempty"` // Everything ActionTrashPaths removes; Path is one of them
	Kind         string          `json:"kind,omitempty"`  // Set when the item must be found again before its removal
	SizeBytes    int64           `json:"size_bytes"`
	Safety       SafetyLevel     `json:"safety"`
	Action       CleanActionType `json:"action"`
	Command      []string        `json:"command,omitempty"`
	WorkingDir   string          `json:"working_dir,omitempty"`
	Reason       string          `json:"reason"`
	Recreation   string          `json:"recreation"`
	LastModified *time.Time      `json:"last_modified,omitempty"`
	HasChanges   bool            `json:"has_changes,omitempty"`
	RepoRoot     string          `json:"repo_root,omitempty"`
	AgentSource  string          `json:"agent_source,omitempty"`
	OSOnly       string          `json:"os_only,omitempty"`
}

// CategoryReport aggregates all items found for one category.
type CategoryReport struct {
	ID          CategoryID    `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Icon        string        `json:"icon"`
	Order       int           `json:"order"`
	SafeBytes   int64         `json:"safe_bytes"`
	ReviewBytes int64         `json:"review_bytes"`
	TotalBytes  int64         `json:"total_bytes"`
	ItemCount   int           `json:"item_count"`
	Items       []CleanupItem `json:"items"`
	Available   bool          `json:"available"`
	Note        string        `json:"note,omitempty"`
}

// DiskInfo summarizes the primary filesystem volume.
type DiskInfo struct {
	MountPoint string `json:"mount_point"`
	TotalBytes uint64 `json:"total_bytes"`
	FreeBytes  uint64 `json:"free_bytes"`
	UsedBytes  uint64 `json:"used_bytes"`
}

// CategoryDelta represents byte change for one category compared to a prior scan baseline.
type CategoryDelta struct {
	CategoryID CategoryID `json:"category_id"`
	Title      string     `json:"title"`
	DeltaBytes int64      `json:"delta_bytes"`
}

// ScanDiff compares the current scan against a previous baseline ("What grew?").
type ScanDiff struct {
	BaselineAt            time.Time       `json:"baseline_at"`
	DiskFreeDeltaBytes    int64           `json:"disk_free_delta_bytes"`
	ReclaimableDeltaBytes int64           `json:"reclaimable_delta_bytes"`
	TopGrowth             []CategoryDelta `json:"top_growth"`
}

// ScanReport is the full output of a Take4Prune scan.
type ScanReport struct {
	Version         string           `json:"version"`
	OS              string           `json:"os"`
	Arch            string           `json:"arch"`
	ScannedAt       time.Time        `json:"scanned_at"`
	DurationMs      int64            `json:"duration_ms"`
	FullDiskAccess  bool             `json:"full_disk_access"`
	Disk            DiskInfo         `json:"disk"`
	SafeTotalBytes  int64            `json:"safe_total_bytes"`
	ReviewBytes     int64            `json:"review_total_bytes"`
	GrandTotalBytes int64            `json:"grand_total_bytes"`
	Categories      []CategoryReport `json:"categories"`
	Diff            *ScanDiff        `json:"diff,omitempty"`
}

// CleanRequest specifies what to clean.
type CleanRequest struct {
	SafeOnly bool     `json:"safe_only"`
	ItemIDs  []string `json:"item_ids,omitempty"`
	DryRun   bool     `json:"dry_run"`
}

// RemainingItem is something a clean tried to remove but could not.
type RemainingItem struct {
	Name       string `json:"name"`
	Reason     string `json:"reason"`
	Permission bool   `json:"permission"`
}

// CleanItemOutcome records the result of cleaning one item.
// A partial failure has Success=false and ReclaimedBytes > 0.
type CleanItemOutcome struct {
	ItemID         string `json:"item_id"`
	Name           string `json:"name"`
	Path           string `json:"path,omitempty"`
	Action         string `json:"action"`
	Success        bool   `json:"success"`
	DryRun         bool   `json:"dry_run"`
	ReclaimedBytes int64  `json:"reclaimed_bytes"`
	PatchPath      string `json:"patch_path,omitempty"`
	TrashedTo      string `json:"trashed_to,omitempty"`
	TrashedBytes   int64  `json:"trashed_bytes,omitempty"` // in the Trash, so not reclaimed yet
	Error          string `json:"error,omitempty"`
	Note           string `json:"note,omitempty"`  // what the user should know about a success
	Files          int    `json:"files,omitempty"` // how many went, when one item stands for many

	Remaining      []RemainingItem `json:"remaining,omitempty"` // capped; RemainingCount is the full count
	RemainingCount int             `json:"remaining_count,omitempty"`
}

// CleanResult summarizes a clean execution.
type CleanResult struct {
	StartedAt      time.Time          `json:"started_at"`
	FinishedAt     time.Time          `json:"finished_at"`
	DryRun         bool               `json:"dry_run"`
	ReclaimedBytes int64              `json:"reclaimed_bytes"`
	CleanedCount   int                `json:"cleaned_count"`
	FailedCount    int                `json:"failed_count"`
	Outcomes       []CleanItemOutcome `json:"outcomes"`
	DiskAfter      DiskInfo           `json:"disk_after"`
}

// HistorySummary aggregates all past Take4Prune clean runs from history.jsonl.
type HistorySummary struct {
	TotalReclaimedBytes int64         `json:"total_reclaimed_bytes"`
	TotalCleanedItems   int           `json:"total_cleaned_items"`
	RunsCount           int           `json:"runs_count"`
	PatchCount          int           `json:"patch_count"`
	RecentRuns          []CleanResult `json:"recent_runs"`
}

// Settings stores persistent user configuration.
type Settings struct {
	ScanRoots           []string `json:"scan_roots"`
	WorktreeRecentHours int      `json:"worktree_recent_hours"`
	WorktreeAutoDays    int      `json:"worktree_auto_days"`
	IdleProjectDays     int      `json:"idle_project_days"`
	OldProjectDays      int      `json:"old_project_days"`
	LargeFileMinMB      int64    `json:"large_file_min_mb"`
	InstallerOldDays    int      `json:"installer_old_days"`
	BuildxKeepGB        int      `json:"buildx_keep_gb"`
	AutoCleanSafeDaily  bool     `json:"auto_clean_safe_daily"`
	LowDiskAlerts       bool     `json:"low_disk_alerts"`
	LowDiskThresholdGB  int      `json:"low_disk_threshold_gb"`
	Language            string   `json:"language"`         // "auto", "pt-BR", "en"
	MenuBarDisplay      string   `json:"menu_bar_display"` // "safe", "total", "free"
	PatchBackupDir      string   `json:"patch_backup_dir"`
	ExcludePaths        []string `json:"exclude_paths"`
	UseTrash            bool     `json:"use_trash"` // off: what the user picks is deleted for good
}

// Tr picks the text in the user's language. The macOS app resolves "auto" and passes it in TAKE4PRUNE_LANG.
func (s Settings) Tr(pt, en string) string {
	lang := os.Getenv("TAKE4PRUNE_LANG")
	if lang == "" {
		lang = s.Language
	}
	if strings.HasPrefix(lang, "pt") {
		return pt
	}
	return en
}
