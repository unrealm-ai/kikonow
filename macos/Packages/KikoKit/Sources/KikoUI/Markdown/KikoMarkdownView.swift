import AppKit
import SwiftUI

/// Structured block-level Markdown renderer for AI Employee messages and artifact previews.
/// Renders headings, syntax-labeled fenced code blocks with 1-click copy, GFM tables,
/// blockquotes, checklists, and ordered/unordered lists without abusing `LocalizedStringKey`.
public struct KikoMarkdownView: View {
    private let source: String
    private let localizer: KikoLocalizer

    public init(source: String, localizer: KikoLocalizer) {
        self.source = source
        self.localizer = localizer
    }

    public var body: some View {
        let blocks = KikoMarkdownParser.parse(source)
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.lg) {
            ForEach(blocks) { block in
                blockView(for: block)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private func blockView(for block: KikoMarkdownBlock) -> some View {
        switch block {
        case .heading(_, let level, let text):
            inlineMarkdownText(text)
                .font(headingFont(for: level))
                .padding(.top, level <= 2 ? KikoMetrics.Spacing.xxs : 0)

        case .paragraph(_, let text):
            inlineMarkdownText(text)
                .font(KikoTypography.messageBody)
                .lineSpacing(KikoMetrics.Layout.messageLineSpacing)

        case .codeBlock(_, let language, let code, let isClosed):
            MarkdownCodeBlockCard(
                language: language,
                code: code,
                isClosed: isClosed,
                localizer: localizer
            )

        case .blockquote(_, let text):
            HStack(alignment: .top, spacing: KikoMetrics.Spacing.lg) {
                Capsule()
                    .fill(KikoColors.brandMint)
                    .frame(width: 3)

                inlineMarkdownText(text)
                    .font(KikoTypography.control)
                    .foregroundStyle(.secondary)
                    .lineSpacing(KikoMetrics.Layout.messageLineSpacing)
            }
            .padding(.vertical, KikoMetrics.Spacing.xs)
            .padding(.horizontal, KikoMetrics.Spacing.sm)
            .background(
                RoundedRectangle(cornerRadius: KikoMetrics.Radius.sm, style: .continuous)
                    .fill(KikoColors.subtleSurface)
            )

        case .list(_, _, let items):
            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.sm) {
                ForEach(items) { item in
                    HStack(alignment: .firstTextBaseline, spacing: KikoMetrics.Spacing.md) {
                        listMarker(for: item)

                        inlineMarkdownText(item.text)
                            .font(KikoTypography.messageBody)
                            .lineSpacing(3)
                    }
                }
            }

        case .table(_, let headers, let alignments, let rows):
            MarkdownTableView(
                headers: headers,
                alignments: alignments,
                rows: rows
            )

        case .thematicBreak:
            Rectangle()
                .fill(KikoColors.subtleBorder)
                .frame(height: KikoMetrics.Border.hairline)
                .padding(.vertical, KikoMetrics.Spacing.xs)
        }
    }

    @ViewBuilder
    private func listMarker(for item: KikoMarkdownListItem) -> some View {
        if let checked = item.checkboxState {
            Image(systemName: checked ? "checkmark.square.fill" : "square")
                .font(KikoTypography.subheadlineMedium)
                .foregroundStyle(checked ? KikoColors.brandMint : .secondary)
                .frame(width: 18, alignment: .trailing)
        } else if let ordinal = item.ordinal {
            Text("\(ordinal).")
                .font(KikoTypography.subheadlineMedium)
                .foregroundStyle(.secondary)
                .monospacedDigit()
                .frame(minWidth: 18, alignment: .trailing)
        } else {
            Text("•")
                .font(KikoTypography.controlStrong)
                .foregroundStyle(KikoColors.brandMint)
                .frame(width: 14, alignment: .center)
        }
    }

    private func headingFont(for level: Int) -> Font {
        switch level {
        case 1:
            return KikoTypography.markdownH1
        case 2:
            return KikoTypography.markdownH2
        default:
            return KikoTypography.markdownH3
        }
    }

    private func inlineMarkdownText(_ raw: String) -> Text {
        let options = AttributedString.MarkdownParsingOptions(
            interpretedSyntax: .inlineOnlyPreservingWhitespace
        )
        if let attributed = try? AttributedString(markdown: raw, options: options) {
            return Text(attributed)
        }
        return Text(verbatim: raw)
    }
}

// MARK: - Fenced Code Block Card

private struct MarkdownCodeBlockCard: View {
    let language: String?
    let code: String
    let isClosed: Bool
    let localizer: KikoLocalizer
    @State private var didCopy = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: KikoMetrics.Spacing.md) {
                Text((language?.isEmpty == false) ? language! : localizer.t(.markdownCodeDefaultLabel))
                    .font(KikoTypography.codeNano)
                    .foregroundStyle(.secondary)

                if !isClosed {
                    ProgressView()
                        .controlSize(.mini)
                }

                Spacer()

                Button {
                    copyToPasteboard()
                } label: {
                    Label(
                        didCopy ? localizer.t(.markdownCodeCopied) : localizer.t(.markdownCodeCopy),
                        systemImage: didCopy ? "checkmark" : "doc.on.doc"
                    )
                    .font(KikoTypography.microMedium)
                    .foregroundStyle(didCopy ? KikoColors.statusSuccess : .secondary)
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("markdown.copyCodeButton")
            }
            .padding(.horizontal, KikoMetrics.Spacing.lg)
            .padding(.vertical, KikoMetrics.Spacing.sm)
            .background(KikoColors.codeBlockHeaderBackground)

            ScrollView(.horizontal, showsIndicators: true) {
                Text(verbatim: code)
                    .font(KikoTypography.codeBlock)
                    .lineSpacing(3)
                    .textSelection(.enabled)
                    .padding(KikoMetrics.Spacing.lg)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .background(KikoColors.codeBlockBackground)
        }
        .clipShape(RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous)
                .strokeBorder(KikoColors.subtleBorder, lineWidth: KikoMetrics.Border.hairline)
        )
        .environment(\.layoutDirection, .leftToRight)
    }

    private func copyToPasteboard() {
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        pasteboard.setString(code, forType: .string)
        didCopy = true
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            didCopy = false
        }
    }
}

