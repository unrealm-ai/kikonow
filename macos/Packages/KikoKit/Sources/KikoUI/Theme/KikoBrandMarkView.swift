import SwiftUI

/// Official KIKO connected-people vector mark, ported directly from `web/public/brand/mark.svg`
/// and `web/public/brand/favicon.svg` with native Light/Dark mode adaptation.
public struct KikoBrandMarkView: View {
    @Environment(\.colorScheme) private var colorScheme
    private let forceLightCharcoal: Bool

    public init(forceLightCharcoal: Bool = false) {
        self.forceLightCharcoal = forceLightCharcoal
    }

    public var body: some View {
        Canvas(rendersAsynchronously: false) { context, size in
            // Original SVG viewBox: x=76, y=118, width=260, height=214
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

            let useDarkPalette = (!forceLightCharcoal && colorScheme == .dark)

            let greenHeadShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: Self.hex(0x3BD8A5), location: 0.0),
                    .init(color: Self.hex(0x25C795), location: 1.0)
                ]),
                startPoint: pt(118, 119),
                endPoint: pt(194, 195)
            )

            let greenBodyShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: Self.hex(0x39D6A2), location: 0.0),
                    .init(color: Self.hex(0x2BCF99), location: 0.56),
                    .init(color: Self.hex(0x20BD89), location: 1.0)
                ]),
                startPoint: pt(88, 208),
                endPoint: pt(255, 330)
            )

            let greenOverlapShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: Self.hex(0x20B987), location: 0.0),
                    .init(color: Self.hex(0x159F73), location: 0.58),
                    .init(color: Self.hex(0x15966D), location: 1.0)
                ]),
                startPoint: pt(190, 228),
                endPoint: pt(252, 326)
            )

            let charcoalBodyShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: Self.hex(useDarkPalette ? 0xF3F5F4 : 0x242827), location: 0.0),
                    .init(color: Self.hex(useDarkPalette ? 0xB9C4C0 : 0x101312), location: 1.0)
                ]),
                startPoint: pt(229, 202),
                endPoint: pt(322, 330)
            )

            let charcoalHeadShading = GraphicsContext.Shading.linearGradient(
                Gradient(stops: [
                    .init(color: Self.hex(useDarkPalette ? 0xF3F5F4 : 0x252928), location: 0.0),
                    .init(color: Self.hex(useDarkPalette ? 0xB9C4C0 : 0x111413), location: 1.0)
                ]),
                startPoint: pt(226, 125),
                endPoint: pt(292, 194)
            )

            // 1. Heads
            let charcoalHeadCenter = pt(259.6, 160.2)
            let charcoalHeadRadius = 37.8 * scale
            let charcoalHeadRect = CGRect(
                x: charcoalHeadCenter.x - charcoalHeadRadius,
                y: charcoalHeadCenter.y - charcoalHeadRadius,
                width: charcoalHeadRadius * 2,
                height: charcoalHeadRadius * 2
            )
            context.fill(Path(ellipseIn: charcoalHeadRect), with: charcoalHeadShading)

            let greenHeadCenter = pt(156.6, 157.1)
            let greenHeadRadius = 38.2 * scale
            let greenHeadRect = CGRect(
                x: greenHeadCenter.x - greenHeadRadius,
                y: greenHeadCenter.y - greenHeadRadius,
                width: greenHeadRadius * 2,
                height: greenHeadRadius * 2
            )
            context.fill(Path(ellipseIn: greenHeadRect), with: greenHeadShading)

            // 2. Bodies inside isolated layer so the separation mask cuts transparently on any background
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
        .environment(\.layoutDirection, .leftToRight)
        .accessibilityHidden(true)
    }

    private static func hex(_ value: UInt32) -> Color {
        let r = Double((value >> 16) & 0xFF) / 255.0
        let g = Double((value >> 8) & 0xFF) / 255.0
        let b = Double(value & 0xFF) / 255.0
        return Color(.sRGB, red: r, green: g, blue: b, opacity: 1.0)
    }
}
