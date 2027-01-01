import Foundation

enum SafetyLevel: String, Codable {
    case safe
    case review
}

struct CleanupItem: Identifiable, Codable, Hashable {
    let id: String
    let categoryID: String
    let name: String
    let subtitle: String
    let path: String?
    let sizeBytes: Int64
    let safety: SafetyLevel
    let action: String
    let command: [String]?
    let workingDir: String?
    let reason: String
    let recreation: String
    let lastModified: Date?
    let hasChanges: Bool?
    let repoRoot: String?
    let agentSource: String?

    enum CodingKeys: String, CodingKey {
        case id
        case categoryID = "category_id"
        case name, subtitle, path
        case sizeBytes = "size_bytes"
        case safety, action, command
        case workingDir = "working_dir"
        case reason, recreation
        case lastModified = "last_modified"
        case hasChanges = "has_changes"
        case repoRoot = "repo_root"
        case agentSource = "agent_source"
    }
}

struct CategoryReport: Identifiable, Codable, Hashable {
    let id: String
    let title: String
    let description: String
    let icon: String
    let order: Int
    let safeBytes: Int64
    let reviewBytes: Int64
    let totalBytes: Int64
    let itemCount: Int
    let items: [CleanupItem]
    let available: Bool
    let note: String?

    enum CodingKeys: String, CodingKey {
        case id, title, description, icon, order
        case safeBytes = "safe_bytes"
        case reviewBytes = "review_bytes"
        case totalBytes = "total_bytes"
        case itemCount = "item_count"
        case items, available, note
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        title = try c.decode(String.self, forKey: .title)
        description = try c.decodeIfPresent(String.self, forKey: .description) ?? ""
        icon = try c.decodeIfPresent(String.self, forKey: .icon) ?? "folder"
        order = try c.decodeIfPresent(Int.self, forKey: .order) ?? 0
        safeBytes = try c.decodeIfPresent(Int64.self, forKey: .safeBytes) ?? 0
        reviewBytes = try c.decodeIfPresent(Int64.self, forKey: .reviewBytes) ?? 0
        totalBytes = try c.decodeIfPresent(Int64.self, forKey: .totalBytes) ?? 0
        itemCount = try c.decodeIfPresent(Int.self, forKey: .itemCount) ?? 0
        items = try c.decodeIfPresent([CleanupItem].self, forKey: .items) ?? []
        available = try c.decodeIfPresent(Bool.self, forKey: .available) ?? true
        note = try c.decodeIfPresent(String.self, forKey: .note)
    }

    var isEmpty: Bool {
        itemCount == 0 && totalBytes == 0
    }
}

struct DiskInfo: Codable, Hashable {
    let mountPoint: String
    let totalBytes: UInt64
    let freeBytes: UInt64
    let usedBytes: UInt64

    enum CodingKeys: String, CodingKey {
        case mountPoint = "mount_point"
        case totalBytes = "total_bytes"
        case freeBytes = "free_bytes"
        case usedBytes = "used_bytes"
    }
}

struct CategoryDelta: Identifiable, Codable, Hashable {
    var id: String { categoryID }
    let categoryID: String
    let title: String
    let deltaBytes: Int64

    enum CodingKeys: String, CodingKey {
        case categoryID = "category_id"
        case title
        case deltaBytes = "delta_bytes"
    }
}

struct ScanDiff: Codable, Hashable {
    let baselineAt: Date
    let diskFreeDeltaBytes: Int64
    let reclaimableDeltaBytes: Int64
    let topGrowth: [CategoryDelta]

    enum CodingKeys: String, CodingKey {
        case baselineAt = "baseline_at"
        case diskFreeDeltaBytes = "disk_free_delta_bytes"
        case reclaimableDeltaBytes = "reclaimable_delta_bytes"
        case topGrowth = "top_growth"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        baselineAt = try c.decode(Date.self, forKey: .baselineAt)
        diskFreeDeltaBytes = try c.decodeIfPresent(Int64.self, forKey: .diskFreeDeltaBytes) ?? 0
        reclaimableDeltaBytes = try c.decodeIfPresent(Int64.self, forKey: .reclaimableDeltaBytes) ?? 0
        topGrowth = try c.decodeIfPresent([CategoryDelta].self, forKey: .topGrowth) ?? []
    }
}

