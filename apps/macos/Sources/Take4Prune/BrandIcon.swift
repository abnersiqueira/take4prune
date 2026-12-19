import AppKit
import SwiftUI

/// Renders Take4Prune's signature minimalist pruning-branch / shears glyph as a crisp Retina template NSImage
/// for the macOS menu bar and header branding.
enum BrandIcon {
    static let menuBarImage: NSImage = menuBarTemplateImage(size: 16)

    static func menuBarTemplateImage(size: CGFloat = 16) -> NSImage {
        let image = NSImage(size: NSSize(width: size, height: size), flipped: false) { rect in
            NSColor.labelColor.setStroke()
            NSColor.labelColor.setFill()

            let scale = rect.width / 18.0

            func pt(_ x: CGFloat, _ y: CGFloat) -> NSPoint {
                NSPoint(x: x * scale, y: y * scale)
            }

            // Outer open disk-arc (representing reclaimed storage ring)
            let arc = NSBezierPath()
            arc.lineWidth = 1.65 * scale
            arc.lineCapStyle = .round
            arc.appendArc(
                withCenter: pt(9, 9),
                radius: 7.2 * scale,
                startAngle: 52,
                endAngle: 332,
                clockwise: false
            )
            arc.stroke()

            // Central pruned stem + branching Y-fork (git worktree / bonsai prune motif)
            let stem = NSBezierPath()
            stem.lineWidth = 1.65 * scale
            stem.lineCapStyle = .round
            stem.lineJoinStyle = .round
            stem.move(to: pt(9, 4.2))
            stem.line(to: pt(9, 9.2))
            stem.line(to: pt(5.6, 13.0))
            stem.move(to: pt(9, 9.2))
            stem.line(to: pt(12.4, 13.0))
            stem.stroke()

            // Clean snip spark at top-right arc opening
            let spark = NSBezierPath(ovalIn: NSRect(
                x: 13.3 * scale,
                y: 12.6 * scale,
                width: 2.4 * scale,
                height: 2.4 * scale
            ))
            spark.fill()

            return true
        }
        image.isTemplate = true
        return image
    }

    /// Loads the bundled AppIcon for display inside the popover header / about section.
    static func appIconImage() -> NSImage? {
        if let url = Bundle.main.url(forResource: "AppIcon", withExtension: "icns"),
           let img = NSImage(contentsOf: url) {
            return img
        }
        return NSApp.applicationIconImage
    }
}
