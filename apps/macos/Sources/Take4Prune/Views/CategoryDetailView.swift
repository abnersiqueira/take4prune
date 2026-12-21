import SwiftUI

struct CategoryDetailView: View {
    @ObservedObject var store: PruneStore
    let category: CategoryReport

    @State private var selectedIDs: Set<String> = []
    @State private var showingConfirm = false

    private var l10n: L10n { store.l10n }

    private var safeItems: [CleanupItem] {
        category.items.filter { $0.safety == .safe }
    }

    private var reviewItems: [CleanupItem] {
        category.items.filter { $0.safety == .review }
    }

    private var selectedItems: [CleanupItem] {
        category.items.filter { selectedIDs.contains($0.id) }
    }

    private var selectedBytes: Int64 {
        selectedItems.reduce(0) { $0 + $1.sizeBytes }
    }

    private var selectedReviewCount: Int {
        selectedItems.filter { $0.safety == .review }.count
    }

    private var selectedDirtyWorktrees: Int {
        selectedItems.filter { $0.hasChanges == true }.count
    }

    var body: some View {
        VStack(spacing: 0) {
            // Top bar
            HStack(spacing: 10) {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        store.selectedCategoryID = nil
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "chevron.left")
                            .font(.system(size: 12, weight: .bold))
                        Text(l10n.back)
                            .font(.system(size: 12.5, weight: .medium))
                    }
                    .foregroundColor(Theme.textSecondary)
                }
                .buttonStyle(.plain)

                Spacer()

                HStack(spacing: 6) {
                    Image(systemName: category.icon)
                        .font(.system(size: 12.5))
                        .foregroundColor(Theme.emerald)
                    Text(l10n.categoryTitle(category.id, fallback: category.title))
                        .font(.system(size: 13.5, weight: .bold))
                        .foregroundColor(Theme.textPrimary)
                        .lineLimit(1)
                }

                Spacer()

