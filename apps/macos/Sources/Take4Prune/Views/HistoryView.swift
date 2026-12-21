import SwiftUI

struct HistoryView: View {
    @ObservedObject var store: PruneStore

    private var l10n: L10n { store.l10n }

    var body: some View {
        VStack(spacing: 0) {
            // Top bar
            HStack {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        store.showingHistory = false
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

                Text(l10n.historyTitle)
                    .font(.system(size: 13.5, weight: .bold))
                    .foregroundColor(Theme.textPrimary)

                Spacer()

                Button {
                    store.openPatchBackupsFolder()
                } label: {
                    Image(systemName: "doc.badge.gearshape")
                        .font(.system(size: 12.5))
                        .foregroundColor(Theme.emerald)
                }
                .buttonStyle(.plain)
                .help(l10n.openPatchesFolder)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .bottom)

            ScrollView(.vertical, showsIndicators: false) {
                VStack(spacing: 12) {
                    if let history = store.history {
                        // Summary stats
                        HStack(spacing: 8) {
                            statBox(title: l10n.totalReclaimed, value: Formatters.bytes(history.totalReclaimedBytes), accent: Theme.emerald)
                            statBox(title: l10n.cleanRuns, value: "\(history.runsCount)", accent: Theme.textPrimary)
                            statBox(title: l10n.patchesSaved, value: "\(history.patchCount)", accent: Theme.amber)
                        }

                        if history.recentRuns.isEmpty {
                            Text(l10n.noHistoryYet)
                                .font(.system(size: 12))
                                .foregroundColor(Theme.textSecondary)
                                .multilineTextAlignment(.center)
                                .padding(.vertical, 36)
                                .padding(.horizontal, 16)
                        } else {
                            HStack {
                                Text(l10n.recentCleans.uppercased())
                                    .font(.system(size: 10.5, weight: .bold))
                                    .foregroundColor(Theme.textSecondary)
                                Spacer()
                            }
                            .padding(.top, 4)

                            ForEach(history.recentRuns) { run in
                                runCard(run)
                            }
                        }
                    } else {
                        ProgressView()
                            .padding(.vertical, 48)
                    }
                }
                .padding(14)
            }
        }
        .onAppear {
            Task { await store.loadHistory() }
        }
    }

    private func statBox(title: String, value: String, accent: Color) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.system(size: 10.5))
                .foregroundColor(Theme.textSecondary)
                .lineLimit(1)
            Text(value)
                .font(.system(size: 15, weight: .bold, design: .rounded))
                .monospacedDigit()
                .foregroundColor(accent)
                .lineLimit(1)
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 11, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: 11, style: .continuous).stroke(Theme.border, lineWidth: 1))
    }

    private func runCard(_ run: CleanResult) -> some View {
        let patches = run.outcomes.compactMap(\.patchPath).filter { !$0.isEmpty }
        return VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(Formatters.historyDate(run.finishedAt))
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(Theme.textPrimary)
                Spacer()
                Text(run.reclaimedBytes == 0 && run.trashedBytes > 0
                    ? l10n.inTrash(Formatters.bytes(run.trashedBytes))
                    : "+\(Formatters.bytes(run.reclaimedBytes))")
                    .font(.system(size: 12.5, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(Theme.emerald)
            }

            let freed = run.outcomes.filter { $0.success || $0.reclaimedBytes > 0 }
            let names = freed.prefix(3).map { run in run.files.map { "\(run.name) (\(l10n.fileCount($0)))" } ?? run.name }.joined(separator: ", ")
            if !names.isEmpty {
                let extra = freed.count > 3 ? " +\(freed.count - 3)" : ""
                Text(names + extra)
                    .font(.system(size: 11))
                    .foregroundColor(Theme.textSecondary)
                    .lineLimit(2)
            }

            if !patches.isEmpty {
                Button {
                    store.openPatchBackupsFolder()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "doc.text")
                        Text("\(patches.count) .patch backup(s)")
                    }
                    .font(.system(size: 10.5, weight: .medium))
                    .foregroundColor(Theme.amber)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(11)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 11, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: 11, style: .continuous).stroke(Theme.border, lineWidth: 1))
    }
}
