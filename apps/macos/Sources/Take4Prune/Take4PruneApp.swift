import AppKit
import SwiftUI

@main
struct Take4PruneApp: App {
    @StateObject private var store = PruneStore()

    init() {
        // Run as a pure menu bar utility without cluttering the Dock
        NSApplication.shared.setActivationPolicy(.accessory)
    }

    var body: some Scene {
        MenuBarExtra {
            MainPopoverView(store: store)
        } label: {
            HStack(spacing: 4) {
                Image(nsImage: BrandIcon.menuBarImage)
                if store.isLowDisk {
                    Image(systemName: "exclamationmark.triangle.fill")
                }
                Text(store.menuBarLabel)
                    .font(.system(size: 12, weight: .medium, design: .rounded))
                    .monospacedDigit()
            }
            .help(store.menuBarTooltip)
        }
        .menuBarExtraStyle(.window)
    }
}
