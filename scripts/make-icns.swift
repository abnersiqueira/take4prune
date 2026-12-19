import AppKit
import Foundation

guard CommandLine.arguments.count == 3 else {
    fputs("Usage: make-icns <input-image> <output.icns>\n", stderr)
    exit(1)
}

let inputPath = CommandLine.arguments[1]
let outputPath = CommandLine.arguments[2]

guard let sourceImage = NSImage(contentsOfFile: inputPath) else {
    fputs("Failed to load image at \(inputPath)\n", stderr)
    exit(1)
}

// Standard Apple ICNS PNG chunk types covering 1x and 2x Retina resolutions (16px to 1024px)
let chunks: [(String, Int)] = [
    ("icp4", 16),   // 16x16
    ("ic11", 32),   // 16x16@2x
    ("icp5", 32),   // 32x32
    ("ic12", 64),   // 32x32@2x
    ("ic07", 128),  // 128x128
    ("ic13", 256),  // 128x128@2x
    ("ic08", 256),  // 256x256
    ("ic14", 512),  // 256x256@2x
    ("ic09", 512),  // 512x512
    ("ic10", 1024), // 512x512@2x
]

func renderIcon(size: Int) -> Data? {
    let px = CGFloat(size)
    guard let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil,
        pixelsWide: size,
        pixelsHigh: size,
        bitsPerSample: 8,
        samplesPerPixel: 4,
        hasAlpha: true,
        isPlanar: false,
        colorSpaceName: .deviceRGB,
        bytesPerRow: 0,
        bitsPerPixel: 0
    ) else { return nil }
    rep.size = NSSize(width: px, height: px)

    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    NSGraphicsContext.current?.imageInterpolation = .high

    // Apple HIG macOS icon proportions: ~83% inner squircle with ~22.5% corner radius
    let inset = px * 0.085
    let iconRect = NSRect(x: inset, y: inset, width: px - inset * 2, height: px - inset * 2)
    let cornerRadius = iconRect.width * 0.225

    // Subtle macOS drop shadow
    let shadowPath = NSBezierPath(roundedRect: iconRect, xRadius: cornerRadius, yRadius: cornerRadius)
    NSGraphicsContext.saveGraphicsState()
    let shadow = NSShadow()
    shadow.shadowColor = NSColor.black.withAlphaComponent(0.32)
    shadow.shadowOffset = NSSize(width: 0, height: -px * 0.018)
    shadow.shadowBlurRadius = px * 0.032
    shadow.set()
    NSColor.black.setFill()
    shadowPath.fill()
    NSGraphicsContext.restoreGraphicsState()

    // Clip to continuous rounded squircle and draw artwork
    NSGraphicsContext.saveGraphicsState()
    let clipPath = NSBezierPath(roundedRect: iconRect, xRadius: cornerRadius, yRadius: cornerRadius)
    clipPath.addClip()
    sourceImage.draw(
        in: iconRect,
        from: NSRect(origin: .zero, size: sourceImage.size),
        operation: .sourceOver,
        fraction: 1.0
    )

    // Crisp subtle glass rim highlight
    let rimPath = NSBezierPath(
        roundedRect: iconRect.insetBy(dx: max(px * 0.005, 0.5), dy: max(px * 0.005, 0.5)),
        xRadius: cornerRadius,
        yRadius: cornerRadius
    )
    rimPath.lineWidth = max(px * 0.01, 0.75)
    NSColor.white.withAlphaComponent(0.16).setStroke()
    rimPath.stroke()
    NSGraphicsContext.restoreGraphicsState()

    NSGraphicsContext.restoreGraphicsState()
    return rep.representation(using: .png, properties: [:])
}

func appendUInt32BE(_ data: inout Data, _ value: UInt32) {
    var be = value.bigEndian
    withUnsafeBytes(of: &be) { data.append(contentsOf: $0) }
}

var cache: [Int: Data] = [:]
var body = Data()

for (ostype, px) in chunks {
    let png: Data
    if let existing = cache[px] {
        png = existing
    } else {
        guard let rendered = renderIcon(size: px) else {
            fputs("Failed rendering \(px)px\n", stderr)
            exit(1)
        }
        cache[px] = rendered
        png = rendered
    }
    body.append(contentsOf: ostype.utf8)
    appendUInt32BE(&body, UInt32(8 + png.count))
    body.append(png)
}

var icns = Data()
icns.append(contentsOf: "icns".utf8)
appendUInt32BE(&icns, UInt32(8 + body.count))
icns.append(body)

let outURL = URL(fileURLWithPath: outputPath)
try FileManager.default.createDirectory(at: outURL.deletingLastPathComponent(), withIntermediateDirectories: true)
try icns.write(to: outURL)
print("Wrote \(outputPath) (\(icns.count) bytes, \(chunks.count) icon representations)")
