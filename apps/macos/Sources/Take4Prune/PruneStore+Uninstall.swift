import AppKit
import Foundation

extension PruneStore {
    func loadApps() async {
        guard !isLoadingApps else { return }
        isLoadingApps = true
        defer { isLoadingApps = false }
        do {
            appsReport = try decoder.decode(AppsReport.self, from: try await runEngine(arguments: ["apps", "--json"]))
        } catch {
            lastError = error.localizedDescription
        }
    }

    func openUninstall(_ app: InstalledApp) async {
        await openPlan(["apps", "--app", app.path, "--json"])
    }

    func openLeftovers() async {
        await openPlan(["leftovers", "--json"])
    }

    private func openPlan(_ arguments: [String]) async {
        guard !isLoadingPlan, !isCleaning else { return }
        isLoadingPlan = true
        lastError = nil
        lastBannerMessage = nil
        defer { isLoadingPlan = false }
        do {
            let plan = try decoder.decode(UninstallPlan.self, from: try await runEngine(arguments: arguments))
            uninstallSelection = Set(plan.items.filter(\.selected).map(\.id))
            uninstallPlan = plan
        } catch {
            lastError = error.localizedDescription
        }
    }

    func uninstallSelected() async {
        guard let plan = uninstallPlan, !isCleaning else { return }
        let items = plan.items.filter { $0.canRemove && uninstallSelection.contains($0.id) }
        await uninstall(items, from: plan.app)
    }

    func retryPending(_ item: UninstallItem) async {
        await uninstall([item], from: nil)
    }

    private func uninstall(_ items: [UninstallItem], from app: InstalledApp?) async {
        guard !items.isEmpty, !isCleaning else { return }
        isCleaning = true
        lastError = nil
        lastBannerMessage = nil
        defer { isCleaning = false }

        if let app, await !quit(app) {
            lastError = l10n.appStillOpen(app.name)
            return
        }
        do {
            let ids = items.map(\.id).joined(separator: ",")
            let result = try decoder.decode(CleanResult.self, from: try await runEngine(arguments: ["uninstall", "--ids", ids, "--json"]))
            let appIsGone = app.map { !FileManager.default.fileExists(atPath: $0.path) } ?? false
            // Whatever failed after the app was gone is now a pending item on the list.
            if result.failedCount == 0 || appIsGone {
                closeApp()
            }
            await loadApps()
            await refreshAfterClean()

            show(result, note: appIsGone ? app?.cask.map(l10n.caskHint) : nil)
        } catch {
            lastError = error.localizedDescription
        }
    }

    func show(_ result: CleanResult, note: String?) {
        var message: String?
        if result.trashedBytes > 0 {
            message = l10n.movedToTrash(Formatters.bytes(result.trashedBytes))
        } else if result.cleanedCount > 0 || result.reclaimedBytes > 0 {
            message = l10n.reclaimedBanner(Formatters.bytes(result.reclaimedBytes), count: result.cleanedCount)
        }
        if let note {
            message = [message, note].compactMap { $0 }.joined(separator: " ")
        }
        if let failed = result.outcomes.first(where: { !$0.success }) {
            // The error hides the banner, so it also says what was removed.
            lastError = [message, "\(failed.name): \(failed.error ?? "")"].compactMap { $0 }.joined(separator: " · ")
        } else {
            lastBannerMessage = message
        }
    }

    /// Asks the app to quit, as the Dock does, so it can save or refuse.
    func quit(_ app: InstalledApp) async -> Bool {
        let path = URL(fileURLWithPath: app.path).standardizedFileURL.path
        let open = NSWorkspace.shared.runningApplications.filter { $0.bundleURL?.standardizedFileURL.path == path }
        open.forEach { $0.terminate() }
        for _ in 0..<50 where open.contains(where: { !$0.isTerminated }) {
            try? await Task.sleep(for: .milliseconds(200))
        }
        return open.allSatisfy(\.isTerminated)
    }
}
