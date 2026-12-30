import KikoDomain
import SwiftUI

public struct WorkbenchRootView: View {
    @Bindable private var store: WorkbenchStore
    @Bindable private var localizer: KikoLocalizer
    @Bindable private var themeManager: KikoThemeManager
    @State private var columnVisibility: NavigationSplitViewVisibility = .all

    public init(
        store: WorkbenchStore,
        localizer: KikoLocalizer,
        themeManager: KikoThemeManager = KikoThemeManager()
    ) {
        self.store = store
        self.localizer = localizer
        self.themeManager = themeManager
    }

    public var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            SidebarNavigationColumn(store: store, localizer: localizer)
                .navigationSplitViewColumnWidth(
                    min: KikoMetrics.Layout.sidebarMinWidth,
                    ideal: KikoMetrics.Layout.sidebarIdealWidth,
                    max: KikoMetrics.Layout.sidebarMaxWidth
                )
        } detail: {
            ConversationDetailColumn(store: store, localizer: localizer)
                .navigationSplitViewColumnWidth(
                    min: KikoMetrics.Layout.detailMinWidth,
                    ideal: KikoMetrics.Layout.detailIdealWidth
                )
        }
        .inspector(isPresented: $store.isInspectorVisible) {
            TaskInspectorColumn(store: store, localizer: localizer)
                .inspectorColumnWidth(
                    min: KikoMetrics.Layout.inspectorMinWidth,
                    ideal: KikoMetrics.Layout.inspectorIdealWidth,
                    max: KikoMetrics.Layout.inspectorMaxWidth
                )
        }
        .tint(KikoColors.brandMint)
        .environment(\.locale, localizer.activeLocale.foundationLocale)
        .environment(\.layoutDirection, localizer.activeLocale.layoutDirection)
        .preferredColorScheme(themeManager.appearanceMode.preferredColorScheme)
        .toolbar {
            ToolbarItemGroup(placement: .primaryAction) {
                if let pendingCount = store.currentWorkspace?.pendingApprovalCount, pendingCount > 0 {
                    Button {
                        jumpToFirstPendingConfirmation()
                    } label: {
                        Label(
                            localizer.plural(.pluralToolbarPendingConfirmations, count: pendingCount),
                            systemImage: "bell.badge.fill"
                        )
                    }
                    .tint(KikoColors.statusWarning)
                    .accessibilityIdentifier("toolbar.pendingConfirmations")
                }

                Menu {
                    Picker(localizer.t(.toolbarAppearanceMenu), selection: $themeManager.appearanceMode) {
                        ForEach(KikoAppearanceMode.allCases) { mode in
                            Label(localizer.appearanceTitle(mode), systemImage: mode.systemImage)
                                .tag(mode)
                        }
                    }
                } label: {
                    Label(
                        localizer.appearanceTitle(themeManager.appearanceMode),
                        systemImage: themeManager.appearanceMode.systemImage
                    )
                }
                .help(localizer.t(.toolbarAppearanceMenu))
                .accessibilityIdentifier("toolbar.appearanceSwitcher")

                Menu {
                    Picker(localizer.t(.toolbarLanguageMenu), selection: $localizer.preference) {
                        Text(localizer.t(.toolbarLanguageFollowSystem))
                            .tag(KikoLanguagePreference.system)

                        Divider()

                        ForEach(KikoLocaleCatalog.supportedLocales) { locale in
                            Text(locale.nativeDisplayName)
                                .tag(KikoLanguagePreference.specific(locale.identifier))
                        }
                    }
                } label: {
                    Label(localizer.activeLocale.nativeDisplayName, systemImage: "globe")
                }
                .help(localizer.t(.toolbarLanguageMenu))
                .accessibilityIdentifier("toolbar.languageSwitcher")

                Button {
                    store.isInspectorVisible.toggle()
                } label: {
                    Label(
                        localizer.t(.toolbarToggleInspector),
                        systemImage: "sidebar.trailing"
                    )
                }
                .help(localizer.t(.toolbarToggleInspector))
                .keyboardShortcut("i", modifiers: [.command, .shift])
                .accessibilityIdentifier("toolbar.toggleInspector")
            }
        }
        .task {
            themeManager.appearanceMode.applyToAppKitApplication()
            if store.account == nil {
                await store.bootstrap()
            }
        }
    }

    private func jumpToFirstPendingConfirmation() {
        store.selectedSection = .chat
        store.isInspectorVisible = true
        if let pendingConv = store.conversations.first(where: { $0.pendingConfirmationCount > 0 }) {
            store.selectConversation(pendingConv.id)
        }
        if let pendingTask = store.activeTasks.first(where: { $0.pendingConfirmation != nil }) {
            store.selectedTaskID = pendingTask.id
        }
    }
}
