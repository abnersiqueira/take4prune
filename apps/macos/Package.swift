// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "Take4Prune",
    platforms: [
        .macOS(.v14)
    ],
    products: [
        .executable(name: "Take4Prune", targets: ["Take4Prune"])
    ],
    targets: [
        .executableTarget(
            name: "Take4Prune",
            path: "Sources/Take4Prune"
        )
    ]
)
