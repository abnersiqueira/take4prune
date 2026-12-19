import Foundation

enum Formatters {
    private static let byteFormatter: ByteCountFormatter = {
        let f = ByteCountFormatter()
        f.countStyle = .file
        f.allowedUnits = [.useKB, .useMB, .useGB, .useTB]
        f.includesUnit = true
        f.isAdaptive = true
        return f
    }()

    private static let shortTimeFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "HH:mm"
        return f
    }()

    private static let historyDateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .short
        f.timeStyle = .short
        return f
    }()

    static func bytes(_ value: Int64) -> String {
        if value <= 0 {
            return "Zero KB"
        }
        return byteFormatter.string(fromByteCount: value)
    }

    static func bytes(_ value: UInt64) -> String {
        if value == 0 {
            return "0 GB"
        }
        let clamped = value > UInt64(Int64.max) ? Int64.max : Int64(value)
        return byteFormatter.string(fromByteCount: clamped)
    }

    /// Compact reclaimable size tailored for the macOS menu bar (e.g. "3.0 GB", "817 MB", "0 GB").
    static func menuBarReclaimable(_ value: Int64) -> String {
        if value <= 0 {
            return "0 GB"
        }
        let d = Double(value)
        let gb = 1_000_000_000.0
        let mb = 1_000_000.0
        if d >= 10 * gb {
            return String(format: "%.0f GB", d / gb)
        }
        if d >= gb {
            return String(format: "%.1f GB", d / gb)
        }
        if d >= mb {
            return String(format: "%.0f MB", d / mb)
        }
        return "<1 MB"
    }

    static func shortTime(_ date: Date) -> String {
        shortTimeFormatter.string(from: date)
    }

    static func historyDate(_ date: Date) -> String {
        historyDateFormatter.string(from: date)
    }

    static func relativeScanTime(_ date: Date?, l10n: L10n) -> String {
        guard let date else { return l10n.notScanned }
        let seconds = Int(Date().timeIntervalSince(date))
        if seconds < 45 {
            return l10n.scannedNow
        }
        if seconds < 3600 {
            return l10n.scannedAgo("\(seconds / 60)m")
        }
        return l10n.scannedAgo("\(seconds / 3600)h")
    }

    static func categorySubtitle(_ cat: CategoryReport, l10n: L10n) -> String {
        if cat.isEmpty {
            if let note = cat.note, !note.isEmpty {
                return note
            }
            return l10n.nothingToClean
        }
        if cat.safeBytes > 0 && cat.reviewBytes > 0 {
            return "\(bytes(cat.safeBytes)) \(l10n.safeWord) · \(bytes(cat.reviewBytes)) \(l10n.toReviewWord)"
        }
        if cat.safeBytes > 0 {
            return "\(bytes(cat.safeBytes)) \(l10n.safeWord)"
        }
        return "0 KB \(l10n.safeWord) · \(bytes(cat.reviewBytes)) \(l10n.toReviewWord)"
    }
}
