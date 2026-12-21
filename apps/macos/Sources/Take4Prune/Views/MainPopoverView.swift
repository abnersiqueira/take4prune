import AppKit
import SwiftUI

struct MainPopoverView: View {
    @ObservedObject var store: PruneStore
    @State private var confirmSafeClean = false
    @State private var confirmEmptyTrash = false

    private var l10n: L10n { store.l10n }

    var body: some View {
        VStack(spacing: 0) {
            if store.showingSettings {
                SettingsView(store: store)
            } else if store.showingHistory {
                HistoryView(store: store)
            } else if store.showingUninstall {
                if let app = store.openedApp {
                    AppDetailView(store: store, app: app)
                } else if let plan = store.uninstallPlan {
                    UninstallDetailView(store: store, plan: plan)
                } else {
                    UninstallView(store: store)
                }
            } else if let cat = store.selectedCategory {
                CategoryDetailView(store: store, category: cat)
            } else {
                overviewContent
            }
        }
        .frame(width: 400, height: 610)
        .background(Theme.bg)
        .preferredColorScheme(.dark)
    }

    private var overviewContent: some View {
        VStack(spacing: 0) {
            headerBar

            ScrollView(.vertical, showsIndicators: false) {
                VStack(spacing: 10) {
                    if let report = store.report, !report.fullDiskAccess {
                        fullDiskAccessBanner
                    }

                    StatusPill(store: store)

                    heroDiskCard

                    trashCard

                    uninstallCard

                    if let diff = store.report?.diff, !diff.topGrowth.isEmpty {
                        growthRadarCard(diff)
                    }

                    if let report = store.report {
                        LazyVStack(spacing: 8) {
                            ForEach(report.categories) { cat in
                                CategoryRowCard(category: cat, l10n: l10n) {
                                    withAnimation(.easeInOut(duration: 0.16)) {
                                        store.selectedCategoryID = cat.id
                                    }
                                }
                            }
                        }
                    } else if store.isScanning {
                        VStack(spacing: 10) {
                            ProgressView()
                                .controlSize(.regular)
                            Text(l10n.scanningCategories)
                                .font(.system(size: 12.5))
                                .foregroundColor(Theme.textSecondary)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 48)
                    }
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, 14)
            }

            footerBar
        }
        .confirmationDialog(
            l10n.confirmSafeTitle,
            isPresented: $confirmSafeClean,
            titleVisibility: .visible
        ) {
            Button(l10n.confirmCleanAmount(Formatters.bytes(store.report?.safeTotalBytes ?? 0)), role: .destructive) {
                Task { await store.cleanSafe() }
            }
            Button(l10n.cancel, role: .cancel) {}
        } message: {
            Text(l10n.confirmSafeMsg)
        }
    }

    private var headerBar: some View {
        HStack {
            HStack(spacing: 8) {
                if let icon = BrandIcon.appIconImage() {
                    Image(nsImage: icon)
                        .resizable()
                        .interpolation(.high)
                        .frame(width: 20, height: 20)
                        .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                } else {
                    Image(nsImage: BrandIcon.menuBarImage)
                        .foregroundColor(Theme.emerald)
                }
                Text("Take4Prune")
                    .font(.system(size: 14, weight: .bold))
                    .foregroundColor(Theme.textPrimary)
            }

            Spacer()

            if store.isScanning {
                HStack(spacing: 5) {
                    ProgressView()
                        .controlSize(.mini)
                    Text(l10n.scanning)
                        .font(.system(size: 12))
                        .foregroundColor(Theme.textSecondary)
                }
            } else {
                Text(Formatters.relativeScanTime(store.report?.scannedAt, l10n: l10n))
                    .font(.system(size: 12))
                    .foregroundColor(Theme.textSecondary)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(Theme.bg)
        .overlay(
            Rectangle()
                .fill(Theme.border)
                .frame(height: 1),
            alignment: .bottom
        )
    }

    private var fullDiskAccessBanner: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(l10n.fdaMessage)
                .font(.system(size: 11.5))
                .foregroundColor(Theme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)

            HStack(spacing: 10) {
                Button(l10n.openSystemSettings) {
                    store.openFullDiskAccessSettings()
                }
                .font(.system(size: 12, weight: .semibold))
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(RoundedRectangle(cornerRadius: 7).fill(Color.white.opacity(0.14)))
                .foregroundColor(Theme.textPrimary)
                .buttonStyle(.plain)

                Button(l10n.checkAgain) {
                    Task { await store.scan() }
                }
                .font(.system(size: 12, weight: .medium))
                .foregroundColor(Theme.textSecondary)
                .buttonStyle(.plain)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(Theme.border, lineWidth: 1))
    }

    private var heroDiskCard: some View {
        let disk = store.report?.disk
        let safeBytes = store.report?.safeTotalBytes ?? 0

        return VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(disk != nil ? Formatters.bytes(disk!.freeBytes) : "—")
                    .font(.system(size: 28, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(store.isLowDisk ? Theme.amber : Theme.textPrimary)

                if let disk {
                    Text(l10n.freeOf(Formatters.bytes(disk.totalBytes)))
                        .font(.system(size: 13))
                        .foregroundColor(Theme.textSecondary)
                }

                Spacer()

                if store.isLowDisk {
                    HStack(spacing: 4) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 10))
                        Text(l10n.lowDiskBadge)
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Capsule().fill(Theme.amber.opacity(0.18)))
                    .foregroundColor(Theme.amber)
                }
            }

