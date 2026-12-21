import SwiftUI

/// What belongs to one app, or the leftovers when the plan has no app.
struct UninstallDetailView: View {
    @ObservedObject var store: PruneStore
    let plan: UninstallPlan
    @State private var showingConfirm = false

    private var l10n: L10n { store.l10n }

    private var selected: [UninstallItem] {
        plan.items.filter { $0.canRemove && store.uninstallSelection.contains($0.id) }
    }

    private var selectedBytes: Int64 { selected.reduce(0) { $0 + $1.sizeBytes } }

    var body: some View {
        VStack(spacing: 0) {
            if plan.app == nil { // an app already has the bar of AppDetailView
                UninstallTopBar(title: l10n.leftoversTitle, l10n: l10n, isLoading: store.isCleaning) {
                    store.uninstallPlan = nil
                }
            }

            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 8) {
                    StatusPill(store: store)
                    if plan.app == nil {
                        Text(plan.items.isEmpty ? l10n.noLeftovers : l10n.leftoversWarning)
                            .font(.system(size: 11.5))
                            .foregroundColor(plan.items.isEmpty ? Theme.textSecondary : Theme.amber)
                    }
                    ForEach(plan.items.filter { ["app", "exact", "leftover"].contains($0.match) }) { row($0) }
                    section(l10n.matchedByName, Theme.amber, plan.items.filter { $0.match == "name" })
                    section(l10n.willNotBeTouched, Theme.textSecondary, plan.items.filter { !$0.canRemove })
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 12)
            }
            .disabled(store.isCleaning)

            actionBar
        }
        .confirmationDialog(
            l10n.confirmUninstallTitle(selected.count, useTrash: store.useTrash),
            isPresented: $showingConfirm,
            titleVisibility: .visible
        ) {
            Button("\(store.useTrash ? l10n.moveToTrash : l10n.delete) (\(Formatters.bytes(selectedBytes)))", role: .destructive) {
                Task { await store.uninstallSelected() }
            }
            Button(l10n.cancel, role: .cancel) {}
        } message: {
            Text(l10n.confirmUninstallMsg(app: plan.app?.name, needsPassword: selected.contains { $0.needsPassword == true }, useTrash: store.useTrash))
        }
    }

    @ViewBuilder
    private func section(_ title: String, _ color: Color, _ items: [UninstallItem]) -> some View {
        if !items.isEmpty {
            UninstallSectionHeader(title: title, color: color)
            ForEach(items) { row($0) }
        }
    }

    private func row(_ item: UninstallItem) -> some View {
        let isSelected = item.canRemove && store.uninstallSelection.contains(item.id)
        return HStack(alignment: .top, spacing: 8) {
            if item.canRemove {
                Button {
                    store.uninstallSelection.formSymmetricDifference([item.id])
                } label: {
                    HStack(alignment: .top, spacing: 10) {
                        Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                            .font(.system(size: 16))
                            .foregroundColor(isSelected ? Theme.emerald : Theme.textSecondary)
                            .accessibilityHidden(true)
                        details(item)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(isSelected ? .isSelected : [])
            } else {
                details(item)
            }

            Button {
                store.revealInFinder(path: item.path)
            } label: {
                Image(systemName: "folder")
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
                    .frame(width: 22, height: 22)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(l10n.showInFinder)
            .accessibilityLabel("\(l10n.showInFinder): \(item.name)")
        }
        .uninstallCard(selected: isSelected)
    }

    private func details(_ item: UninstallItem) -> some View {
        HStack(alignment: .top, spacing: 8) {
            VStack(alignment: .leading, spacing: 3) {
                Text(item.name)
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(Theme.textPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                if !item.folder.isEmpty {
                    Text(item.folder == "~" ? l10n.homeFolder : item.folder)
                        .font(.system(size: 11))
                        .foregroundColor(Theme.textSecondary)
                        .lineLimit(1)
                }
                if let warning = item.warning {
                    Text(warning)
                        .font(.system(size: 10.5))
                        .foregroundColor(Theme.amber)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .help(item.path)
            Spacer(minLength: 6)
            Text(item.sizeLabel(l10n))
                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .foregroundColor(Theme.textPrimary)
        }
    }

    private var actionBar: some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(l10n.selectedCount(selected.count))
                    .font(.system(size: 11.5))
                    .foregroundColor(Theme.textSecondary)
                Text(selected.isEmpty ? l10n.chooseItemsAbove : Formatters.bytes(selectedBytes))
                    .font(.system(size: 14, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(selected.isEmpty ? Theme.textSecondary : Theme.textPrimary)
            }
            Spacer()
            PrimaryActionButton(
                title: store.useTrash
                    ? (store.isCleaning ? l10n.movingToTrash : l10n.moveToTrash)
                    : (store.isCleaning ? l10n.deleting : l10n.delete),
                isLoading: store.isCleaning,
                isDisabled: selected.isEmpty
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
