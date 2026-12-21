import SwiftUI

/// What an app's data is made of. Nothing starts selected.
struct AppDataView: View {
    @ObservedObject var store: PruneStore
    let app: InstalledApp
    @State private var showingConfirm = false

    private var l10n: L10n { store.l10n }
    private var rows: [DataRow] { store.appData?.rows ?? [] }
    private var media: [DataRow] { rows.filter(\.isMedia) }
    private var others: [DataRow] { rows.filter { !$0.isMedia } }
    private var selectedBytes: Int64 { store.selectedData.reduce(0) { $0 + store.amount($1).sizeBytes } }

    var body: some View {
        VStack(spacing: 0) {
            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 8) {
                    StatusPill(store: store)

                    if let data = store.appData {
                        if rows.isEmpty {
                            Text(l10n.noAppData)
                                .font(.system(size: 12.5))
                                .foregroundColor(Theme.textSecondary)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 24)
                        }
                        if !media.isEmpty {
                            UninstallSectionHeader(title: l10n.mediaSection, color: Theme.textSecondary)
                            ageFilter
                            ForEach(media) { row($0) }
                        }
                        if !others.isEmpty {
                            UninstallSectionHeader(title: l10n.bigItemsSection, color: Theme.textSecondary)
                            ForEach(others) { row($0) }
                        }
                        if data.otherBytes > 0 { otherRow(data.otherBytes) }
                    } else if store.isLoadingPlan {
                        VStack(spacing: 10) {
                            ProgressView()
                            Text(l10n.measuringData)
                                .font(.system(size: 12.5))
                                .foregroundColor(Theme.textSecondary)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 48)
                    }
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 12)
            }
            .disabled(store.isCleaning || store.isLoadingPlan)

            actionBar
        }
        .confirmationDialog(
            l10n.confirmDataTitle(Formatters.bytes(selectedBytes), app: app.name, useTrash: store.useTrash),
            isPresented: $showingConfirm,
            titleVisibility: .visible
        ) {
            Button("\(store.useTrash ? l10n.moveToTrash : l10n.delete) (\(Formatters.bytes(selectedBytes)))", role: .destructive) {
                Task { await store.removeSelectedData() }
            }
            Button(l10n.cancel, role: .cancel) {}
        } message: {
            Text(l10n.confirmDataMsg(
                app: app.name,
                media: store.selectedData.contains(where: \.isMedia),
                database: store.selectedData.contains { $0.database == true },
                useTrash: store.useTrash
            ))
        }
    }

    private var ageFilter: some View {
        HStack(spacing: 8) {
            Text(l10n.olderThan)
                .font(.system(size: 11.5))
                .foregroundColor(Theme.textSecondary)
            Picker(l10n.olderThan, selection: $store.dataAge) {
                Text(l10n.anyAge).tag(0)
                ForEach([30, 90, 365], id: \.self) { Text("\($0) \(l10n.daysUnit)").tag($0) }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .controlSize(.small)
        }
    }

    private func row(_ row: DataRow) -> some View {
        let enabled = store.canRemove(row)
        let isSelected = enabled && store.dataSelection.contains(row.id)
        return HStack(alignment: .top, spacing: 8) {
            if row.unreadable == true {
                details(row) // a disabled button would dim how to fix it
            } else {
                Button {
                    store.dataSelection.formSymmetricDifference([row.id])
                } label: {
                    HStack(alignment: .top, spacing: 10) {
                        Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                            .font(.system(size: 16))
                            .foregroundColor(isSelected ? Theme.emerald : Theme.textSecondary)
                            .accessibilityHidden(true)
                        details(row)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!enabled)
                .accessibilityAddTraits(isSelected ? .isSelected : [])
            }

            if let path = row.path {
                Button {
                    store.revealInFinder(path: path)
                } label: {
                    Image(systemName: "folder")
                        .font(.system(size: 11))
                        .foregroundColor(Theme.textSecondary)
                        .frame(width: 22, height: 22)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(l10n.showInFinder)
                .accessibilityLabel("\(l10n.showInFinder): \(row.name)")
            }
        }
        .uninstallCard(selected: isSelected)
    }

    private func details(_ row: DataRow) -> some View {
        let amount = store.amount(row)
        return HStack(alignment: .top, spacing: 8) {
            VStack(alignment: .leading, spacing: 3) {
                Text(row.name)
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(Theme.textPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Text(row.path.map { ($0 as NSString).abbreviatingWithTildeInPath } ?? l10n.fileCount(amount.files ?? 0))
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                if row.byName == true {
                    Text(l10n.matchedByNameOnly)
                        .font(.system(size: 10.5))
                        .foregroundColor(Theme.textSecondary)
                }
                if let warning = row.unreadable == true ? l10n.needsDiskAccess : row.warning {
                    Text(warning)
                        .font(.system(size: 10.5))
                        .foregroundColor(Theme.amber)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .help(row.path ?? row.name)
            Spacer(minLength: 6)
            Text(row.unreadable == true ? l10n.noAccess : Formatters.bytes(amount.sizeBytes))
                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .foregroundColor(store.canRemove(row) ? Theme.textPrimary : Theme.textSecondary)
        }
    }

    private func otherRow(_ bytes: Int64) -> some View {
        HStack(alignment: .top) {
            VStack(alignment: .leading, spacing: 3) {
                Text(l10n.otherData)
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(Theme.textPrimary)
                Text(l10n.otherDataHint)
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 6)
            Text(Formatters.bytes(bytes))
                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .foregroundColor(Theme.textSecondary)
        }
        .uninstallCard()
        .accessibilityElement(children: .combine)
    }

    private var actionBar: some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(l10n.selectedCount(store.selectedData.count))
                    .font(.system(size: 11.5))
                    .foregroundColor(Theme.textSecondary)
                Text(store.selectedData.isEmpty ? l10n.chooseItemsAbove : Formatters.bytes(selectedBytes))
                    .font(.system(size: 14, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(store.selectedData.isEmpty ? Theme.textSecondary : Theme.textPrimary)
            }
            Spacer()
            PrimaryActionButton(
                title: store.useTrash
                    ? (store.isCleaning ? l10n.movingToTrash : l10n.moveToTrash)
                    : (store.isCleaning ? l10n.deleting : l10n.delete),
                isLoading: store.isCleaning,
                isDisabled: store.selectedData.isEmpty || store.isLoadingPlan
            ) {
                showingConfirm = true
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(Theme.bg)
        .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .top)
    }
}
