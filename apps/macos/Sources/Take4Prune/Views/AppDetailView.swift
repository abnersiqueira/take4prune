import SwiftUI

enum AppTab { case data, uninstall }

/// One app: what its data is made of, and uninstalling it.
struct AppDetailView: View {
    @ObservedObject var store: PruneStore
    let app: InstalledApp

    private var l10n: L10n { store.l10n }

    var body: some View {
        VStack(spacing: 0) {
            UninstallTopBar(title: app.name, l10n: l10n, isLoading: store.isLoadingPlan || store.isCleaning) {
                store.closeApp()
            }

            Picker(l10n.appSections, selection: $store.appTab) {
                Text(l10n.dataTab).tag(AppTab.data)
                Text(l10n.uninstallTab).tag(AppTab.uninstall)
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(.horizontal, 14)
            .padding(.top, 10)
            .disabled(store.isLoadingPlan || store.isCleaning)
            .onChange(of: store.appTab) { _, tab in
                Task {
                    // The other tab may have removed something.
                    if tab == .data { await store.loadAppData() } else { await store.openUninstall(app) }
                }
            }

            switch store.appTab {
            case .data:
                AppDataView(store: store, app: app)
            case .uninstall:
                if let plan = store.uninstallPlan {
                    UninstallDetailView(store: store, plan: plan)
                } else {
                    StatusPill(store: store).padding(14)
                    Spacer()
                }
            }
        }
    }
}
