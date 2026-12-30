import SwiftUI

/// Standard macOS top menu bar commands and keyboard shortcuts for KIKO Workbench.
public struct KikoWorkbenchCommands: Commands {
    @Bindable private var store: WorkbenchStore
    @Bindable private var localizer: KikoLocalizer
    @Bindable private var themeManager: KikoThemeManager

    public init(
        store: WorkbenchStore,
        localizer: KikoLocalizer,
        themeManager: KikoThemeManager
    ) {
        self.store = store
        self.localizer = localizer
        self.themeManager = themeManager
    }

    public var body: some Commands {
        CommandGroup(replacing: .newItem) {
            Button(localizer.t(.toolbarNewChat)) {
                store.requestNewChatPicker()
            }
            .keyboardShortcut("n", modifiers: .command)
        }

        CommandMenu(localizer.t(.menuConversationTitle)) {
            Button(localizer.t(.menuFocusComposer)) {
                store.requestComposerFocus()
            }
            .keyboardShortcut("l", modifiers: .command)
            .disabled(store.selectedConversationID == nil)

            Button(localizer.t(.menuFocusSearch)) {
                store.requestSearchFocus()
            }
            .keyboardShortcut("k", modifiers: .command)

            Divider()

            Button(localizer.t(.menuStopStreaming)) {
                store.stopActiveTurn()
            }
            .keyboardShortcut(".", modifiers: .command)
            .disabled(!store.isStreamingTurn)
        }

        CommandGroup(after: .toolbar) {
            Button(localizer.t(.toolbarToggleInspector)) {
                store.isInspectorVisible.toggle()
            }
            .keyboardShortcut("i", modifiers: [.command, .shift])

            Picker(localizer.t(.toolbarAppearanceMenu), selection: $themeManager.appearanceMode) {
                ForEach(KikoAppearanceMode.allCases) { mode in
                    Text(localizer.appearanceTitle(mode)).tag(mode)
                }
            }

            Picker(localizer.t(.toolbarLanguageMenu), selection: $localizer.preference) {
                Text(localizer.t(.toolbarLanguageFollowSystem))
                    .tag(KikoLanguagePreference.system)
                Divider()
                ForEach(KikoLocaleCatalog.supportedLocales) { locale in
                    Text(locale.nativeDisplayName)
                        .tag(KikoLanguagePreference.specific(locale.identifier))
                }
            }
        }
    }
}
