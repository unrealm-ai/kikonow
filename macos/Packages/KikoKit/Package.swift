// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "KikoKit",
    defaultLocalization: "zh-Hans",
    platforms: [
        .macOS(.v15)
    ],
    products: [
        .library(name: "KikoDomain", targets: ["KikoDomain"]),
        .library(name: "KikoMock", targets: ["KikoMock"]),
        .library(name: "KikoUI", targets: ["KikoUI"])
    ],
    targets: [
        .target(
            name: "KikoDomain"
        ),
        .target(
            name: "KikoMock",
            dependencies: ["KikoDomain"]
        ),
        .target(
            name: "KikoUI",
            dependencies: ["KikoDomain"],
            resources: [
                .process("Resources")
            ]
        ),
        .testTarget(
            name: "KikoKitTests",
            dependencies: ["KikoDomain", "KikoMock", "KikoUI"]
        )
    ]
)
