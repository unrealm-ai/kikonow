import SwiftUI

// MARK: - Container ViewModifiers

public struct KikoCardSurfaceModifier: ViewModifier {
    private let fill: Color
    private let radius: CGFloat
    private let borderColor: Color

    public init(
        fill: Color = KikoColors.surfaceCard,
        radius: CGFloat = KikoMetrics.Radius.lg,
        borderColor: Color = KikoColors.subtleBorder
    ) {
        self.fill = fill
        self.radius = radius
        self.borderColor = borderColor
    }

    public func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        content
            .background(shape.fill(fill))
            .overlay(
                shape.strokeBorder(borderColor, lineWidth: KikoMetrics.Border.hairline)
            )
    }
}

public struct KikoHeaderBarModifier: ViewModifier {
    public init() {}

    public func body(content: Content) -> some View {
        content
            .background(KikoColors.surfaceCard)
            .overlay(alignment: .bottom) {
                Rectangle()
                    .fill(KikoColors.subtleBorder)
                    .frame(height: KikoMetrics.Border.hairline)
            }
    }
}

extension View {
    public func kikoCard(
        fill: Color = KikoColors.surfaceCard,
        radius: CGFloat = KikoMetrics.Radius.lg,
        borderColor: Color = KikoColors.subtleBorder
    ) -> some View {
        modifier(
            KikoCardSurfaceModifier(
                fill: fill,
                radius: radius,
                borderColor: borderColor
            )
        )
    }

    public func kikoHeaderBar() -> some View {
        modifier(KikoHeaderBarModifier())
    }
}

// MARK: - Configuration-Driven ButtonStyles

/// Desktop row / tab button style supporting selected, hover, and pressed feedback
/// while preserving standard Button accessibility and keyboard activation.
public struct KikoRowButtonStyle: ButtonStyle {
    private let isSelected: Bool
    private let radius: CGFloat
    private let selectedFill: Color

    public init(
        isSelected: Bool,
        radius: CGFloat = KikoMetrics.Radius.md,
        selectedFill: Color = KikoColors.brandMintSoft
    ) {
        self.isSelected = isSelected
        self.radius = radius
        self.selectedFill = selectedFill
    }

    public func makeBody(configuration: Configuration) -> some View {
        KikoRowButtonBody(
            configuration: configuration,
            isSelected: isSelected,
            radius: radius,
            selectedFill: selectedFill
        )
    }

    private struct KikoRowButtonBody: View {
        let configuration: Configuration
        let isSelected: Bool
        let radius: CGFloat
        let selectedFill: Color
        @State private var isHovered = false

        var body: some View {
            let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
            configuration.label
                .background(shape.fill(resolvedFill))
                .contentShape(shape)
                .onHover { hovering in
                    isHovered = hovering
                }
        }

        private var resolvedFill: Color {
            if configuration.isPressed {
                return isSelected ? selectedFill.opacity(0.82) : KikoColors.surfacePressed
            }
            if isSelected {
                return selectedFill
            }
            if isHovered {
                return KikoColors.surfaceHover
            }
            return .clear
        }
    }
}

/// Interactive card-row button style for conversation list items, prompt chips, and employee cards.
public struct KikoSelectableCardButtonStyle: ButtonStyle {
    private let isSelected: Bool
    private let radius: CGFloat
    private let idleFill: Color
    private let showIdleBorder: Bool

    public init(
        isSelected: Bool = false,
        radius: CGFloat = KikoMetrics.Radius.lg,
        idleFill: Color = .clear,
        showIdleBorder: Bool = false
    ) {
        self.isSelected = isSelected
        self.radius = radius
        self.idleFill = idleFill
        self.showIdleBorder = showIdleBorder
    }

    public func makeBody(configuration: Configuration) -> some View {
        KikoSelectableCardBody(
            configuration: configuration,
            isSelected: isSelected,
            radius: radius,
            idleFill: idleFill,
            showIdleBorder: showIdleBorder
        )
    }

    private struct KikoSelectableCardBody: View {
        let configuration: Configuration
        let isSelected: Bool
        let radius: CGFloat
        let idleFill: Color
        let showIdleBorder: Bool
        @State private var isHovered = false

        var body: some View {
            let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
            configuration.label
                .background(shape.fill(resolvedFill))
                .overlay(
                    shape.strokeBorder(resolvedBorder, lineWidth: KikoMetrics.Border.hairline)
                )
                .contentShape(shape)
                .onHover { hovering in
                    isHovered = hovering
                }
        }

        private var resolvedFill: Color {
            if configuration.isPressed {
                return KikoColors.surfacePressed
            }
            if isSelected {
                return KikoColors.surfaceCard
            }
            if isHovered {
                return KikoColors.surfaceHover
            }
            return idleFill
        }

        private var resolvedBorder: Color {
            if isSelected {
                return KikoColors.brandMintBorder
            }
            if isHovered {
                return KikoColors.strongBorder
            }
            return showIdleBorder ? KikoColors.subtleBorder : .clear
        }
    }
}

// MARK: - Reusable Semantic Design Components

/// Accessible semantic status pill combining icon, text, and soft tinted capsule background.
public struct KikoStatusPill: View {
    private let title: String
    private let systemImage: String?
    private let tone: KikoSemanticTone

    public init(
        title: String,
        systemImage: String? = nil,
        tone: KikoSemanticTone
    ) {
        self.title = title
        self.systemImage = systemImage
        self.tone = tone
    }

    public var body: some View {
        let fg = KikoColors.foreground(for: tone)
        let bg = KikoColors.softBackground(for: tone)

        Group {
            if let systemImage {
                Label(title, systemImage: systemImage)
            } else {
                Text(title)
            }
        }
        .font(KikoTypography.footnoteStrong)
        .foregroundStyle(fg)
        .padding(.horizontal, KikoMetrics.Spacing.md)
        .padding(.vertical, 3)
        .background(Capsule().fill(bg))
    }
}

/// Compact metadata / capability / engine-model / version tag capsule.
public struct KikoTagCapsule: View {
    @Environment(\.layoutDirection) private var inheritedLayoutDirection
    private let text: String
    private let tone: KikoSemanticTone
    private let monospaced: Bool

    public init(
        _ text: String,
        tone: KikoSemanticTone = .neutral,
        monospaced: Bool = false
    ) {
        self.text = text
        self.tone = tone
        self.monospaced = monospaced
    }

    public var body: some View {
        Text(text)
            .font(monospaced ? KikoTypography.codeMeta : KikoTypography.micro)
            .foregroundStyle(KikoColors.foreground(for: tone))
            .padding(.horizontal, 7)
            .padding(.vertical, 2.5)
            .background(
                Capsule()
                    .fill(KikoColors.softBackground(for: tone))
            )
            .environment(\.layoutDirection, monospaced ? .leftToRight : inheritedLayoutDirection)
    }
}
