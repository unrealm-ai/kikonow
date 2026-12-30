import AppKit
import SwiftUI

/// Centralized desktop typography scale for KIKO macOS client.
/// Tuning base sizes or weights here updates both SwiftUI views and AppKit text bridges.
public enum KikoTypography {
    // MARK: - Headings & Titles

    /// 20pt semibold — Directory & full-page titles
    public static let pageTitle = Font.system(size: 20, weight: .semibold)

    /// 17pt semibold — Markdown H1 heading
    public static let markdownH1 = Font.system(size: 17, weight: .semibold)

    /// 15pt semibold — Markdown H2 heading
    public static let markdownH2 = Font.system(size: 15, weight: .semibold)

    /// 13.5pt semibold — Markdown H3+ heading
    public static let markdownH3 = Font.system(size: 13.5, weight: .semibold)

    /// 12.5pt monospaced — Fenced code block body
    public static let codeBlock = Font.system(size: 12.5, weight: .regular, design: .monospaced)

    /// 18pt semibold — Empty-state & welcome hero titles
    public static let heroTitle = Font.system(size: 18, weight: .semibold)

    /// 15.5pt semibold — Section placeholder & modal titles
    public static let sectionTitle = Font.system(size: 15.5, weight: .semibold)

    /// 14.5pt semibold — Active employee / card primary header
    public static let headerTitle = Font.system(size: 14.5, weight: .semibold)

    /// 13.5pt semibold — Inspector title, task title, popover header
    public static let cardTitle = Font.system(size: 13.5, weight: .semibold)

    // MARK: - Body & Interactive Controls

    /// 13.5pt regular — Message bubble prose & primary reading text
    public static let messageBody = Font.system(size: 13.5, weight: .regular)

    /// 13pt regular — Supporting descriptions, subtitles, navigation items
    public static let control = Font.system(size: 13, weight: .regular)

    /// 13pt medium — Interactive rows & confirmation prompt text
    public static let controlMedium = Font.system(size: 13, weight: .medium)

    /// 13pt semibold — Active navigation item & sidebar conversation title
    public static let controlStrong = Font.system(size: 13, weight: .semibold)

    // MARK: - Secondary & Captions

    /// 12.5pt regular — Step titles, search input, secondary descriptions
    public static let subheadline = Font.system(size: 12.5, weight: .regular)

    /// 12.5pt medium — Step primary label, quick-prompt chips, attachment filename
    public static let subheadlineMedium = Font.system(size: 12.5, weight: .medium)

    /// 12.5pt semibold — Artifact filename
    public static let subheadlineStrong = Font.system(size: 12.5, weight: .semibold)

    /// 12pt regular — Thinking disclosure text, empty-list hints
    public static let caption = Font.system(size: 12, weight: .regular)

    /// 12pt medium — Action buttons, reference banners
    public static let captionMedium = Font.system(size: 12, weight: .medium)

    /// 12pt semibold — Message sender header, live event title, confirmation header
    public static let captionStrong = Font.system(size: 12, weight: .semibold)

    // MARK: - Micro Metadata & Badges

    /// 11.5pt regular — Conversation preview, step detail, context note
    public static let footnote = Font.system(size: 11.5, weight: .regular)

    /// 11.5pt medium — Status tags, pill tabs, header actions
    public static let footnoteMedium = Font.system(size: 11.5, weight: .medium)

    /// 11.5pt semibold — Section headers, status pill badges
    public static let footnoteStrong = Font.system(size: 11.5, weight: .semibold)

    /// 11pt regular — Timestamps, role subtitles, composer hints
    public static let micro = Font.system(size: 11, weight: .regular)

    /// 11pt medium — Availability subtitle
    public static let microMedium = Font.system(size: 11, weight: .medium)

    /// 10.5pt regular — Compact sidebar timestamps
    public static let nano = Font.system(size: 10.5, weight: .regular)

    /// 10.5pt medium — Sidebar task counters
    public static let nanoMedium = Font.system(size: 10.5, weight: .medium)

    /// 10.5pt semibold — Numeric badge counts
    public static let nanoStrong = Font.system(size: 10.5, weight: .semibold)

    // MARK: - Monospaced Code & Technical Metadata

    /// 11.5pt monospaced — Artifact excerpt code preview
    public static let codeExcerpt = Font.system(size: 11.5, weight: .regular, design: .monospaced)

    /// 11pt monospaced — Engine & model identifier tag
    public static let codeMeta = Font.system(size: 11, weight: .regular, design: .monospaced)

    /// 10.5pt monospaced — Tool invocation tag & artifact version badge
    public static let codeNano = Font.system(size: 10.5, weight: .medium, design: .monospaced)

    /// Dynamic rounded avatar initials font
    public static func avatarInitials(for avatarSize: CGFloat) -> Font {
        Font.system(size: avatarSize * 0.42, weight: .bold, design: .rounded)
    }

    // MARK: - AppKit NSFont Bridge

    public enum AppKitTokens {
        public static let composerFontSize: CGFloat = 13.5
        public static var composerFont: NSFont {
            NSFont.systemFont(ofSize: composerFontSize, weight: .regular)
        }
    }
}
