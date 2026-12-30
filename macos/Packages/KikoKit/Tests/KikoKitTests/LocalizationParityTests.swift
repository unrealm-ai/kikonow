import Foundation
import SwiftUI
import Testing
@testable import KikoUI

@Suite("Multi-Language String Catalog, CLDR Plurals, RTL & Visual Hygiene")
struct LocalizationParityTests {
    @MainActor
    @Test("Every registered locale compiles an .lproj bundle and resolves all keys with matching placeholders")
    func verifyAllSupportedLocalesAndPlaceholders() {
        let placeholderRegex = /\{([a-zA-Z0-9_]+)\}/
        let sourceLocalizer = KikoLocalizer(
            initialPreference: .specific(KikoLocaleCatalog.fallbackLocale.identifier)
        )

        #expect(KikoLocaleCatalog.supportedLocales.count >= 5)

        for locale in KikoLocaleCatalog.supportedLocales {
            let lprojPath = KikoLocalizer.resourceBundle.path(
                forResource: locale.identifier,
                ofType: "lproj"
            ) ?? KikoLocalizer.resourceBundle.path(
                forResource: locale.identifier.lowercased(),
                ofType: "lproj"
            )
            #expect(
                lprojPath != nil,
                "Missing compiled .lproj bundle for \(locale.identifier) in KikoUI resources"
            )

            let localizer = KikoLocalizer(initialPreference: .specific(locale.identifier))

            for key in KikoStringKey.allCases {
                if key.isPluralized {
                    for sampleCount in [0, 1, 2, 5, 12] {
                        let rendered = localizer.plural(key, count: sampleCount)
                        #expect(!rendered.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                        #expect(rendered != key.rawValue)
                    }
                } else {
                    let sourceTemplate = sourceLocalizer.t(key)
                    let localizedTemplate = localizer.t(key)

                    #expect(
                        !localizedTemplate.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                        "Empty translation in \(locale.identifier) for \(key.rawValue)"
                    )
                    #expect(
                        localizedTemplate != key.rawValue,
                        "Unresolved raw key leaked in \(locale.identifier) for \(key.rawValue)"
                    )

                    let sourceTokens = Set(sourceTemplate.matches(of: placeholderRegex).map { String($0.1) })
                    let targetTokens = Set(localizedTemplate.matches(of: placeholderRegex).map { String($0.1) })
                    #expect(
                        sourceTokens == targetTokens,
                        "Placeholder mismatch in \(locale.identifier) for \(key.rawValue): expected \(sourceTokens), got \(targetTokens)"
                    )
                }
            }
        }
    }

    @MainActor
    @Test("Non-CJK locales (English, Arabic) do not leak untranslated CJK ideographs")
    func verifyNoUntranslatedIdeographsInNonCJKLocales() {
        let hanRegex = /\p{Unified_Ideograph}/
        for localeID in ["en", "ar"] {
            let localizer = KikoLocalizer(initialPreference: .specific(localeID))
            for key in KikoStringKey.allCases {
                let value = key.isPluralized
                    ? localizer.plural(key, count: 3)
                    : localizer.t(key)
                #expect(
                    value.firstMatch(of: hanRegex) == nil,
                    "Locale \(localeID) leaked CJK ideographs in \(key.rawValue): \(value)"
                )
            }
        }
    }

    @MainActor
    @Test("All supported locales forbid decorative northeast (U+2197) and rightward (U+2192) arrows and pipe dividers")
    func verifyForbiddenArrowsAndPipesAbsentAcrossAllLocales() {
        let forbiddenScalars: [Unicode.Scalar] = [
            "\u{2197}", // northeast arrow
            "\u{2192}", // rightward arrow
            "|"         // standalone pipe separator
        ]

        for locale in KikoLocaleCatalog.supportedLocales {
            let localizer = KikoLocalizer(initialPreference: .specific(locale.identifier))
            for key in KikoStringKey.allCases {
                let samples: [String] = key.isPluralized
                    ? [0, 1, 2, 3, 11].map { localizer.plural(key, count: $0) }
                    : [localizer.t(key)]

                for value in samples {
                    for scalar in forbiddenScalars {
                        #expect(
                            !value.unicodeScalars.contains(scalar),
                            "Forbidden character '\(scalar)' found in \(locale.identifier) key \(key.rawValue): \(value)"
                        )
                    }
                }
            }
        }
    }

    @MainActor
    @Test("CLDR plural rules and automatic RTL layout direction work across scripts")
    func verifyCLDRPluralsAndRTLDirection() {
        let enLocalizer = KikoLocalizer(initialPreference: .specific("en"))
        #expect(enLocalizer.plural(.pluralSidebarRunningTasksCount, count: 1) == "1 task running")
        #expect(enLocalizer.plural(.pluralSidebarRunningTasksCount, count: 4) == "4 tasks running")
        #expect(enLocalizer.activeLocale.layoutDirection == .leftToRight)

        let arLocalizer = KikoLocalizer(initialPreference: .specific("ar"))
        #expect(arLocalizer.activeLocale.isRightToLeft)
        #expect(arLocalizer.activeLocale.layoutDirection == .rightToLeft)
        #expect(arLocalizer.plural(.pluralSidebarRunningTasksCount, count: 1) == "مهمة واحدة قيد التشغيل")
        #expect(arLocalizer.plural(.pluralSidebarRunningTasksCount, count: 2) == "مهمتان قيد التشغيل")

        let jaLocalizer = KikoLocalizer(initialPreference: .specific("ja"))
        #expect(!jaLocalizer.activeLocale.isRightToLeft)
        #expect(jaLocalizer.t(.navEmployees) == "AI社員")

        let hantLocalizer = KikoLocalizer(initialPreference: .specific("zh-Hant"))
        #expect(hantLocalizer.t(.navEmployees) == "AI 員工")
    }

    @MainActor
    @Test("BCP-47 system language negotiation and live multi-language switching")
    func verifySystemLanguageNegotiationAndLiveSwitch() {
        #expect(KikoLocaleCatalog.negotiateSystemLocale(preferredLanguages: ["zh-HK"]).identifier == "zh-Hant")
        #expect(KikoLocaleCatalog.negotiateSystemLocale(preferredLanguages: ["zh-CN"]).identifier == "zh-Hans")
        #expect(KikoLocaleCatalog.negotiateSystemLocale(preferredLanguages: ["ja-JP"]).identifier == "ja")
        #expect(KikoLocaleCatalog.negotiateSystemLocale(preferredLanguages: ["ar-SA"]).identifier == "ar")
        #expect(KikoLocaleCatalog.negotiateSystemLocale(preferredLanguages: ["en-GB"]).identifier == "en")

        let suiteName = "com.kikoteam.kiko.i18nTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defer { defaults.removePersistentDomain(forName: suiteName) }

        let localizer = KikoLocalizer(
            initialPreference: .system,
            systemPreferredLanguages: ["ja-JP", "en-US"],
            userDefaults: defaults
        )
        #expect(localizer.activeLocale.identifier == "ja")
        #expect(localizer.t(.navChat) == "チャット")

        localizer.preference = .specific("ar")
        #expect(localizer.activeLocale.identifier == "ar")
        #expect(localizer.t(.navChat) == "المحادثات")
        #expect(defaults.string(forKey: "kiko.macos.preferredLocale") == "ar")
    }
}
