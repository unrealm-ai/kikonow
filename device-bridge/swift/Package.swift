// swift-tools-version: 6.0

import PackageDescription

let package = Package(
    name: "KikoDevice",
    platforms: [.macOS(.v13)],
    products: [
        .library(name: "KikoDeviceCore", targets: ["KikoDeviceCore"]),
        .library(name: "KikoDeviceFiles", targets: ["KikoDeviceFiles"]),
        .library(name: "KikoDeviceMac", targets: ["KikoDeviceMac"]),
        .executable(name: "kiko-device", targets: ["KikoDeviceCLI"]),
    ],
    targets: [
        .target(name: "KikoDeviceCore"),
        .target(name: "KikoDeviceFiles", dependencies: ["KikoDeviceCore"]),
        .target(name: "KikoDeviceMac", dependencies: ["KikoDeviceCore"]),
        .executableTarget(
            name: "KikoDeviceCLI",
            dependencies: [
                "KikoDeviceCore", "KikoDeviceFiles",
                .target(name: "KikoDeviceMac", condition: .when(platforms: [.macOS])),
            ]),
        .testTarget(
            name: "KikoDeviceTests",
            dependencies: [
                "KikoDeviceCore", "KikoDeviceFiles",
                .target(name: "KikoDeviceMac", condition: .when(platforms: [.macOS])),
            ]),
    ])
