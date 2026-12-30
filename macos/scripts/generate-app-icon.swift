#!/usr/bin/env swift
import AppKit
import SwiftUI

// Renders the official KIKO vector mark (from web/public/brand/mark.svg)
// onto an Apple HIG-compliant macOS continuous squircle tile (824x824 body inside 1024x1024 canvas)
// and exports all 10 required AppIcon PNG slices (16px through 1024px).

struct KikoAppIconTileView: View {
    let canvasSize: CGFloat

    var body: some View {
        let ratio = canvasSize / 1024.0
        let tileSize = 824.0 * ratio
        let cornerRadius = 185.4 * ratio
        let markWidth = 548.0 * ratio
        let markHeight = 451.0 * ratio

        ZStack {
            // Apple HIG squircle base with subtle porcelain gradient & soft elevation shadow
            RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                .fill(
                    LinearGradient(
                        stops: [
                            .init(color: Color(.sRGB, red: 1.0, green: 1.0, blue: 1.0, opacity: 1.0), location: 0.0),
                            .init(color: Color(.sRGB, red: 0.962, green: 0.976, blue: 0.969, opacity: 1.0), location: 1.0)
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                )
                .frame(width: tileSize, height: tileSize)
                .shadow(
                    color: Color(.sRGB, red: 0.04, green: 0.08, blue: 0.06, opacity: 0.22),
                    radius: 20.0 * ratio,
                    x: 0,
                    y: 11.0 * ratio
                )
                .overlay {
                    // Subtle mint ambient sheen in upper-left quadrant
                    RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                        .fill(
                            RadialGradient(
                                colors: [
                                    Color(.sRGB, red: 0.169, green: 0.812, blue: 0.600, opacity: 0.11),
                                    Color.clear
                                ],
                                center: .topLeading,
                                startRadius: 10.0 * ratio,
                                endRadius: 560.0 * ratio
                            )
                        )
                }
                .overlay {
                    // Crisp inner rim highlight
                    RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                        .strokeBorder(
                            LinearGradient(
                                colors: [
                                    Color(.sRGB, red: 1.0, green: 1.0, blue: 1.0, opacity: 0.9),
                                    Color(.sRGB, red: 0.082, green: 0.624, blue: 0.451, opacity: 0.16)
                                ],
                                startPoint: .top,
                                endPoint: .bottom
                            ),
                            lineWidth: max(1.0, 2.0 * ratio)
                        )
                }

            // Official KIKO vector mark (optically centered inside squircle)
            IconVectorMark()
                .frame(width: markWidth, height: markHeight)
                .offset(y: -4.0 * ratio)
        }
        .frame(width: canvasSize, height: canvasSize)
    }
}

struct IconVectorMark: View {
    var body: some View {
        Canvas(rendersAsynchronously: false) { context, size in
            let viewBoxOriginX: CGFloat = 76
            let viewBoxOriginY: CGFloat = 118
            let viewBoxWidth: CGFloat = 260
            let viewBoxHeight: CGFloat = 214

            let scale = min(size.width / viewBoxWidth, size.height / viewBoxHeight)
            let drawnWidth = viewBoxWidth * scale
            let drawnHeight = viewBoxHeight * scale
            let offsetX = (size.width - drawnWidth) * 0.5 - viewBoxOriginX * scale
            let offsetY = (size.height - drawnHeight) * 0.5 - viewBoxOriginY * scale

            func pt(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
                CGPoint(x: x * scale + offsetX, y: y * scale + offsetY)
            }

            func hex(_ value: UInt32) -> Color {
                let r = Double((value >> 16) & 0xFF) / 255.0
                let g = Double((value >> 8) & 0xFF) / 255.0
                let b = Double(value & 0xFF) / 255.0
                return Color(.sRGB, red: r, green: g, blue: b, opacity: 1.0)
            }

            let greenHeadShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: hex(0x3BD8A5), location: 0.0),
                    .init(color: hex(0x25C795), location: 1.0)
                ]),
                startPoint: pt(118, 119),
                endPoint: pt(194, 195)
            )

