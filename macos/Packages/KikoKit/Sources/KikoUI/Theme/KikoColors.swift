import AppKit
import KikoDomain
import SwiftUI

public enum KikoSemanticTone: String, Hashable, Sendable, CaseIterable {
    case brand
    case neutral
    case info
    case success
    case warning
    case danger
}

/// Centralized light/dark adaptive semantic color tokens aligned with `web/src/direction2/styles/design-tokens.css`
/// and KIKO brand assets.
public enum KikoColors {
    // MARK: - Brand Accents

    public static let brandMint = Color(
        nsColor: dynamicColor(lightHex: 0x159F73, darkHex: 0x2BCF99)
    )

    public static let brandMintSoft = Color(
        nsColor: dynamicColor(lightHex: 0x159F73, lightAlpha: 0.11, darkHex: 0x2BCF99, darkAlpha: 0.16)
    )

    public static let brandMintBorder = Color(
        nsColor: dynamicColor(lightHex: 0x159F73, lightAlpha: 0.42, darkHex: 0x2BCF99, darkAlpha: 0.48)
    )

    // MARK: - Surfaces & Canvas (Warm Porcelain Light / Elevated Graphite Dark)

    public static let canvasBackground = Color(
        nsColor: dynamicColor(lightHex: 0xF7F6F3, darkHex: 0x131416)
    )

    public static let surfaceCard = Color(
        nsColor: dynamicColor(lightHex: 0xFFFFFF, darkHex: 0x1C1E22)
    )

    public static let subtleSurface = Color(
        nsColor: dynamicColor(lightHex: 0xFAF9F7, darkHex: 0x23262B)
    )

    public static let surfaceHover = Color(
        nsColor: dynamicColor(lightHex: 0xF0EFEA, darkHex: 0x2A2E35)
    )

    public static let surfacePressed = Color(
        nsColor: dynamicColor(lightHex: 0xE8E6DF, darkHex: 0x323740)
    )

    public static let userBubbleBackground = Color(
        nsColor: dynamicColor(lightHex: 0xEAF8F2, darkHex: 0x18352B)
    )

    public static let codeBlockBackground = Color(
        nsColor: dynamicColor(lightHex: 0xF4F3EF, darkHex: 0x15171B)
    )

    public static let codeBlockHeaderBackground = Color(
        nsColor: dynamicColor(lightHex: 0xECEAE4, darkHex: 0x1E2127)
    )

    // MARK: - Hairline Borders

    public static let subtleBorder = Color(
        nsColor: dynamicColor(lightHex: 0xE6E4DD, darkHex: 0x2E3239)
    )

    public static let strongBorder = Color(
        nsColor: dynamicColor(lightHex: 0xD6D3CD, darkHex: 0x3D424B)
    )

    // MARK: - Semantic Status Colors

    public static let statusSuccess = Color(
        nsColor: dynamicColor(lightHex: 0x059669, darkHex: 0x34D399)
    )

    public static let statusSuccessSoft = Color(
        nsColor: dynamicColor(lightHex: 0x10B981, lightAlpha: 0.11, darkHex: 0x34D399, darkAlpha: 0.16)
    )

    public static let statusWarning = Color(
        nsColor: dynamicColor(lightHex: 0xB45309, darkHex: 0xFBBF24)
    )

    public static let statusWarningSoft = Color(
        nsColor: dynamicColor(lightHex: 0xF59E0B, lightAlpha: 0.13, darkHex: 0xFBBF24, darkAlpha: 0.17)
    )

    public static let statusWarningBorder = Color(
        nsColor: dynamicColor(lightHex: 0xF59E0B, lightAlpha: 0.42, darkHex: 0xFBBF24, darkAlpha: 0.45)
    )

    public static let statusDanger = Color(
        nsColor: dynamicColor(lightHex: 0xDC2626, darkHex: 0xF87171)
    )

    public static let statusDangerSoft = Color(
        nsColor: dynamicColor(lightHex: 0xEF4444, lightAlpha: 0.10, darkHex: 0xF87171, darkAlpha: 0.16)
    )

    public static let statusInfo = Color(
        nsColor: dynamicColor(lightHex: 0x2563EB, darkHex: 0x60A5FA)
    )

    public static let statusInfoSoft = Color(
        nsColor: dynamicColor(lightHex: 0x3B82F6, lightAlpha: 0.10, darkHex: 0x60A5FA, darkAlpha: 0.16)
    )

    // MARK: - Tone Resolution

    public static func foreground(for tone: KikoSemanticTone) -> Color {
        switch tone {
        case .brand:
            return brandMint
        case .neutral:
            return .secondary
        case .info:
            return statusInfo
        case .success:
            return statusSuccess
        case .warning:
            return statusWarning
        case .danger:
            return statusDanger
        }
    }

    public static func softBackground(for tone: KikoSemanticTone) -> Color {
        switch tone {
        case .brand:
            return brandMintSoft
        case .neutral:
            return subtleSurface
        case .info:
            return statusInfoSoft
        case .success:
            return statusSuccessSoft
        case .warning:
            return statusWarningSoft
        case .danger:
            return statusDangerSoft
        }
    }

    public static func avatarGradient(for tone: EmployeeAvatarTone) -> LinearGradient {
        let colors: [Color]
        switch tone {
        case .mint:
            colors = [
                Color(red: 0.22, green: 0.84, blue: 0.64),
                Color(red: 0.08, green: 0.62, blue: 0.45)
            ]
        case .peach:
            colors = [
                Color(red: 0.96, green: 0.57, blue: 0.43),
                Color(red: 0.85, green: 0.39, blue: 0.32)
            ]
        case .cobalt:
            colors = [
                Color(red: 0.32, green: 0.56, blue: 0.96),
                Color(red: 0.16, green: 0.38, blue: 0.84)
            ]
        case .amber:
            colors = [
                Color(red: 0.96, green: 0.72, blue: 0.26),
                Color(red: 0.84, green: 0.51, blue: 0.14)
            ]
        }
        return LinearGradient(colors: colors, startPoint: .topLeading, endPoint: .bottomTrailing)
    }

    // MARK: - AppKit NSColor Bridge Tokens

    public enum AppKitTokens {
        public static var composerText: NSColor { .labelColor }
        public static var composerPlaceholder: NSColor { .placeholderTextColor }
        public static let composerInsertionPoint = dynamicColor(lightHex: 0x159F73, darkHex: 0x2BCF99)
    }

    // MARK: - Dynamic NSColor Builder

    static func dynamicColor(
        lightHex: UInt32,
        lightAlpha: CGFloat = 1.0,
        darkHex: UInt32,
        darkAlpha: CGFloat = 1.0
    ) -> NSColor {
        NSColor(name: nil) { appearance in
            let isDark = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            return isDark
                ? nsColor(hex: darkHex, alpha: darkAlpha)
                : nsColor(hex: lightHex, alpha: lightAlpha)
        }
    }

    private static func nsColor(hex: UInt32, alpha: CGFloat) -> NSColor {
        let r = CGFloat((hex >> 16) & 0xFF) / 255.0
        let g = CGFloat((hex >> 8) & 0xFF) / 255.0
        let b = CGFloat(hex & 0xFF) / 255.0
        return NSColor(srgbRed: r, green: g, blue: b, alpha: alpha)
    }
}
