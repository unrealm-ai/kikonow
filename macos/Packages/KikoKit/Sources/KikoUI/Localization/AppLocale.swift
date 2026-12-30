import Foundation
import SwiftUI

/// Data-driven descriptor for an app-supported locale.
/// Adding a new language only requires adding translations to `Localizable.xcstrings`
/// and registering its descriptor in `KikoLocaleCatalog.supportedLocales` — no UI switch statements needed.
public struct KikoLocaleDescriptor: Identifiable, Hashable, Sendable {
    /// Canonical Apple `.lproj` / BCP-47 identifier (e.g. "zh-Hans", "zh-Hant", "en", "ja", "ar").
    public let identifier: String
    /// Endonym shown in the language picker (e.g. "简体中文", "English", "日本語", "العربية").
    public let nativeDisplayName: String

    public var id: String { identifier }

    public init(identifier: String, nativeDisplayName: String) {
        self.identifier = identifier
        self.nativeDisplayName = nativeDisplayName
    }

    public var foundationLocale: Locale {
        Locale(identifier: identifier)
    }

    public var isRightToLeft: Bool {
        Locale.Language(identifier: identifier).characterDirection == .rightToLeft
    }

    public var layoutDirection: LayoutDirection {
        isRightToLeft ? .rightToLeft : .leftToRight
    }
}

/// User's language selection preference: follow macOS system priority list or pin a specific language.
public enum KikoLanguagePreference: Hashable, Sendable, Identifiable {
    case system
    case specific(String)

    public var id: String {
        switch self {
        case .system:
            return "system"
        case .specific(let identifier):
            return identifier
        }
    }

    public var persistedValue: String {
        switch self {
        case .system:
            return "system"
        case .specific(let identifier):
            return identifier
        }
    }

    public static func fromPersisted(_ rawValue: String?) -> KikoLanguagePreference {
        guard let rawValue, !rawValue.isEmpty, rawValue != "system" else {
            return .system
        }
        // Migrate legacy early-draft values smoothly
        if rawValue == "zh-CN" {
            return .specific("zh-Hans")
        }
        if rawValue == "en-US" {
            return .specific("en")
        }
        if KikoLocaleCatalog.descriptor(for: rawValue) != nil {
            return .specific(rawValue)
        }
        return .system
    }
}

/// Central catalog of supported languages and BCP-47 negotiation.
public enum KikoLocaleCatalog {
    public static let fallbackLocale = KikoLocaleDescriptor(
        identifier: "zh-Hans",
        nativeDisplayName: "简体中文"
    )

    public static let supportedLocales: [KikoLocaleDescriptor] = [
        fallbackLocale,
        KikoLocaleDescriptor(identifier: "zh-Hant", nativeDisplayName: "繁體中文"),
        KikoLocaleDescriptor(identifier: "en", nativeDisplayName: "English"),
        KikoLocaleDescriptor(identifier: "ja", nativeDisplayName: "日本語"),
        KikoLocaleDescriptor(identifier: "ar", nativeDisplayName: "العربية")
    ]

    public static func descriptor(for identifier: String) -> KikoLocaleDescriptor? {
        supportedLocales.first { $0.identifier == identifier }
    }

    /// Negotiates the best matching supported locale for an arbitrary macOS `Locale.preferredLanguages` list
    /// using Apple's standard BCP-47 bundle localization matcher.
    public static func negotiateSystemLocale(
        preferredLanguages: [String] = Locale.preferredLanguages
    ) -> KikoLocaleDescriptor {
        let availableIDs = supportedLocales.map(\.identifier)
        let matched = Bundle.preferredLocalizations(
            from: availableIDs,
            forPreferences: preferredLanguages
        )
        if let bestID = matched.first,
           let descriptor = descriptor(for: bestID) {
            return descriptor
        }
        return fallbackLocale
    }
}