            let greenBodyShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: hex(0x39D6A2), location: 0.0),
                    .init(color: hex(0x2BCF99), location: 0.56),
                    .init(color: hex(0x20BD89), location: 1.0)
                ]),
                startPoint: pt(88, 208),
                endPoint: pt(255, 330)
            )

            let greenOverlapShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: hex(0x20B987), location: 0.0),
                    .init(color: hex(0x159F73), location: 0.58),
                    .init(color: hex(0x15966D), location: 1.0)
                ]),
                startPoint: pt(190, 228),
                endPoint: pt(252, 326)
            )

            let charcoalBodyShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: hex(0x242827), location: 0.0),
                    .init(color: hex(0x101312), location: 1.0)
                ]),
                startPoint: pt(229, 202),
                endPoint: pt(322, 330)
            )

            let charcoalHeadShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: hex(0x252928), location: 0.0),
                    .init(color: hex(0x111413), location: 1.0)
                ]),
                startPoint: pt(226, 125),
                endPoint: pt(292, 194)
            )

            let charcoalHeadCenter = pt(259.6, 160.2)
            let charcoalHeadRadius = 37.8 * scale
            context.fill(
                Path(ellipseIn: CGRect(
                    x: charcoalHeadCenter.x - charcoalHeadRadius,
                    y: charcoalHeadCenter.y - charcoalHeadRadius,
                    width: charcoalHeadRadius * 2,
                    height: charcoalHeadRadius * 2
                )),
                with: charcoalHeadShading
            )

            let greenHeadCenter = pt(156.6, 157.1)
            let greenHeadRadius = 38.2 * scale
            context.fill(
                Path(ellipseIn: CGRect(
                    x: greenHeadCenter.x - greenHeadRadius,
                    y: greenHeadCenter.y - greenHeadRadius,
                    width: greenHeadRadius * 2,
                    height: greenHeadRadius * 2
                )),
                with: greenHeadShading
            )

            var charcoalBody = Path()
            charcoalBody.move(to: pt(219.2, 219.2))
            charcoalBody.addCurve(to: pt(273.4, 204.6), control1: pt(237.2, 208.2), control2: pt(254.4, 203.8))
            charcoalBody.addCurve(to: pt(334.7, 274.7), control1: pt(309.3, 206.1), control2: pt(334.7, 235.3))
            charcoalBody.addLine(to: pt(334.7, 305.1))
            charcoalBody.addCurve(to: pt(310.2, 329.5), control1: pt(334.7, 319.1), control2: pt(324.1, 329.5))
            charcoalBody.addLine(to: pt(267.1, 329.5))
            charcoalBody.addCurve(to: pt(219.2, 219.2), control1: pt(266.1, 288.2), control2: pt(251.1, 251.8))
            charcoalBody.closeSubpath()

            var greenBody = Path()
            greenBody.move(to: pt(77.0, 275.5))
            greenBody.addCurve(to: pt(136.4, 204.5), control1: pt(77.0, 235.8), control2: pt(103.1, 208.6))
            greenBody.addCurve(to: pt(212.7, 229.1), control1: pt(164.8, 201.0), control2: pt(189.1, 212.3))
            greenBody.addCurve(to: pt(263.0, 329.3), control1: pt(244.2, 251.5), control2: pt(261.8, 287.2))
            greenBody.addCurve(to: pt(208.2, 313.1), control1: pt(246.7, 319.2), control2: pt(227.6, 313.1))
            greenBody.addCurve(to: pt(157.1, 326.3), control1: pt(188.9, 313.1), control2: pt(173.3, 320.7))
            greenBody.addCurve(to: pt(117.1, 330.0), control1: pt(145.4, 330.3), control2: pt(132.8, 330.0))
            greenBody.addLine(to: pt(101.8, 330.0))
            greenBody.addCurve(to: pt(77.0, 305.2), control1: pt(87.9, 330.0), control2: pt(77.0, 319.2))
            greenBody.addLine(to: pt(77.0, 275.5))
            greenBody.closeSubpath()

            var greenOverlap = Path()
            greenOverlap.move(to: pt(212.2, 224.1))
            greenOverlap.addCurve(to: pt(262.5, 316.7), control1: pt(240.2, 246.2), control2: pt(258.6, 280.1))
            greenOverlap.addLine(to: pt(263.0, 330.0))
            greenOverlap.addCurve(to: pt(208.2, 313.1), control1: pt(246.7, 319.2), control2: pt(227.6, 313.1))
            greenOverlap.addCurve(to: pt(162.7, 325.9), control1: pt(190.6, 313.1), control2: pt(175.5, 319.8))
            greenOverlap.addCurve(to: pt(199.1, 237.6), control1: pt(165.7, 292.5), control2: pt(179.3, 258.5))
            greenOverlap.addCurve(to: pt(212.2, 224.1), control1: pt(203.2, 233.2), control2: pt(207.6, 228.7))
            greenOverlap.closeSubpath()

            var separationStroke = Path()
            separationStroke.move(to: pt(216.2, 220.1))
            separationStroke.addCurve(
                to: pt(265.1, 329.2),
                control1: pt(246.1, 244.7),
                control2: pt(263.4, 282.5)
            )

            context.drawLayer { bodyLayer in
                bodyLayer.fill(charcoalBody, with: charcoalBodyShading)
                bodyLayer.fill(greenBody, with: greenBodyShading)

                bodyLayer.drawLayer { overlapLayer in
                    overlapLayer.clip(to: greenBody)
                    overlapLayer.opacity = 0.94
                    overlapLayer.fill(greenOverlap, with: greenOverlapShading)
                }

                var punchOut = bodyLayer
                punchOut.blendMode = .destinationOut
                punchOut.stroke(
                    separationStroke,
                    with: .color(.black),
                    style: StrokeStyle(lineWidth: 4.2 * scale, lineCap: .round)
                )
            }
        }
    }
}