                Text(Formatters.bytes(category.totalBytes))
                    .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(Theme.textSecondary)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .bottom)

            // Description + selection helpers
            VStack(alignment: .leading, spacing: 8) {
                Text(category.description)
                    .font(.system(size: 11.5))
                    .foregroundColor(Theme.textSecondary)

                HStack(spacing: 8) {
                    if !safeItems.isEmpty {
                        quickSelectButton(l10n.selectSafe(safeItems.count)) {
                            selectedIDs = Set(safeItems.map(\.id))
                        }
                    }
                    quickSelectButton(l10n.selectAll) {
                        selectedIDs = Set(category.items.map(\.id))
                    }
                    if !selectedIDs.isEmpty {
                        quickSelectButton(l10n.clearSelection) {
                            selectedIDs.removeAll()
                        }
                    }
                    Spacer()
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            // Items list
            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 12) {
                    if !safeItems.isEmpty {
                        sectionHeader(title: l10n.safeSection, bytes: category.safeBytes, color: Theme.emerald)
                        ForEach(safeItems) { item in
                            itemRow(item)
                        }
                    }
                    if !reviewItems.isEmpty {
                        sectionHeader(title: l10n.reviewSection, bytes: category.reviewBytes, color: Theme.amber)
                        ForEach(reviewItems) { item in
                            itemRow(item)
                        }
                    }
                }
                .padding(.horizontal, 14)
                .padding(.bottom, 14)
            }

            // Bottom action bar
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.selectedCount(selectedIDs.count))
                        .font(.system(size: 11.5))
                        .foregroundColor(Theme.textSecondary)
                    Text(selectedBytes > 0 ? Formatters.bytes(selectedBytes) : l10n.chooseItemsAbove)
                        .font(.system(size: 14, weight: .bold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(selectedBytes > 0 ? Theme.textPrimary : Theme.textDim)
                }

                Spacer()

                PrimaryActionButton(
                    title: store.isCleaning ? l10n.cleaning : (selectedReviewCount > 0 && store.useTrash ? l10n.moveToTrashClean : l10n.cleanSelected),
                    isLoading: store.isCleaning,
                    isDisabled: selectedIDs.isEmpty
                ) {
                    showingConfirm = true
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .background(Theme.bg)
            .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .top)
        }
        .onAppear {
            selectedIDs = Set(safeItems.map(\.id))
        }
        .confirmationDialog(
            l10n.confirmSelectedTitle(selectedIDs.count),
            isPresented: $showingConfirm,
            titleVisibility: .visible
        ) {
            Button(l10n.confirmCleanAmount(Formatters.bytes(selectedBytes)), role: .destructive) {
                let ids = Array(selectedIDs)
                Task {
                    await store.cleanItems(ids: ids)
                    selectedIDs.removeAll()
                }
            }
            Button(l10n.cancel, role: .cancel) {}
        } message: {
            Text(confirmationSummary)
        }
    }

    private var confirmationSummary: String {
        var parts: [String] = []
        if selectedReviewCount > 0 && !store.useTrash {
            parts.append(l10n.isPT
                ? "\(selectedReviewCount) item(ns) de revisão serão apagados em definitivo."
                : "\(selectedReviewCount) review item(s) will be permanently deleted.")
            parts.append(l10n.cannotBeUndone)
        } else if selectedReviewCount > 0 {
            parts.append(l10n.isPT
                ? "\(selectedReviewCount) item(ns) de revisão irão para a Lixeira (exceto esvaziar Lixeira, Docker ou snapshots, que são definitivos)."
                : "\(selectedReviewCount) review item(s) go to your Trash (except emptying Trash, Docker prune, or snapshots, which are final).")
        }
        if selectedDirtyWorktrees > 0 {
            parts.append(l10n.isPT
                ? "\(selectedDirtyWorktrees) worktree(s) têm alterações locais: um backup .patch será salvo antes de remover."
                : "\(selectedDirtyWorktrees) worktree(s) have uncommitted changes: a .patch backup is saved before removal.")
        }
        if parts.isEmpty {
            parts.append(l10n.isPT
                ? "Todos os itens selecionados são caches regeneráveis ou dependências de projetos parados."
                : "All selected items are safe, regeneratable caches or idle dependencies.")
        }
        return parts.joined(separator: " ")
    }

    private func quickSelectButton(_ title: String, action: @escaping () -> Void) -> some View {
        Button(title, action: action)
            .font(.system(size: 11, weight: .medium))
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(RoundedRectangle(cornerRadius: 6).fill(Color.white.opacity(0.08)))
            .foregroundColor(Theme.textPrimary.opacity(0.85))
            .buttonStyle(.plain)
    }

    private func sectionHeader(title: String, bytes: Int64, color: Color) -> some View {
        HStack {
            Text(title.uppercased())
                .font(.system(size: 10.5, weight: .bold))
                .foregroundColor(color)
            Spacer()
            Text(Formatters.bytes(bytes))
                .font(.system(size: 11, weight: .semibold, design: .rounded))
                .foregroundColor(Theme.textSecondary)
        }
        .padding(.top, 2)
    }

    private func itemRow(_ item: CleanupItem) -> some View {
        let isSelected = selectedIDs.contains(item.id)
        return VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .top, spacing: 10) {
                Button {
                    if isSelected {
                        selectedIDs.remove(item.id)
                    } else {
                        selectedIDs.insert(item.id)
                    }
                } label: {
                    Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                        .font(.system(size: 16))
                        .foregroundColor(isSelected ? Theme.emerald : Theme.textSecondary)
                }
                .buttonStyle(.plain)
                .padding(.top, 1)

                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 6) {
                        Text(item.name)
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(Theme.textPrimary)
                            .lineLimit(1)
                        SafetyBadge(safety: item.safety, l10n: l10n)
                    }

                    Text(item.subtitle)
                        .font(.system(size: 11))
                        .foregroundColor(Theme.textSecondary)
                        .lineLimit(1)

                    Text(item.recreation)
                        .font(.system(size: 10.5))
                        .foregroundColor(Theme.textSecondary.opacity(0.8))
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer(minLength: 6)

                VStack(alignment: .trailing, spacing: 6) {
                    Text(Formatters.bytes(item.sizeBytes))
                        .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(Theme.textPrimary)

                    if let path = item.path, !path.isEmpty {
                        HStack(spacing: 8) {
                            Button {
                                selectedIDs.remove(item.id)
                                Task { await store.excludePath(path) }
                            } label: {
                                Image(systemName: "eye.slash")
                                    .font(.system(size: 11))
                                    .foregroundColor(Theme.textSecondary)
                            }
                            .buttonStyle(.plain)
                            .help(l10n.ignoreItem)

                            Button {
                                store.revealInFinder(path: path)
                            } label: {
                                Image(systemName: "folder")
                                    .font(.system(size: 11))
                                    .foregroundColor(Theme.textSecondary)
                            }
                            .buttonStyle(.plain)
                            .help(l10n.revealInFinder)
                        }
                    }
                }
            }
        }
        .padding(11)
        .background(
            RoundedRectangle(cornerRadius: 11, style: .continuous)
                .fill(isSelected ? Theme.cardHover : Theme.card)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 11, style: .continuous)
                .stroke(isSelected ? Theme.emerald.opacity(0.45) : Theme.border, lineWidth: 1)
        )
    }
}