// MARK: - GFM Table View

private struct MarkdownTableView: View {
    let headers: [String]
    let alignments: [KikoMarkdownTableAlignment]
    let rows: [[String]]

    var body: some View {
        ScrollView(.horizontal, showsIndicators: true) {
            Grid(alignment: .leading, horizontalSpacing: 0, verticalSpacing: 0) {
                GridRow {
                    ForEach(headers.indices, id: \.self) { col in
                        cellView(
                            text: headers[col],
                            alignment: columnAlignment(col),
                            isHeader: true
                        )
                    }
                }
                .background(KikoColors.codeBlockHeaderBackground)

                ForEach(rows.indices, id: \.self) { rowIdx in
                    Rectangle()
                        .fill(KikoColors.subtleBorder)
                        .frame(height: KikoMetrics.Border.hairline)
                        .gridCellUnsizedAxes(.horizontal)

                    GridRow {
                        let row = rows[rowIdx]
                        ForEach(headers.indices, id: \.self) { col in
                            cellView(
                                text: col < row.count ? row[col] : "",
                                alignment: columnAlignment(col),
                                isHeader: false
                            )
                        }
                    }
                    .background(rowIdx.isMultiple(of: 2) ? KikoColors.surfaceCard : KikoColors.subtleSurface)
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous)
                    .strokeBorder(KikoColors.subtleBorder, lineWidth: KikoMetrics.Border.hairline)
            )
        }
    }

    private func cellView(text: String, alignment: Alignment, isHeader: Bool) -> some View {
        let options = AttributedString.MarkdownParsingOptions(
            interpretedSyntax: .inlineOnlyPreservingWhitespace
        )
        let rendered: Text = (try? AttributedString(markdown: text, options: options))
            .map(Text.init) ?? Text(verbatim: text)

        return rendered
            .font(isHeader ? KikoTypography.captionStrong : KikoTypography.caption)
            .textSelection(.enabled)
            .padding(.horizontal, KikoMetrics.Spacing.lg)
            .padding(.vertical, KikoMetrics.Spacing.md)
            .frame(minWidth: 88, maxWidth: 280, alignment: alignment)
    }

    private func columnAlignment(_ index: Int) -> Alignment {
        guard index < alignments.count else { return .leading }
        switch alignments[index] {
        case .leading:
            return .leading
        case .center:
            return .center
        case .trailing:
            return .trailing
        }
    }
}