struct ScanReport: Codable {
    let version: String
    let os: String
    let arch: String
    let scannedAt: Date
    let durationMs: Int64
    let fullDiskAccess: Bool
    let disk: DiskInfo
    let safeTotalBytes: Int64
    let reviewTotalBytes: Int64
    let grandTotalBytes: Int64
    let categories: [CategoryReport]
    let diff: ScanDiff?

    enum CodingKeys: String, CodingKey {
        case version, os, arch
        case scannedAt = "scanned_at"
        case durationMs = "duration_ms"
        case fullDiskAccess = "full_disk_access"
        case disk
        case safeTotalBytes = "safe_total_bytes"
        case reviewTotalBytes = "review_total_bytes"
        case grandTotalBytes = "grand_total_bytes"
        case categories, diff
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        os = try c.decodeIfPresent(String.self, forKey: .os) ?? "darwin"
        arch = try c.decodeIfPresent(String.self, forKey: .arch) ?? "arm64"
        scannedAt = try c.decodeIfPresent(Date.self, forKey: .scannedAt) ?? Date()
        durationMs = try c.decodeIfPresent(Int64.self, forKey: .durationMs) ?? 0
        fullDiskAccess = try c.decodeIfPresent(Bool.self, forKey: .fullDiskAccess) ?? false
        disk = try c.decode(DiskInfo.self, forKey: .disk)
        safeTotalBytes = try c.decodeIfPresent(Int64.self, forKey: .safeTotalBytes) ?? 0
        reviewTotalBytes = try c.decodeIfPresent(Int64.self, forKey: .reviewTotalBytes) ?? 0
        grandTotalBytes = try c.decodeIfPresent(Int64.self, forKey: .grandTotalBytes) ?? 0
        categories = try c.decodeIfPresent([CategoryReport].self, forKey: .categories) ?? []
        diff = try c.decodeIfPresent(ScanDiff.self, forKey: .diff)
    }
}

/// Something a clean tried to remove but could not.
struct RemainingItem: Codable, Hashable {
    let name: String
    let reason: String
    let permission: Bool
}

struct CleanItemOutcome: Identifiable, Codable {
    var id: String { itemID }
    let itemID: String
    let name: String
    let path: String?
    let action: String
    let success: Bool
    let dryRun: Bool
    let reclaimedBytes: Int64
    let patchPath: String?
    let trashedTo: String?
    let trashedBytes: Int64?
    let files: Int?
    let error: String?
    /// What the user should know about a success, such as space that Colima has not given back yet.
    let note: String?
    let remaining: [RemainingItem]?
    let remainingCount: Int?

    enum CodingKeys: String, CodingKey {
        case itemID = "item_id"
        case name, path, action, success
        case dryRun = "dry_run"
        case reclaimedBytes = "reclaimed_bytes"
        case patchPath = "patch_path"
        case trashedTo = "trashed_to"
        case trashedBytes = "trashed_bytes"
        case files, error, note, remaining
        case remainingCount = "remaining_count"
    }
}

struct CleanResult: Identifiable, Codable {
    var id: TimeInterval { finishedAt.timeIntervalSince1970 }
    /// Moved to the Trash by an uninstall, so not reclaimed yet.
    /// The notes of every outcome, ready to follow a message.
    var notes: String { outcomes.compactMap(\.note).map { " · \($0)" }.joined() }
    var trashedBytes: Int64 { outcomes.compactMap(\.trashedBytes).reduce(0, +) }
    let startedAt: Date
    let finishedAt: Date
    let dryRun: Bool
    let reclaimedBytes: Int64
    let cleanedCount: Int
    let failedCount: Int
    let outcomes: [CleanItemOutcome]
    let diskAfter: DiskInfo

