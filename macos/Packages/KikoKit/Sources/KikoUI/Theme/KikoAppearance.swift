import AppKit
import Foundation
import Observation
import SwiftUI

public enum KikoAppearanceMode: String, CaseIterable, Identifiable, Hashable, Sendable {
    case system
    case light
    case dark

    public var id: String { rawValue }

    public var preferredColorScheme: ColorScheme? {
        switch self {
        case .system:
            return nil
        case .light:
            return .light
        case .dark:
            return .dark
        }
    }

    public var systemImage: String {
        switch self {
        case .system:
            return "circle.lefthalf.filled"
        case .light:
            return "sun.max"
        case .dark:
            return "moon"
        }
    }

    @MainActor
    public func applyToAppKitApplication() {
        switch self {
        case .system:
            NSApp?.appearance = nil
        case .light:
            NSApp?.appearance = NSAppearance(named: .aqua)
        case .dark:
            NSApp?.appearance = NSAppearance(named: .darkAqua)
        }
    }
}

@MainActor
@Observable
public final class KikoThemeManager {
    private static let storageKey = "kiko.macos.appearanceMode"

    public var appearanceMode: KikoAppearanceMode {
        didSet {
            guard oldValue != appearanceMode else { return }
            userDefaults.set(appearanceMode.rawValue, forKey: Self.storageKey)
            appearanceMode.applyToAppKitApplication()
        }
    }

    @ObservationIgnored
    private let userDefaults: UserDefaults

    public init(
        initialMode: KikoAppearanceMode? = nil,
        userDefaults: UserDefaults = .standard
    ) {
        self.userDefaults = userDefaults
        if let initialMode {
            self.appearanceMode = initialMode
        } else if let savedRaw = userDefaults.string(forKey: Self.storageKey),
                  let saved = KikoAppearanceMode(rawValue: savedRaw) {
            self.appearanceMode = saved
        } else {
            self.appearanceMode = .system
        }
    }
}