            DiskCapacityBar(
                totalBytes: disk?.totalBytes ?? 1,
                usedBytes: disk?.usedBytes ?? 0,
                safeReclaimableBytes: safeBytes
            )

            HStack(alignment: .center) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.safeToReclaim)
                        .font(.system(size: 11.5))
                        .foregroundColor(Theme.textSecondary)
                    Text(safeBytes > 0 ? "~\(Formatters.bytes(safeBytes))" : l10n.allClean)
                        .font(.system(size: 20, weight: .bold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(safeBytes > 0 ? Theme.emerald : Theme.textSecondary)
                }

                Spacer()

                PrimaryActionButton(
                    title: isCleaningOther ? l10n.cleaning : l10n.cleanWhatsSafe,
                    isLoading: isCleaningOther,
                    isDisabled: safeBytes <= 0 || store.isScanning || store.isEmptyingTrash
                ) {
                    confirmSafeClean = true
                }
            }
        }
        .padding(16)
        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.card))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(store.isLowDisk ? Theme.amber.opacity(0.4) : Theme.border, lineWidth: 1)
        )
    }

    private var isCleaningOther: Bool { store.isCleaning && !store.isEmptyingTrash }

    private var trashStatus: String {
        guard let trash = store.trashCategory else {
            return store.isScanning ? l10n.scanning : l10n.notScanned
        }
        if trash.totalBytes > 0 { return "~\(Formatters.bytes(trash.totalBytes))" }
        if !trash.items.isEmpty { return l10n.trashHasItems }
        return trash.note == nil ? l10n.trashIsEmpty : l10n.trashUnreadable
    }

    private var uninstallCard: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.16)) { store.showingUninstall = true }
        } label: {
            HStack(spacing: 12) {
                Image(systemName: "square.grid.2x2")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(Theme.textPrimary.opacity(0.85))
                    .frame(width: 24, height: 24)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.appsTitle)
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(Theme.textPrimary)
                    Text(l10n.appsSubtitle)
                        .font(.system(size: 11.5))
                        .foregroundColor(Theme.textSecondary)
                }
                Spacer(minLength: 8)
                RowChevron()
            }
            .padding(.horizontal, 3) // lines up with the cards around it
            .uninstallCard()
        }
        .buttonStyle(.plain)
    }

    private var trashCard: some View {
        let isDisabled = store.trashCategory?.items.isEmpty ?? true || store.isScanning || store.isCleaning

        return VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 12) {
                Image(systemName: "trash")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(Theme.textPrimary.opacity(0.85))
                    .frame(width: 24, height: 24)
                    .accessibilityHidden(true)

                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.trashTitle)
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(Theme.textPrimary)
                    Text(trashStatus)
                        .font(.system(size: 11.5))
                        .monospacedDigit()
                        .foregroundColor(Theme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer(minLength: 8)

                Button {
                    confirmEmptyTrash = true
                } label: {
                    HStack(spacing: 6) {
                        if store.isEmptyingTrash {
                            ProgressView()
                                .controlSize(.mini)
                        }
                        Text(store.isEmptyingTrash ? l10n.emptyingTrash : l10n.emptyTrash)
                            .font(.system(size: 12, weight: .semibold))
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(RoundedRectangle(cornerRadius: 7).fill(Color.white.opacity(0.14)))
                    .foregroundColor(Theme.textPrimary)
                    .opacity(isDisabled && !store.isEmptyingTrash ? 0.45 : 1)
                }
                .buttonStyle(.plain)
                .disabled(isDisabled)
            }

            if let failure = store.trashFailure {
                trashFailureDetails(failure)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(store.trashFailure == nil ? Theme.border : Theme.amber.opacity(0.4), lineWidth: 1)
        )
        .confirmationDialog(
            l10n.confirmTrashTitle,
            isPresented: $confirmEmptyTrash,
            titleVisibility: .visible
        ) {
            Button(l10n.emptyTrash, role: .destructive) {
                Task { await store.emptyTrash() }
            }
            Button(l10n.cancel, role: .cancel) {}
        } message: {
            Text(l10n.confirmTrashMsg(store.trashCategory?.totalBytes ?? 0))
        }
    }

    private func trashFailureDetails(_ failure: CleanItemOutcome) -> some View {
        let remaining = failure.remaining ?? []
        let shown = remaining.prefix(3)
        let more = (failure.remainingCount ?? remaining.count) - shown.count

        return VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 11))
                    .foregroundColor(Theme.amber)
                    .accessibilityHidden(true)
                Text(l10n.trashPartial(failure.reclaimedBytes))
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundColor(Theme.textPrimary)
            }
            ForEach(shown, id: \.self) { item in
                (Text(item.name).foregroundColor(Theme.textPrimary)
                    + Text(" · \(l10n.remainingReason(item))").foregroundColor(Theme.textSecondary))
                    .font(.system(size: 11))
                    .lineLimit(2)
                    .truncationMode(.middle)
            }
            if more > 0 {
                Text(l10n.andMore(more))
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
            }
            if remaining.contains(where: \.permission) {
                Text(l10n.trashPermissionHint)
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                Button(l10n.openSystemSettings) {
                    store.openFullDiskAccessSettings()
                }
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundColor(Theme.textPrimary)
                .buttonStyle(.plain)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func growthRadarCard(_ diff: ScanDiff) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                HStack(spacing: 5) {
                    Image(systemName: "chart.line.uptrend.xyaxis")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(Theme.amber)
                    Text(l10n.growthRadarTitle)
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(Theme.textPrimary)
                }
                Spacer()
                Text(l10n.sinceTime(Formatters.shortTime(diff.baselineAt)))
                    .font(.system(size: 10.5))
                    .foregroundColor(Theme.textSecondary)
            }

            ForEach(diff.topGrowth) { item in
                HStack {
                    Text(l10n.categoryTitle(item.categoryID, fallback: item.title))
                        .font(.system(size: 11.5))
                        .foregroundColor(Theme.textSecondary)
                        .lineLimit(1)
                    Spacer()
                    Text("+\(Formatters.bytes(item.deltaBytes))")
                        .font(.system(size: 11.5, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(Theme.amber)
                }
            }
        }
        .padding(11)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(Theme.amber.opacity(0.24), lineWidth: 1))
    }

    private var footerBar: some View {
        HStack(spacing: 14) {
            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    store.showingHistory = true
                }
            } label: {
                HStack(spacing: 5) {
                    Circle()
                        .fill(Theme.emerald)
                        .frame(width: 6, height: 6)
                    if let saved = store.history?.totalReclaimedBytes, saved > 0 {
                        Text(l10n.savedTotal(Formatters.bytes(saved)))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(Theme.emerald)
                    } else {
                        Text(l10n.openAndFree)
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(Theme.textSecondary)
                    }
                }
            }
            .buttonStyle(.plain)
            .help(l10n.historyTitle)

            Spacer()

            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    store.showingHistory = true
                }
            } label: {
                Image(systemName: "clock.arrow.circlepath")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(Theme.textSecondary)
            }
            .buttonStyle(.plain)
            .help(l10n.historyTitle)

            Button {
                Task { await store.scan() }
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(Theme.textSecondary)
            }
            .buttonStyle(.plain)
            .help("Rescan")
            .disabled(store.isScanning)

            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    store.showingSettings = true
                }
            } label: {
                Image(systemName: "gearshape")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(Theme.textSecondary)
            }
            .buttonStyle(.plain)
            .help(l10n.settingsTitle)

            Button {
                NSApplication.shared.terminate(nil)
            } label: {
                Image(systemName: "power")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(Theme.textSecondary)
            }
            .buttonStyle(.plain)
            .help("Quit Take4Prune")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 11)
        .background(Theme.bg)
        .overlay(
            Rectangle()
                .fill(Theme.border)
                .frame(height: 1),
            alignment: .top
        )
    }
}