    enum CodingKeys: String, CodingKey {
        case startedAt = "started_at"
        case finishedAt = "finished_at"
        case dryRun = "dry_run"
        case reclaimedBytes = "reclaimed_bytes"
        case cleanedCount = "cleaned_count"
        case failedCount = "failed_count"
        case outcomes
        case diskAfter = "disk_after"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        startedAt = try c.decode(Date.self, forKey: .startedAt)
        finishedAt = try c.decode(Date.self, forKey: .finishedAt)
        dryRun = try c.decodeIfPresent(Bool.self, forKey: .dryRun) ?? false
        reclaimedBytes = try c.decodeIfPresent(Int64.self, forKey: .reclaimedBytes) ?? 0
        cleanedCount = try c.decodeIfPresent(Int.self, forKey: .cleanedCount) ?? 0
        failedCount = try c.decodeIfPresent(Int.self, forKey: .failedCount) ?? 0
        outcomes = try c.decodeIfPresent([CleanItemOutcome].self, forKey: .outcomes) ?? []
        diskAfter = try c.decode(DiskInfo.self, forKey: .diskAfter)
    }
}

struct HistorySummary: Codable {
    let totalReclaimedBytes: Int64
    let totalCleanedItems: Int
    let runsCount: Int
    let patchCount: Int
    let recentRuns: [CleanResult]

    enum CodingKeys: String, CodingKey {
        case totalReclaimedBytes = "total_reclaimed_bytes"
        case totalCleanedItems = "total_cleaned_items"
        case runsCount = "runs_count"
        case patchCount = "patch_count"
        case recentRuns = "recent_runs"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        totalReclaimedBytes = try c.decodeIfPresent(Int64.self, forKey: .totalReclaimedBytes) ?? 0
        totalCleanedItems = try c.decodeIfPresent(Int.self, forKey: .totalCleanedItems) ?? 0
        runsCount = try c.decodeIfPresent(Int.self, forKey: .runsCount) ?? 0
        patchCount = try c.decodeIfPresent(Int.self, forKey: .patchCount) ?? 0
        recentRuns = try c.decodeIfPresent([CleanResult].self, forKey: .recentRuns) ?? []
    }
}

struct InstalledApp: Identifiable, Codable, Hashable {
    var id: String { path }
    let name: String
    let path: String
    let sizeBytes: Int64
    let needsPassword: Bool
    let cask: String?
    /// The size includes data that only matches the app's name.
    let byName: Bool?

    enum CodingKeys: String, CodingKey {
        case name, path
        case sizeBytes = "size_bytes"
        case needsPassword = "needs_password"
        case cask
        case byName = "by_name"
    }
}

struct UninstallItem: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let path: String
    let folder: String
    let match: String
    let sizeBytes: Int64
    let unreadable: Bool?
    let selected: Bool
    let needsPassword: Bool?
    let warning: String?
    let appPath: String?

    /// Services and home folders are only shown.
    var canRemove: Bool { match != "service" && match != "info" }

    enum CodingKeys: String, CodingKey {
        case id, name, path, folder, match
        case sizeBytes = "size_bytes"
        case unreadable, selected
        case needsPassword = "needs_password"
        case warning
        case appPath = "app_path"
    }
}

/// Everything related to one app, or the leftovers when `app` is nil.
struct UninstallPlan: Codable {
    let app: InstalledApp?
    let items: [UninstallItem]
}

struct Amount: Codable, Hashable {
    let files: Int?
    let sizeBytes: Int64

    enum CodingKeys: String, CodingKey {
        case files
        case sizeBytes = "size_bytes"
    }
}

/// A part of an app's data that can be deleted on its own.
struct DataRow: Identifiable, Codable, Hashable {
    let id: String
    let kind: String
    let name: String
    let path: String?
    let files: Int?
    let sizeBytes: Int64
    /// Media only: what is older than 30, 90 and 365 days.
    let older: [String: Amount]?
    let warning: String?
    let byName: Bool?
    let database: Bool?
    let unreadable: Bool?

