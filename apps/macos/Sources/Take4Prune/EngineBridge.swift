import AppKit
import Foundation
import ServiceManagement
import SwiftUI
import UserNotifications

@MainActor
final class PruneStore: ObservableObject {
    @Published var report: ScanReport?
    @Published var settings: AppSettings?
    @Published var history: HistorySummary?
    @Published var isScanning: Bool = false
    @Published var isCleaning: Bool = false
    @Published var isEmptyingTrash: Bool = false
    /// Last attempt to empty the Trash, when something stayed behind.
    @Published var trashFailure: CleanItemOutcome?
    @Published var lastBannerMessage: String?
    @Published var lastError: String?
    @Published var selectedCategoryID: String?
    @Published var showingSettings: Bool = false
    @Published var showingHistory: Bool = false
    @Published var launchAtLoginEnabled: Bool = false

    // Uninstall. It lives here because the popover may close while macOS asks for the password.
    @Published var showingUninstall = false
    @Published var appsReport: AppsReport?
    /// What is open on screen; nil shows the list of apps.
    @Published var uninstallPlan: UninstallPlan?
    @Published var uninstallSelection: Set<String> = []
    @Published var openedApp: InstalledApp?
    @Published var appTab = AppTab.data
    @Published var appData: AppDataReport?
    @Published var dataSelection: Set<String> = []
    /// Age limit for media, in days. 0 means any age.
    @Published var dataAge = 0
    @Published var isLoadingApps = false
    @Published var isLoadingPlan = false

    private let lastLowDiskAlertKey = "take4prune.lastLowDiskAlertAt"
    private let lastAutoCleanKey = "take4prune.lastAutoCleanAt"

    let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let raw = try container.decode(String.self)
            let normalized: String
            if let dotIdx = raw.firstIndex(of: ".") {
                let afterDot = raw.index(after: dotIdx)
                let tzIdx = raw[afterDot...].firstIndex(where: { $0 == "Z" || $0 == "+" || $0 == "-" }) ?? raw.endIndex
                let frac = String(raw[afterDot..<tzIdx])
                let trimmed = String(frac.prefix(3)).padding(toLength: 3, withPad: "0", startingAt: 0)
                normalized = String(raw[..<afterDot]) + trimmed + String(raw[tzIdx...])
            } else {
                normalized = raw
            }

