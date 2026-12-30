import Foundation

/// Strongly-typed localization keys backed by `Resources/Localizable.xcstrings` (Apple String Catalog).
/// No per-language dictionaries are hardcoded in Swift source; adding new languages is purely a resource catalog change.
public enum KikoStringKey: String, CaseIterable, Hashable, Sendable {
    // App & Window
    case appTitle = "app.title"
    case appPlatformSubtitle = "app.platformSubtitle"
    case toolbarAppearanceMenu = "toolbar.appearanceMenu"
    case toolbarAppearanceSystem = "toolbar.appearance.system"
    case toolbarAppearanceLight = "toolbar.appearance.light"
    case toolbarAppearanceDark = "toolbar.appearance.dark"
    case toolbarLanguageMenu = "toolbar.languageMenu"
    case toolbarLanguageFollowSystem = "toolbar.language.followSystem"
    case toolbarToggleInspector = "toolbar.toggleInspector"
    case toolbarNewChat = "toolbar.newChat"

    // Pluralized Counters (CLDR plural rules via Localizable.xcstrings)
    case pluralToolbarPendingConfirmations = "toolbar.pendingConfirmations"
    case pluralWorkspacePendingBadge = "workspace.pendingBadge"
    case pluralSidebarRunningTasksCount = "sidebar.runningTasksCount"
    case pluralInspectorArtifactsTab = "inspector.tab.artifactsCount"

    // Navigation Sections
    case navSectionPlatform = "nav.section.platform"
    case navChat = "nav.chat"
    case navEmployees = "nav.employees"
    case navTasks = "nav.tasks"
    case navTemplates = "nav.templates"
    case navResources = "nav.resources"
    case navSettings = "nav.settings"

    // Workspace & Account
    case workspaceSwitchLabel = "workspace.switchLabel"
    case workspaceRoleOwner = "workspace.role.owner"
    case workspaceRoleAdmin = "workspace.role.admin"
    case workspaceRoleMember = "workspace.role.member"

    // Sidebar Conversations
    case sidebarConversationsHeader = "sidebar.conversations.header"
    case sidebarSearchPlaceholder = "sidebar.search.placeholder"
    case sidebarEmptySearch = "sidebar.empty.search"
    case sidebarEmptyConversations = "sidebar.empty.conversations"
    case sidebarPendingConfirmTag = "sidebar.pendingConfirmTag"
    case sidebarNewChatTitle = "sidebar.newChat.title"
    case sidebarNewChatSubtitle = "sidebar.newChat.subtitle"
    case sidebarStartCollaboration = "sidebar.startCollaboration"

    // Employee Availability
    case employeeStatusActive = "employee.status.active"
    case employeeStatusBusy = "employee.status.busy"
    case employeeStatusDisabled = "employee.status.disabled"
    case employeeEngineModelMeta = "employee.engineModelMeta"

    // Center Conversation Header & States
    case chatHeaderSubtitle = "chat.header.subtitle"
    case chatLoading = "chat.loading"
    case chatErrorRetry = "chat.error.retry"
    case chatNoSelectionTitle = "chat.noSelection.title"
    case chatNoSelectionBody = "chat.noSelection.body"
    case chatWelcomeTitle = "chat.welcome.title"
    case chatWelcomeBody = "chat.welcome.body"
    case chatQuickPromptProgressLabel = "chat.quickPrompt.progressLabel"
    case chatQuickPromptProgressText = "chat.quickPrompt.progressText"
    case chatQuickPromptFilesLabel = "chat.quickPrompt.filesLabel"
    case chatQuickPromptFilesText = "chat.quickPrompt.filesText"
    case chatScrollToBottom = "chat.scrollToBottom"

