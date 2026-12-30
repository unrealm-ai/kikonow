import Foundation
import KikoDomain
import SwiftUI
import Testing
@testable import KikoUI

@Suite("Design System Tokens & Appearance Manager")
struct ThemeSystemTests {
    @MainActor
    @Test("KikoThemeManager persists appearance mode selection and maps preferredColorScheme")
    func appearanceModePersistenceAndSchemeMapping() {
        let suiteName = "com.kikoteam.kiko.themeTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defer { defaults.removePersistentDomain(forName: suiteName) }

        let manager = KikoThemeManager(userDefaults: defaults)
        #expect(manager.appearanceMode == .system)
        #expect(manager.appearanceMode.preferredColorScheme == nil)

        manager.appearanceMode = .dark
        #expect(manager.appearanceMode.preferredColorScheme == .dark)
        #expect(defaults.string(forKey: "kiko.macos.appearanceMode") == "dark")

        let reloaded = KikoThemeManager(userDefaults: defaults)
        #expect(reloaded.appearanceMode == .dark)

        reloaded.appearanceMode = .light
        #expect(reloaded.appearanceMode.preferredColorScheme == .light)
    }

    @Test("TaskPhase maps deterministically to semantic design tones")
    func taskPhaseSemanticToneMapping() {
        #expect(KikoTheme.semanticTone(for: .running) == .info)
        #expect(KikoTheme.semanticTone(for: .waitingConfirmation) == .warning)
        #expect(KikoTheme.semanticTone(for: .completed) == .success)
        #expect(KikoTheme.semanticTone(for: .stopped) == .neutral)
        #expect(KikoTheme.semanticTone(for: .failed) == .danger)
    }
}
