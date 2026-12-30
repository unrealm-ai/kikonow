import Foundation

/// Centralized spacing, corner radius, border, and split-column layout metrics
/// following KIKO's 4pt baseline grid.
public enum KikoMetrics {
    public enum Spacing {
        /// 2pt — Tight vertical label stacking
        public static let xxs: CGFloat = 2
        /// 4pt — Compact inline icon/tag gap
        public static let xs: CGFloat = 4
        /// 6pt — Standard badge & inline metadata gap
        public static let sm: CGFloat = 6
        /// 8pt — Card compact padding & control spacing
        public static let md: CGFloat = 8
        /// 10pt — Standard card inner padding & row icon spacing
        public static let lg: CGFloat = 10
        /// 12pt — Sidebar horizontal padding & medium card padding
        public static let xl: CGFloat = 12
        /// 14pt — Inspector padding & card stack spacing
        public static let xxl: CGFloat = 14
        /// 16pt — Message stream vertical spacing & directory card padding
        public static let section: CGFloat = 16
        /// 20pt — Main chat horizontal gutter
        public static let gutter: CGFloat = 20
        /// 24pt — Full-page directory padding
        public static let page: CGFloat = 24
        /// 32pt — Empty/welcome hero container padding
        public static let hero: CGFloat = 32
    }

    public enum Radius {
        /// 5pt — Inline tool code badge
        public static let xs: CGFloat = 5
        /// 6pt — Segmented tab pill & inline attachment tag
        public static let sm: CGFloat = 6
        /// 8pt — Navigation row, search input, inner disclosure box
        public static let md: CGFloat = 8
        /// 9pt — Inspector step/activity/artifact sub-card
        public static let subCard: CGFloat = 9
        /// 10pt — Sidebar conversation card, workspace card, prompt chip
        public static let lg: CGFloat = 10
        /// 12pt — Chat message bubble, composer container, employee directory card
        public static let xl: CGFloat = 12
    }

    public enum Border {
        public static let hairline: CGFloat = 1.0
        public static let avatarRing: CGFloat = 1.5
    }

    public enum Layout {
        public static let windowDefaultWidth: CGFloat = 1280
        public static let windowDefaultHeight: CGFloat = 820
        public static let detailMinHeight: CGFloat = 540

        public static let sidebarMinWidth: CGFloat = 224
        public static let sidebarIdealWidth: CGFloat = 260
        public static let sidebarMaxWidth: CGFloat = 320

        public static let detailMinWidth: CGFloat = 380
        public static let detailIdealWidth: CGFloat = 580

        public static let inspectorMinWidth: CGFloat = 288
        public static let inspectorIdealWidth: CGFloat = 336
        public static let inspectorMaxWidth: CGFloat = 420

        public static let messageMaxWidth: CGFloat = 680
        public static let composerMinHeight: CGFloat = 42
        public static let composerMaxHeight: CGFloat = 156
        public static let messageLineSpacing: CGFloat = 4
    }
}