    // Message Cards & Markdown
    case messageSenderYou = "message.sender.you"
    case messageThinkingBadge = "message.thinking.badge"
    case messageStreamingBadge = "message.streaming.badge"
    case messageInterruptedBadge = "message.interrupted.badge"
    case messageSubSessionStarted = "message.subSession.started"
    case messageOpenTaskInspector = "message.openTaskInspector"
    case markdownCodeDefaultLabel = "markdown.code.defaultLabel"
    case markdownCodeCopy = "markdown.code.copy"
    case markdownCodeCopied = "markdown.code.copied"

    // Error Banner & Retry Diagnostics
    case bannerSendFailedTitle = "banner.sendFailed.title"
    case bannerActionFailedTitle = "banner.actionFailed.title"
    case bannerRetrySend = "banner.retrySend"
    case bannerDismissAria = "banner.dismissAria"
    case bannerRequestIDTag = "banner.requestIDTag"

    // macOS Menu Bar Commands
    case menuConversationTitle = "menu.conversation.title"
    case menuFocusComposer = "menu.conversation.focusComposer"
    case menuFocusSearch = "menu.conversation.focusSearch"
    case menuStopStreaming = "menu.conversation.stopStreaming"

    // Composer (AppKit RichChatTextView + Dock)
    case composerPlaceholder = "composer.placeholder"
    case composerHint = "composer.hint"
    case composerAttachButton = "composer.attachButton"
    case composerAttachPanelPrompt = "composer.attachPanelPrompt"
    case composerRemoveAttachmentAria = "composer.removeAttachmentAria"
    case composerReferenceBanner = "composer.referenceBanner"
    case composerClearReferenceAria = "composer.clearReferenceAria"
    case composerSendButton = "composer.sendButton"
    case composerStopButton = "composer.stopButton"
    case composerDropFilesHint = "composer.dropFilesHint"

    // Right Task Inspector
    case inspectorTitle = "inspector.title"
    case inspectorSwitchTask = "inspector.switchTask"
    case inspectorEmptyTitle = "inspector.empty.title"
    case inspectorEmptyBody = "inspector.empty.body"
    case inspectorTabSteps = "inspector.tab.steps"
    case inspectorTabActivity = "inspector.tab.activity"
    case inspectorTabArtifacts = "inspector.tab.artifacts"

    // Task Phases
    case taskPhaseQueued = "task.phase.queued"
    case taskPhasePreparing = "task.phase.preparing"
    case taskPhaseRunning = "task.phase.running"
    case taskPhaseWaitingConfirmation = "task.phase.waitingConfirmation"
    case taskPhaseWaitingAcceptance = "task.phase.waitingAcceptance"
    case taskPhaseCompleted = "task.phase.completed"
    case taskPhaseStopped = "task.phase.stopped"
    case taskPhaseFailed = "task.phase.failed"

    // Human Confirmation Card
    case confirmationCardTitle = "confirmation.card.title"
    case confirmationApproveButton = "confirmation.approveButton"
    case confirmationRejectButton = "confirmation.rejectButton"

    // Inspector Artifacts & Activity
    case artifactsEmpty = "artifacts.empty"
    case artifactsReferenceInChat = "artifacts.referenceInChat"
    case artifactsPreviewExcerpt = "artifacts.previewExcerpt"
    case artifactsHideExcerpt = "artifacts.hideExcerpt"
    case activityEmpty = "activity.empty"

    // Non-Chat Sections Directory / Placeholder
    case directoryEmployeesTitle = "directory.employees.title"
    case directoryEmployeesSubtitle = "directory.employees.subtitle"
    case directoryOpenDirectChat = "directory.openDirectChat"
    case sectionPlaceholderTitle = "section.placeholder.title"
    case sectionPlaceholderBody = "section.placeholder.body"
    case sectionBackToChat = "section.backToChat"

    public var isPluralized: Bool {
        switch self {
        case .pluralToolbarPendingConfirmations,
             .pluralWorkspacePendingBadge,
             .pluralSidebarRunningTasksCount,
             .pluralInspectorArtifactsTab:
            return true
        default:
            return false
        }
    }
}
