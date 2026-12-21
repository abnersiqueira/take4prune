import AppKit
import SwiftUI

/// The list of installed apps, with what is still pending on top.
struct UninstallView: View {
    @ObservedObject var store: PruneStore
    @State private var search = ""

    private var l10n: L10n { store.l10n }
    private var pending: [UninstallItem] { store.appsReport?.pending ?? [] }
    private var isBusy: Bool { store.isLoadingPlan || store.isCleaning }

    private var apps: [InstalledApp] {
        let all = store.appsReport?.apps ?? []
        return search.isEmpty ? all : all.filter { $0.name.localizedStandardContains(search) }
    }

    var body: some View {
        VStack(spacing: 0) {
            UninstallTopBar(title: l10n.appsTitle, l10n: l10n, isLoading: store.isLoadingApps || isBusy) {
                store.showingUninstall = false
            }

            TextField(l10n.searchApps, text: $search)
                .textFieldStyle(.roundedBorder)
                .font(.system(size: 13))
                .padding(.horizontal, 14)
                .padding(.vertical, 10)

            ScrollView(.vertical, showsIndicators: false) {
                LazyVStack(alignment: .leading, spacing: 8) {
                    StatusPill(store: store)

                    if !pending.isEmpty {
                        UninstallSectionHeader(title: l10n.pendingTitle, color: Theme.amber)
                        ForEach(pending) { pendingRow($0) }
                    }

                    if store.appsReport == nil {
                        if store.isLoadingApps { loading }
                    } else if apps.isEmpty {
                        Text(l10n.noAppsFound)
                            .font(.system(size: 12.5))
                            .foregroundColor(Theme.textSecondary)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 32)
                    } else {
                        ForEach(apps) { app in
                            appRow(app)
                        }
                    }

                    if store.appsReport != nil, search.isEmpty {
                        leftoversRow
                    }
                }
                .padding(.horizontal, 14)
                .padding(.bottom, 14)
            }
            .disabled(isBusy)
        }
        .task { await store.loadApps() }
    }

    private var loading: some View {
        VStack(spacing: 10) {
            ProgressView()
            Text(l10n.measuringApps)
                .font(.system(size: 12.5))
                .foregroundColor(Theme.textSecondary)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 48)
    }

    private func appRow(_ app: InstalledApp) -> some View {
        Button {
            Task { await store.openApp(app) }
        } label: {
            HStack(spacing: 10) {
                Image(nsImage: NSWorkspace.shared.icon(forFile: app.path))
                    .resizable()
                    .frame(width: 28, height: 28)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(app.name)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(Theme.textPrimary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    if app.byName == true {
                        Text(l10n.includesByName)
                            .font(.system(size: 10.5))
                            .foregroundColor(Theme.textSecondary)
                    }
                }
                if app.needsPassword {
                    Image(systemName: "lock.fill")
                        .font(.system(size: 10))
                        .foregroundColor(Theme.textSecondary)
                        .help(l10n.needsAdminPassword)
                        .accessibilityLabel(l10n.needsAdminPassword)
                }
                Spacer(minLength: 8)
                Text(Formatters.bytes(app.sizeBytes))
                    .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(Theme.textPrimary)
                RowChevron()
            }
            .uninstallCard()
        }
        .buttonStyle(.plain)
    }

    private var leftoversRow: some View {
        Button {
            Task { await store.openLeftovers() }
        } label: {
            HStack(spacing: 10) {
                Image(systemName: "archivebox")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(Theme.textPrimary.opacity(0.85))
                    .frame(width: 28, height: 28)
                    .accessibilityHidden(true)
                Text(l10n.leftoversTitle)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(Theme.textPrimary)
                Spacer(minLength: 8)
                RowChevron()
            }
            .uninstallCard()
        }
        .buttonStyle(.plain)
        .padding(.top, 6)
    }

    private func pendingRow(_ item: UninstallItem) -> some View {
        let app = item.appPath.map { (($0 as NSString).lastPathComponent as NSString).deletingPathExtension } ?? ""
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(item.name)
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(Theme.textPrimary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    Text(l10n.pendingFrom(app))
                        .font(.system(size: 11))
                        .foregroundColor(Theme.textSecondary)
                }
                Spacer(minLength: 8)
                Text(item.sizeLabel(l10n))
                    .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                    .foregroundColor(Theme.textPrimary)
            }
            HStack(spacing: 8) {
                Button(l10n.tryAgain) { Task { await store.retryPending(item) } }
                Button(l10n.showInFinder) { store.revealInFinder(path: item.path) }
            }
            .controlSize(.small)
        }
        .uninstallCard()
    }
}

// MARK: - Shared with the detail screen

struct UninstallTopBar: View {
    let title: String
    let l10n: L10n
    let isLoading: Bool
    let onBack: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Button {
                withAnimation(.easeInOut(duration: 0.16)) { onBack() }
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 12, weight: .bold))
                    Text(l10n.back)
                        .font(.system(size: 12.5, weight: .medium))
                }
                .foregroundColor(Theme.textSecondary)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Spacer()
            Text(title)
                .font(.system(size: 13.5, weight: .bold))
                .foregroundColor(Theme.textPrimary)
                .lineLimit(1)
                .truncationMode(.middle)
            Spacer()

            ProgressView()
                .controlSize(.small)
                .opacity(isLoading ? 1 : 0)
                .accessibilityHidden(!isLoading)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .bottom)
    }
}

struct UninstallSectionHeader: View {
    let title: String
    let color: Color

    var body: some View {
        Text(title.uppercased())
            .font(.system(size: 10.5, weight: .bold))
            .foregroundColor(color)
            .padding(.top, 4)
            .accessibilityAddTraits(.isHeader)
    }
}

struct RowChevron: View {
    var body: some View {
        Image(systemName: "chevron.right")
            .font(.system(size: 11, weight: .semibold))
            .foregroundColor(Theme.textSecondary)
            .accessibilityHidden(true)
    }
}

extension UninstallItem {
    func sizeLabel(_ l10n: L10n) -> String {
        unreadable == true ? l10n.noAccess : Formatters.bytes(sizeBytes)
    }
}

extension View {
    func uninstallCard(selected: Bool = false) -> some View {
        self
            .padding(11)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(RoundedRectangle(cornerRadius: 11, style: .continuous).fill(selected ? Theme.cardHover : Theme.card))
            .overlay(
                RoundedRectangle(cornerRadius: 11, style: .continuous)
                    .stroke(selected ? Theme.emerald.opacity(0.45) : Theme.border, lineWidth: 1)
            )
            .contentShape(Rectangle())
    }
}
