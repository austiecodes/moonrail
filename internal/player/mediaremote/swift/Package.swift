// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Mediaremote",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Mediaremote", type: .dynamic, targets: ["Mediaremote"])],
    dependencies: [
        .package(path: "mediaremote-adapter"),
    ],
    targets: [
        .target(
            name: "Mediaremote",
            dependencies: [
                .product(name: "MediaRemoteAdapter", package: "mediaremote-adapter"),
            ]
        ),
        .testTarget(name: "MediaremoteTests", dependencies: ["Mediaremote"]),
    ],
    swiftLanguageModes: [.v5]
)
