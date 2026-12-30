import KikoDomain
import SwiftUI

/// Unified Design System entry point for KIKO macOS UI.
/// Groups semantic colors (`KikoColors`), desktop typography (`KikoTypography`),
/// spacing/radius metrics (`KikoMetrics`), and domain-to-visual mappings.
public enum KikoTheme {
    // Convenience aliases to KikoColors for ergonomic call sites
    public static var brandMint: Color { KikoColors.brandMint }
    public static var brandMintSoft: Color { KikoColors.brandMintSoft }
    public static var canvasBackground: Color { KikoColors.canvasBackground }
    public static var surfaceCard: Color { KikoColors.surfaceCard }
    public static var subtleSurface: Color { KikoColors.subtleSurface }
    public static var userBubbleBackground: Color { KikoColors.userBubbleBackground }
    public static var subtleBorder: Color { KikoColors.subtleBorder }

    public static var statusSuccess: Color { KikoColors.statusSuccess }
    public static var statusWarning: Color { KikoColors.statusWarning }
    public static var statusDanger: Color { KikoColors.statusDanger }
    public static var statusInfo: Color { KikoColors.statusInfo }

    public static func avatarGradient(for tone: EmployeeAvatarTone) -> LinearGradient {
        KikoColors.avatarGradient(for: tone)
    }

    public static func semanticTone(for phase: TaskPhase) -> KikoSemanticTone {
        switch phase {
        case .queued, .preparingEnvironment, .running:
            return .info
        case .waitingConfirmation, .waitingAcceptance:
            return .warning
        case .completed:
            return .success
        case .stopped:
            return .neutral
        case .failed:
            return .danger
        }
    }

    public static func phaseColor(for phase: TaskPhase) -> Color {
        KikoColors.foreground(for: semanticTone(for: phase))
    }

    public static func phaseSystemImage(for phase: TaskPhase) -> String {
        switch phase {
        case .queued, .preparingEnvironment:
            return "clock.fill"
        case .running:
            return "bolt.horizontal.circle.fill"
        case .waitingConfirmation:
            return "hand.raised.circle.fill"
        case .waitingAcceptance:
            return "checkmark.seal.fill"
        case .completed:
            return "checkmark.circle.fill"
        case .stopped:
            return "stop.circle.fill"
        case .failed:
            return "exclamationmark.triangle.fill"
        }
    }
}
