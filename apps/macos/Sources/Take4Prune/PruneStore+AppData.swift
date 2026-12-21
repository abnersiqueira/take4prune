import Foundation

extension PruneStore {
    func openApp(_ app: InstalledApp) async {
        guard !isLoadingPlan, !isCleaning else { return }
        openedApp = app
        appTab = .data
        appData = nil
        dataAge = 0
        lastError = nil
        lastBannerMessage = nil
        await loadAppData()
    }

    func closeApp() {
        openedApp = nil
        appData = nil
        uninstallPlan = nil
    }

    func loadAppData() async {
        guard let app = openedApp, !isLoadingPlan else { return }
        isLoadingPlan = true
        defer { isLoadingPlan = false }
        dataSelection = []
        do {
            appData = try decoder.decode(AppDataReport.self, from: try await runEngine(arguments: ["apps", "--app", app.path, "--data", "--json"]))
        } catch {
            appData = nil
            lastError = error.localizedDescription
        }
    }

    /// What a row holds under the current age limit, which only applies to media.
    func amount(_ row: DataRow) -> Amount {
        guard row.isMedia, dataAge > 0 else { return Amount(files: row.files, sizeBytes: row.sizeBytes) }
        return row.older?[String(dataAge)] ?? Amount(files: 0, sizeBytes: 0)
    }

    func canRemove(_ row: DataRow) -> Bool {
        row.unreadable != true && (!row.isMedia || amount(row).files ?? 0 > 0)
    }

    var selectedData: [DataRow] {
        (appData?.rows ?? []).filter { dataSelection.contains($0.id) && canRemove($0) }
    }

    func removeSelectedData() async {
        let rows = selectedData
        guard let app = openedApp, let data = appData, !rows.isEmpty, !isCleaning else { return }
        let ids = rows.map { $0.isMedia && dataAge > 0 ? "\($0.id)@\(dataAge)" : $0.id }.joined(separator: ",")
        isCleaning = true
        lastError = nil
        lastBannerMessage = nil

        guard await quit(app) else {
            isCleaning = false
            lastError = l10n.appStillOpen(app.name)
            return
        }
        do {
            let result = try decoder.decode(CleanResult.self, from: try await runEngine(arguments: ["data", "--ids", ids, "--seen", data.takenAt, "--json"]))
            show(result, note: nil)
        } catch {
            lastError = error.localizedDescription
        }
        await loadAppData()
        isCleaning = false // the full scan below takes a while and must not hold the screen
        await loadApps()
        await refreshAfterClean(keepingError: true)
    }
}