    var isMedia: Bool { kind != "folder" && kind != "file" }

    enum CodingKeys: String, CodingKey {
        case id, kind, name, path, files, older, warning, database, unreadable
        case sizeBytes = "size_bytes"
        case byName = "by_name"
    }
}

struct AppDataReport: Codable {
    let rows: [DataRow]
    let otherBytes: Int64
    /// Sent back as it came, so the engine knows which rows were on screen.
    let takenAt: String

    enum CodingKeys: String, CodingKey {
        case rows
        case otherBytes = "other_bytes"
        case takenAt = "taken_at"
    }
}

struct AppsReport: Codable {
    let apps: [InstalledApp]
    let pending: [UninstallItem]
}

struct AppSettings: Codable, Equatable {
    var scanRoots: [String]
    var worktreeRecentHours: Int
    var worktreeAutoDays: Int
    var idleProjectDays: Int
    var oldProjectDays: Int
    var largeFileMinMB: Int64
    var installerOldDays: Int
    var buildxKeepGB: Int
    var autoCleanSafeDaily: Bool
    var lowDiskAlerts: Bool
    var lowDiskThresholdGB: Int
    var language: String
    var menuBarDisplay: String
    var patchBackupDir: String
    var excludePaths: [String]
    var useTrash: Bool

    enum CodingKeys: String, CodingKey {
        case scanRoots = "scan_roots"
        case worktreeRecentHours = "worktree_recent_hours"
        case worktreeAutoDays = "worktree_auto_days"
        case idleProjectDays = "idle_project_days"
        case oldProjectDays = "old_project_days"
        case largeFileMinMB = "large_file_min_mb"
        case installerOldDays = "installer_old_days"
        case buildxKeepGB = "buildx_keep_gb"
        case autoCleanSafeDaily = "auto_clean_safe_daily"
        case lowDiskAlerts = "low_disk_alerts"
        case lowDiskThresholdGB = "low_disk_threshold_gb"
        case language
        case menuBarDisplay = "menu_bar_display"
        case patchBackupDir = "patch_backup_dir"
        case excludePaths = "exclude_paths"
        case useTrash = "use_trash"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        scanRoots = try c.decodeIfPresent([String].self, forKey: .scanRoots) ?? []
        worktreeRecentHours = try c.decodeIfPresent(Int.self, forKey: .worktreeRecentHours) ?? 4
        worktreeAutoDays = try c.decodeIfPresent(Int.self, forKey: .worktreeAutoDays) ?? 7
        idleProjectDays = try c.decodeIfPresent(Int.self, forKey: .idleProjectDays) ?? 14
        oldProjectDays = try c.decodeIfPresent(Int.self, forKey: .oldProjectDays) ?? 90
        largeFileMinMB = try c.decodeIfPresent(Int64.self, forKey: .largeFileMinMB) ?? 250
        installerOldDays = try c.decodeIfPresent(Int.self, forKey: .installerOldDays) ?? 7
        buildxKeepGB = try c.decodeIfPresent(Int.self, forKey: .buildxKeepGB) ?? 2
        autoCleanSafeDaily = try c.decodeIfPresent(Bool.self, forKey: .autoCleanSafeDaily) ?? false
        lowDiskAlerts = try c.decodeIfPresent(Bool.self, forKey: .lowDiskAlerts) ?? true
        lowDiskThresholdGB = try c.decodeIfPresent(Int.self, forKey: .lowDiskThresholdGB) ?? 10
        language = try c.decodeIfPresent(String.self, forKey: .language) ?? "auto"
        menuBarDisplay = try c.decodeIfPresent(String.self, forKey: .menuBarDisplay) ?? "safe"
        patchBackupDir = try c.decodeIfPresent(String.self, forKey: .patchBackupDir) ?? ""
        excludePaths = try c.decodeIfPresent([String].self, forKey: .excludePaths) ?? []
        useTrash = try c.decodeIfPresent(Bool.self, forKey: .useTrash) ?? false
    }
}
