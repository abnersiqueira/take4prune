import SwiftUI

enum Theme {
    static let bg = Color(red: 0.105, green: 0.105, blue: 0.115)
    static let card = Color(red: 0.155, green: 0.155, blue: 0.168)
    static let cardHover = Color(red: 0.19, green: 0.19, blue: 0.205)
    static let cardDimmed = Color(red: 0.13, green: 0.13, blue: 0.14)
    static let border = Color.white.opacity(0.08)
    static let emerald = Color(red: 0.12, green: 0.85, blue: 0.40)
    static let emeraldHover = Color(red: 0.16, green: 0.90, blue: 0.45)
    static let amber = Color(red: 0.96, green: 0.68, blue: 0.20)
    static let red = Color(red: 0.95, green: 0.36, blue: 0.36)
    static let textPrimary = Color.white.opacity(0.95)
    static let textSecondary = Color.white.opacity(0.55)
    static let textDim = Color.white.opacity(0.28)
}

/// Dual-segment disk capacity bar: used (warm light gray) + safe-to-reclaim (vibrant emerald) + free track.
struct DiskCapacityBar: View {
    let totalBytes: UInt64
    let usedBytes: UInt64
    let safeReclaimableBytes: Int64

    var body: some View {
        GeometryReader { geo in
            let total = max(Double(totalBytes), 1)
            let safe = min(Double(max(safeReclaimableBytes, 0)), Double(usedBytes))
            let netUsed = max(Double(usedBytes) - safe, 0)

            let usedRatio = min(max(netUsed / total, 0), 1)
            let safeRatio = min(max(safe / total, 0), 1 - usedRatio)

            let totalW = geo.size.width
            let usedW = max(totalW * usedRatio, 0)
            let safeW = safe > 0 ? max(totalW * safeRatio, 5) : 0

            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.10))

                HStack(spacing: 2) {
                    if usedW > 0 {
                        Capsule()
                            .fill(Color.white.opacity(0.68))
                            .frame(width: max(usedW - (safeW > 0 ? 2 : 0), 2))
                    }
                    if safeW > 0 {
                        Capsule()
                            .fill(Theme.emerald)
                            .frame(width: min(safeW, max(totalW - usedW, 5)))
                    }
                }
            }
        }
        .frame(height: 8)
    }
}

struct SafetyBadge: View {
    let safety: SafetyLevel
    let l10n: L10n

    var body: some View {
        Text(safety == .safe ? l10n.safeBadge : l10n.reviewBadge)
            .font(.system(size: 10, weight: .semibold))
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(
                Capsule()
                    .fill(safety == .safe ? Theme.emerald.opacity(0.18) : Theme.amber.opacity(0.18))
            )
            .foregroundColor(safety == .safe ? Theme.emerald : Theme.amber)
    }
}

struct CategoryRowCard: View {
    let category: CategoryReport
    let l10n: L10n
    let onTap: () -> Void
    @State private var hovering = false

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 12) {
                Image(systemName: category.icon)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(category.isEmpty ? Theme.textDim : Theme.textPrimary.opacity(0.85))
                    .frame(width: 24, height: 24)

                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.categoryTitle(category.id, fallback: category.title))
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(category.isEmpty ? Theme.textDim : Theme.textPrimary)

                    Text(Formatters.categorySubtitle(category, l10n: l10n))
                        .font(.system(size: 11.5))
                        .foregroundColor(category.isEmpty ? Theme.textDim : Theme.textSecondary)
                        .lineLimit(1)
                }

                Spacer(minLength: 8)

                if !category.isEmpty {
                    Text(Formatters.bytes(category.totalBytes))
                        .font(.system(size: 13.5, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(Theme.textPrimary)

                    Image(systemName: "chevron.right")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(Theme.textSecondary)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 11)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(category.isEmpty ? Theme.cardDimmed : (hovering ? Theme.cardHover : Theme.card))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Theme.border, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .disabled(category.isEmpty)
        .onHover { hovering = $0 }
    }
}

struct PrimaryActionButton: View {
    let title: String
    let isLoading: Bool
    let isDisabled: Bool
    let action: () -> Void
    @State private var hovering = false

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if isLoading {
                    ProgressView()
                        .controlSize(.small)
                        .tint(.black)
                }
                Text(title)
                    .font(.system(size: 13, weight: .semibold))
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 8)
            .foregroundColor(.black.opacity(0.92))
            .background(
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .fill(isDisabled ? Theme.emerald.opacity(0.35) : (hovering ? Theme.emeraldHover : Theme.emerald))
            )
        }
        .buttonStyle(.plain)
        .disabled(isDisabled || isLoading)
        .onHover { hovering = $0 }
    }
}

/// The last error or, without one, the last message.
struct StatusPill: View {
    @ObservedObject var store: PruneStore

    var body: some View {
        if let err = store.lastError {
            pill(text: err, isError: true)
        } else if let banner = store.lastBannerMessage {
            pill(text: banner, isError: false)
        }
    }

    private func pill(text: String, isError: Bool) -> some View {
        HStack(spacing: 8) {
            Image(systemName: isError ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                .font(.system(size: 12))
                .foregroundColor(isError ? Theme.amber : Theme.emerald)
            Text(text)
                .font(.system(size: 11.5, weight: .medium))
                .foregroundColor(Theme.textPrimary)
                .lineLimit(5)
                .textSelection(.enabled)
            Spacer()
            Button {
                store.lastError = nil
                store.lastBannerMessage = nil
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundColor(Theme.textSecondary)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 10)
                .fill(isError ? Theme.amber.opacity(0.14) : Theme.emerald.opacity(0.14))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10)
                .stroke(isError ? Theme.amber.opacity(0.35) : Theme.emerald.opacity(0.35), lineWidth: 1)
        )
    }
}
