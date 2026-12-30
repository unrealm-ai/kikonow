import Foundation
import KikoDomain
import Observation

@MainActor
@Observable
public final class KikoLocalizer {
    private static let storageKey = "kiko.macos.preferredLocale"

    public var preference: KikoLanguagePreference {
        didSet {
            guard oldValue != preference else { return }
            userDefaults.set(preference.persistedValue, forKey: Self.storageKey)
        }
    }

    @ObservationIgnored
    private let userDefaults: UserDefaults

    @ObservationIgnored
    private let systemPreferredLanguages: [String]

    @ObservationIgnored
    private var bundleCache: [String: Bundle] = [:]

    public init(
        initialPreference: KikoLanguagePreference? = nil,
        systemPreferredLanguages: [String] = Locale.preferredLanguages,
        userDefaults: UserDefaults = .standard
    ) {
        self.userDefaults = userDefaults
        self.systemPreferredLanguages = systemPreferredLanguages

        if let initialPreference {
            self.preference = initialPreference
        } else {
            let savedRaw = userDefaults.string(forKey: Self.storageKey)
            self.preference = KikoLanguagePreference.fromPersisted(savedRaw)
        }
    }

    /// Currently active locale descriptor resolved from user preference or macOS system language negotiation.
    public var activeLocale: KikoLocaleDescriptor {
        switch preference {
        case .system:
            return KikoLocaleCatalog.negotiateSystemLocale(
                preferredLanguages: systemPreferredLanguages
            )
        case .specific(let identifier):
            return KikoLocaleCatalog.descriptor(for: identifier)
                ?? KikoLocaleCatalog.fallbackLocale
        }
    }

    public static var resourceBundle: Bundle {
        Bundle.module
    }

    // MARK: - String & Plural Resolution

    public func t(_ key: KikoStringKey, _ params: [String: String] = [:]) -> String {
        let bundle = resolvedBundle(for: activeLocale.identifier)
        let fallback = fallbackBundle()
        let fallbackTemplate = fallback.localizedString(
            forKey: key.rawValue,
            value: key.rawValue,
            table: "Localizable"
        )
        let template = bundle.localizedString(
            forKey: key.rawValue,
            value: fallbackTemplate,
            table: "Localizable"
        )

        guard !params.isEmpty else {
            return template
        }
        var rendered = template
        for (name, value) in params {
            rendered = rendered.replacingOccurrences(of: "{\(name)}", with: value)
        }
        return rendered
    }

    /// Formats a CLDR pluralized string key defined in `Localizable.xcstrings` (`%lld`).
    public func plural(_ key: KikoStringKey, count: Int) -> String {
        let bundle = resolvedBundle(for: activeLocale.identifier)
        let fallback = fallbackBundle()
        let fallbackFormat = fallback.localizedString(
            forKey: key.rawValue,
            value: key.rawValue,
            table: "Localizable"
        )
        let format = bundle.localizedString(
            forKey: key.rawValue,
            value: fallbackFormat,
            table: "Localizable"
        )
        return String(
            format: format,
            locale: activeLocale.foundationLocale,
            Int64(count)
        )
    }

    // MARK: - Domain Enum Localization

    public func appearanceTitle(_ mode: KikoAppearanceMode) -> String {
        switch mode {
        case .system:
            return t(.toolbarAppearanceSystem)
        case .light:
            return t(.toolbarAppearanceLight)
        case .dark:
            return t(.toolbarAppearanceDark)
        }
    }

    public func sectionTitle(_ section: WorkbenchSection) -> String {
        switch section {
        case .chat:
            return t(.navChat)
        case .employees:
            return t(.navEmployees)
        case .tasks:
            return t(.navTasks)
        case .templates:
            return t(.navTemplates)
        case .resources:
            return t(.navResources)
        case .settings:
            return t(.navSettings)
        }
    }

    public func roleTitle(_ role: WorkspaceRole) -> String {
        switch role {
        case .owner:
            return t(.workspaceRoleOwner)
        case .admin:
            return t(.workspaceRoleAdmin)
        case .member:
            return t(.workspaceRoleMember)
        }
    }

    public func availabilityTitle(_ availability: EmployeeAvailability) -> String {
        switch availability {
        case .active:
            return t(.employeeStatusActive)
        case .busy:
            return t(.employeeStatusBusy)
        case .disabled:
            return t(.employeeStatusDisabled)
        }
    }

    public func phaseTitle(_ phase: TaskPhase) -> String {
        switch phase {
        case .queued:
            return t(.taskPhaseQueued)
        case .preparingEnvironment:
            return t(.taskPhasePreparing)
        case .running:
            return t(.taskPhaseRunning)
        case .waitingConfirmation:
            return t(.taskPhaseWaitingConfirmation)
        case .waitingAcceptance:
            return t(.taskPhaseWaitingAcceptance)
        case .completed:
            return t(.taskPhaseCompleted)
        case .stopped:
            return t(.taskPhaseStopped)
        case .failed:
            return t(.taskPhaseFailed)
        }
    }

    // MARK: - Locale-Aware Value Formatting

    public func formatNumber(_ value: Int) -> String {
        value.formatted(.number.locale(activeLocale.foundationLocale))
    }

    public func formatTime(_ date: Date) -> String {
        date.formatted(
            Date.FormatStyle(date: .omitted, time: .shortened)
                .locale(activeLocale.foundationLocale)
        )
    }

    public func formatByteCount(_ bytes: Int64) -> String {
        bytes.formatted(
            .byteCount(style: .file)
                .locale(activeLocale.foundationLocale)
        )
    }

    // MARK: - Bundle Lookup

    private func fallbackBundle() -> Bundle {
        resolvedBundle(for: KikoLocaleCatalog.fallbackLocale.identifier)
    }

    private func resolvedBundle(for identifier: String) -> Bundle {
        if let cached = bundleCache[identifier] {
            return cached
        }
        let candidates = [identifier, identifier.lowercased()]
        for candidate in candidates {
            if let path = Bundle.module.path(forResource: candidate, ofType: "lproj"),
               let bundle = Bundle(path: path) {
                bundleCache[identifier] = bundle
                return bundle
            }
        }
        return Bundle.module
    }
}