struct IconSlice {
    let filename: String
    let pixels: Int
}

let slices: [IconSlice] = [
    .init(filename: "icon_16x16.png", pixels: 16),
    .init(filename: "icon_16x16@2x.png", pixels: 32),
    .init(filename: "icon_32x32.png", pixels: 32),
    .init(filename: "icon_32x32@2x.png", pixels: 64),
    .init(filename: "icon_128x128.png", pixels: 128),
    .init(filename: "icon_128x128@2x.png", pixels: 256),
    .init(filename: "icon_256x256.png", pixels: 256),
    .init(filename: "icon_256x256@2x.png", pixels: 512),
    .init(filename: "icon_512x512.png", pixels: 512),
    .init(filename: "icon_512x512@2x.png", pixels: 1024)
]

@MainActor
func exportIcons() throws {
    let scriptURL = URL(fileURLWithPath: CommandLine.arguments[0]).standardizedFileURL
    let macosRoot = scriptURL.deletingLastPathComponent().deletingLastPathComponent()
    let outputDir = macosRoot
        .appendingPathComponent("App/Assets.xcassets/AppIcon.appiconset", isDirectory: true)

    try FileManager.default.createDirectory(at: outputDir, withIntermediateDirectories: true)

    for slice in slices {
        let renderer = ImageRenderer(content: KikoAppIconTileView(canvasSize: CGFloat(slice.pixels)))
        renderer.scale = 1.0
        renderer.isOpaque = false

        guard let cgImage = renderer.cgImage else {
            fputs("Failed to render \(slice.filename)\n", stderr)
            exit(1)
        }

        let bitmap = NSBitmapImageRep(cgImage: cgImage)
        bitmap.size = NSSize(width: slice.pixels, height: slice.pixels)
        guard let pngData = bitmap.representation(using: .png, properties: [:]) else {
            fputs("Failed to encode PNG for \(slice.filename)\n", stderr)
            exit(1)
        }

        let destination = outputDir.appendingPathComponent(slice.filename)
        try pngData.write(to: destination, options: .atomic)
        print("Generated \(slice.filename) (\(slice.pixels)x\(slice.pixels))")
    }
}

try MainActor.assumeIsolated {
    try exportIcons()
}