            let isoFrac = ISO8601DateFormatter()
            isoFrac.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            if let dt = isoFrac.date(from: normalized) {
                return dt
            }
            let iso = ISO8601DateFormatter()
            iso.formatOptions = [.withInternetDateTime]
            if let dt = iso.date(from: raw) {
                return dt
            }
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Invalid date: \(raw)")
        }
        return d
    }()

    private var refreshTimer: Timer?

    init() {
        refreshLaunchAtLoginStatus()
        requestNotificationPermissionIfNeeded()

        Task {
            await loadSettings()
            await loadHistory()
            await scan()
            await maybeRunDailyAutoClean()
        }

        // Auto-refresh every 30 minutes in background + check low disk alerts & daily auto-clean
        refreshTimer = Timer.scheduledTimer(withTimeInterval: 1800, repeats: true) { [weak self] _ in
            Task { @MainActor [weak self] in
                await self?.scan()
                await self?.maybeRunDailyAutoClean()
            }
        }
    }

    var l10n: L10n {
        L10n(lang: AppLang.resolve(settings?.language))
    }

    /// Off by default: what the user picks is deleted for good.
    var useTrash: Bool { settings?.useTrash ?? false }

    var selectedCategory: CategoryReport? {
        guard let id = selectedCategoryID, let report else { return nil }
        return report.categories.first { $0.id == id }
    }

    var trashCategory: CategoryReport? {
        report?.categories.first { $0.id == "trash" }
    }

    var isLowDisk: Bool {
        guard let report else { return false }
        let thresholdGB = UInt64(max(settings?.lowDiskThresholdGB ?? 10, 1))
        return report.disk.freeBytes < thresholdGB * 1_000_000_000
    }

    var menuBarLabel: String {
        guard let report else {
            return isScanning ? "…" : "0 GB"
        }
        switch settings?.menuBarDisplay ?? "safe" {
        case "total":
            return Formatters.menuBarReclaimable(report.grandTotalBytes)
        case "free":
            return Formatters.menuBarReclaimable(Int64(min(report.disk.freeBytes, UInt64(Int64.max))))
        default:
            return Formatters.menuBarReclaimable(report.safeTotalBytes)
        }
    }

    var menuBarTooltip: String {
        guard let report else { return "Take4Prune — \(l10n.scanning)" }
        return "Take4Prune: \(Formatters.bytes(report.safeTotalBytes)) \(l10n.safeWord) · \(Formatters.bytes(report.reviewTotalBytes)) \(l10n.toReviewWord)"
    }

    func engineBinaryPath() -> String? {
        let fm = FileManager.default
        var candidates: [String] = []

        if let bundleExec = Bundle.main.executableURL {
            let contentsDir = bundleExec.deletingLastPathComponent().deletingLastPathComponent()
            candidates.append(contentsDir.appendingPathComponent("Helpers/take4prune").path)
            candidates.append(bundleExec.deletingLastPathComponent().appendingPathComponent("take4prune").path)
        }
        if let resURL = Bundle.main.resourceURL {
            candidates.append(resURL.appendingPathComponent("take4prune").path)
        }

        let cwd = fm.currentDirectoryPath
        candidates.append(cwd + "/build/take4prune-core")
        candidates.append(cwd + "/../../build/take4prune-core")
        candidates.append("/usr/local/bin/take4prune")
        candidates.append("/opt/homebrew/bin/take4prune")

        for path in candidates {
            if fm.isExecutableFile(atPath: path) {
                return path
            }
        }
        return nil
    }

    /// Runs before a clean publishes its result, because `scan()` clears the messages on screen.
    func refreshAfterClean(keepingError: Bool = false) async {
        await loadHistory()
        // A scan that started before the clean ended would leave old numbers on screen.
        while isScanning { try? await Task.sleep(for: .milliseconds(200)) }
        await scan(keepingError: keepingError)
    }

    func scan(keepingError: Bool = false) async {
        guard !isScanning else { return }
        isScanning = true
        if !keepingError { lastError = nil }
        trashFailure = nil
        defer { isScanning = false }

        do {
            let data = try await runEngine(arguments: ["scan", "--json"])
            let decoded = try decoder.decode(ScanReport.self, from: data)
            self.report = decoded
            checkLowDiskAlert(report: decoded)
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    func cleanSafe() async {
        guard !isCleaning else { return }
        isCleaning = true
        lastError = nil
        lastBannerMessage = nil
        defer { isCleaning = false }

        do {
            let data = try await runEngine(arguments: ["clean", "--safe", "--json"])
            let res = try decoder.decode(CleanResult.self, from: data)
            await refreshAfterClean()
            if res.cleanedCount > 0 {
                lastBannerMessage = l10n.reclaimedBanner(Formatters.bytes(res.reclaimedBytes), count: res.cleanedCount) + res.notes
            } else if res.failedCount == 0 {
                lastBannerMessage = l10n.allClean
            }
            if let failed = res.outcomes.first(where: { !$0.success }) {
                // The error hides the banner, so it also says what was reclaimed.
                lastError = [lastBannerMessage, failed.error].compactMap { $0 }.joined(separator: " · ")
                lastBannerMessage = nil
            }
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    func cleanItems(ids: [String]) async {
        guard !ids.isEmpty, !isCleaning else { return }
        isCleaning = true
        lastError = nil
        lastBannerMessage = nil
        trashFailure = nil
        defer { isCleaning = false }

        do {
            let joined = ids.joined(separator: ",")
            let data = try await runEngine(arguments: ["clean", "--ids", joined, "--json"])
            let res = try decoder.decode(CleanResult.self, from: data)
            await refreshAfterClean()
            let patchCount = res.outcomes.filter { ($0.patchPath ?? "").isEmpty == false }.count
            let trashOutcome = res.outcomes.first { $0.action == "empty_trash" }
            if let trashOutcome, trashOutcome.success, res.outcomes.count == 1 {
                lastBannerMessage = l10n.trashEmptied(res.reclaimedBytes)
            } else if res.cleanedCount > 0 {
                var msg = l10n.reclaimedBanner(Formatters.bytes(res.reclaimedBytes), count: res.cleanedCount)
                if patchCount > 0 {
                    msg += " · \(patchCount) .patch"
                }
                lastBannerMessage = msg + res.notes
            }
            if let trashOutcome, !trashOutcome.success {
                trashFailure = trashOutcome
            }
            if let failed = res.outcomes.first(where: { !$0.success && $0.action != "empty_trash" }) {
                lastError = failed.error ?? "Some items could not be cleaned"
            } else if res.outcomes.isEmpty {
                lastError = l10n.nothingCleanedStale
            }
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    func emptyTrash() async {
        // A clean can start while the confirmation is open. Waiting for it would also
        // delete whatever that clean moves to the Trash, so ask the user to try again.
        guard !isCleaning else {
            if !isEmptyingTrash { lastError = l10n.trashBusy }
            return
        }
        guard let item = trashCategory?.items.first else { return }
        isEmptyingTrash = true
        defer { isEmptyingTrash = false }
        await cleanItems(ids: [item.id])
    }

    func loadHistory() async {
        do {
            let data = try await runEngine(arguments: ["history", "--json"])
            self.history = try decoder.decode(HistorySummary.self, from: data)
        } catch {
            // Keep existing history
        }
    }

    func excludePath(_ path: String) async {
        do {
            let data = try await runEngine(arguments: ["exclude", "--add", path])
            self.settings = try decoder.decode(AppSettings.self, from: data)
            lastBannerMessage = l10n.itemIgnoredBanner
            await scan()
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    func removeExcludedPath(_ path: String) async {
        do {
            let data = try await runEngine(arguments: ["exclude", "--remove", path])
            self.settings = try decoder.decode(AppSettings.self, from: data)
            await scan()
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    func loadSettings() async {
        do {
            let data = try await runEngine(arguments: ["settings"])
            let cfg = try decoder.decode(AppSettings.self, from: data)
            self.settings = cfg
        } catch {
            // Keep nil if not yet loaded
        }
    }

    func saveSettings(_ cfg: AppSettings) async {
        do {
            let encoded = try JSONEncoder().encode(cfg)
            guard let jsonStr = String(data: encoded, encoding: .utf8) else { return }
            let data = try await runEngine(arguments: ["settings", "--set-json", jsonStr])
            self.settings = try decoder.decode(AppSettings.self, from: data)
            lastBannerMessage = l10n.settingsSavedBanner
            await scan()
        } catch {
            self.lastError = error.localizedDescription
        }
    }

    // MARK: - Launch at Login (macOS 14+ SMAppService)

    func refreshLaunchAtLoginStatus() {
        launchAtLoginEnabled = (SMAppService.mainApp.status == .enabled)
    }

    func setLaunchAtLogin(_ enabled: Bool) {
        do {
            if enabled {
                try SMAppService.mainApp.register()
            } else {
                try SMAppService.mainApp.unregister()
            }
        } catch {
            lastError = error.localizedDescription
        }
        refreshLaunchAtLoginStatus()
    }

    // MARK: - Daily Safe Auto-Clean & Low-Disk Notifications

    private func maybeRunDailyAutoClean() async {
        guard settings?.autoCleanSafeDaily == true,
              let report,
              report.safeTotalBytes >= 50 * 1024 * 1024 else { return }

        let lastRun = UserDefaults.standard.double(forKey: lastAutoCleanKey)
        let now = Date().timeIntervalSince1970
        guard now - lastRun >= 86_400 else { return }

        UserDefaults.standard.set(now, forKey: lastAutoCleanKey)
        let beforeSafe = report.safeTotalBytes
        await cleanSafe()
        sendNotification(
            title: "Take4Prune",
            body: l10n.isPT
                ? "Auto-limpeza diária liberou ~\(Formatters.bytes(beforeSafe)) com segurança."
                : "Daily auto-clean safely reclaimed ~\(Formatters.bytes(beforeSafe))."
        )
    }

    private func checkLowDiskAlert(report: ScanReport) {
        guard settings?.lowDiskAlerts ?? true else { return }
        let thresholdGB = UInt64(max(settings?.lowDiskThresholdGB ?? 10, 1))
        guard report.disk.freeBytes < thresholdGB * 1_000_000_000 else { return }

        let lastAlert = UserDefaults.standard.double(forKey: lastLowDiskAlertKey)
        let now = Date().timeIntervalSince1970
        guard now - lastAlert >= 6 * 3600 else { return } // 6-hour cooldown
        UserDefaults.standard.set(now, forKey: lastLowDiskAlertKey)

        let freeStr = Formatters.bytes(report.disk.freeBytes)
        let safeStr = Formatters.bytes(report.safeTotalBytes)
        let title = l10n.isPT ? "Disco quase cheio (\(freeStr) livres)" : "Low disk space (\(freeStr) free)"
        let body: String
        if report.safeTotalBytes > 0 {
            body = l10n.isPT
                ? "Take4Prune pode liberar ~\(safeStr) com segurança agora."
                : "Take4Prune can safely reclaim ~\(safeStr) right now."
        } else {
            body = l10n.isPT
                ? "Abra o Take4Prune para revisar arquivos grandes e worktrees."
                : "Open Take4Prune to review large files and worktrees."
        }
        sendNotification(title: title, body: body)
    }

    private func requestNotificationPermissionIfNeeded() {
        guard Bundle.main.bundleIdentifier != nil else { return }
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { _, _ in }
    }

    private func sendNotification(title: String, body: String) {
        if Bundle.main.bundleIdentifier != nil {
            let content = UNMutableNotificationContent()
            content.title = title
            content.body = body
            content.sound = .default
            let req = UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil)
            UNUserNotificationCenter.current().add(req) { _ in }
        }
    }

    func openFullDiskAccessSettings() {
        if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles") {
            NSWorkspace.shared.open(url)
        }
    }

    func revealInFinder(path: String) {
        let url = URL(fileURLWithPath: path)
        NSWorkspace.shared.activateFileViewerSelecting([url])
    }

    func openPatchBackupsFolder() {
        let dir = settings?.patchBackupDir ?? (NSHomeDirectory() + "/.take4prune/patches")
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        NSWorkspace.shared.open(URL(fileURLWithPath: dir))
    }

    func runEngine(arguments: [String]) async throws -> Data {
        guard let binary = engineBinaryPath() else {
            throw NSError(
                domain: "Take4Prune",
                code: 1,
                userInfo: [NSLocalizedDescriptionKey: "Take4Prune core engine binary not found. Run scripts/build-macos-app.sh."]
            )
        }

        // The engine explains reviews and refusals in the app's language.
        let environment = ProcessInfo.processInfo.environment
            .merging(["TAKE4PRUNE_LANG": l10n.isPT ? "pt-BR" : "en"]) { $1 }

        return try await withCheckedThrowingContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                let process = Process()
                process.executableURL = URL(fileURLWithPath: binary)
                process.arguments = arguments
                process.environment = environment

                let outPipe = Pipe()
                let errPipe = Pipe()
                process.standardOutput = outPipe
                process.standardError = errPipe

                do {
                    try process.run()
                    let outData = outPipe.fileHandleForReading.readDataToEndOfFile()
                    let errData = errPipe.fileHandleForReading.readDataToEndOfFile()
                    process.waitUntilExit()

                    if process.terminationStatus != 0 {
                        let errMsg = String(data: errData, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines)
                        let msg = (errMsg?.isEmpty == false) ? errMsg! : "Engine exited with status \(process.terminationStatus)"
                        continuation.resume(throwing: NSError(domain: "Take4Prune", code: Int(process.terminationStatus), userInfo: [NSLocalizedDescriptionKey: msg]))
                        return
                    }
                    continuation.resume(returning: outData)
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }
}
