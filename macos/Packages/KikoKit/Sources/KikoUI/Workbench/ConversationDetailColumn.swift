import AppKit
import KikoDomain
import SwiftUI

struct ConversationDetailColumn: View {
    @Bindable var store: WorkbenchStore
    var localizer: KikoLocalizer

    @State private var scrollPosition = ScrollPosition(idType: ChatMessage.ID.self)
    @State private var isNearBottom: Bool = true
    @State private var composerHeight: CGFloat = KikoMetrics.Layout.composerMinHeight

    var body: some View {
        Group {
            switch store.selectedSection {
            case .chat:
                chatWorkbenchContent
            case .employees:
                employeesDirectoryContent
            case .tasks, .templates, .resources, .settings:
                milestoneSectionPlaceholder(for: store.selectedSection)
            }
        }
        .frame(minHeight: KikoMetrics.Layout.detailMinHeight)
        .background(KikoColors.canvasBackground)
    }

    // MARK: - Main Chat Column

    @ViewBuilder
    private var chatWorkbenchContent: some View {
        if let summary = store.selectedConversationSummary {
            VStack(spacing: 0) {
                conversationHeader(summary)

                if let banner = store.activeBanner {
                    errorNoticeBanner(banner)
                }

                ZStack(alignment: .bottom) {
                    messageStreamView(summary: summary)

                    if !isNearBottom && store.hasAnyMessages {
                        Button {
                            withAnimation(.easeOut(duration: 0.18)) {
                                scrollPosition.scrollTo(edge: .bottom)
                            }
                        } label: {
                            Label(localizer.t(.chatScrollToBottom), systemImage: "arrow.down")
                                .font(KikoTypography.captionMedium)
                                .padding(.horizontal, KikoMetrics.Spacing.xl)
                                .padding(.vertical, KikoMetrics.Spacing.sm)
                                .background(.regularMaterial, in: Capsule())
                                .overlay(
                                    Capsule()
                                        .strokeBorder(KikoColors.subtleBorder, lineWidth: KikoMetrics.Border.hairline)
                                )
                        }
                        .buttonStyle(.plain)
                        .padding(.bottom, KikoMetrics.Spacing.xl)
                        .accessibilityIdentifier("chat.scrollToBottom")
                    }
                }

                composerDock(employee: summary.employee)
            }
        } else {
            emptySelectionState
        }
    }

    private func conversationHeader(_ summary: ConversationSummary) -> some View {
        let employee = summary.employee
        return HStack(spacing: KikoMetrics.Spacing.xl) {
            EmployeeAvatarBadge(employee: employee, size: 36)

            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                HStack(spacing: KikoMetrics.Spacing.md) {
                    Text(employee.name)
                        .font(KikoTypography.headerTitle)

                    Text(employee.roleTitle)
                        .font(KikoTypography.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }

                HStack(spacing: KikoMetrics.Spacing.md) {
                    Text(localizer.availabilityTitle(employee.availability))
                        .font(KikoTypography.microMedium)
                        .foregroundStyle(KikoColors.brandMint)

                    KikoTagCapsule(
                        localizer.t(
                            .employeeEngineModelMeta,
                            ["engine": employee.engine.displayLabel, "model": employee.modelName]
                        ),
                        tone: .neutral,
                        monospaced: true
                    )
                }
            }

            Spacer()
        }
        .padding(.horizontal, KikoMetrics.Spacing.gutter)
        .padding(.vertical, KikoMetrics.Spacing.xl)
        .kikoHeaderBar()
    }

    // MARK: - Non-Blocking Error & One-Click Retry Banner

    private func errorNoticeBanner(_ banner: WorkbenchNoticeBanner) -> some View {
        HStack(alignment: .center, spacing: KikoMetrics.Spacing.lg) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(KikoTypography.controlStrong)
                .foregroundStyle(KikoColors.statusDanger)

            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                Text(localizer.t(banner.isSendFailure ? .bannerSendFailedTitle : .bannerActionFailedTitle))
                    .font(KikoTypography.captionStrong)

                HStack(spacing: KikoMetrics.Spacing.md) {
                    Text(banner.detail)
                        .font(KikoTypography.footnote)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)

                    if let requestID = banner.requestID, !requestID.isEmpty {
                        KikoTagCapsule(
                            localizer.t(.bannerRequestIDTag, ["id": requestID]),
                            tone: .danger,
                            monospaced: true
                        )
                    }
                }
            }

            Spacer(minLength: KikoMetrics.Spacing.sm)

            if banner.retryPayload != nil {
                Button(localizer.t(.bannerRetrySend)) {
                    store.retryFailedSend()
                }
                .buttonStyle(.borderedProminent)
                .tint(KikoColors.brandMint)
                .controlSize(.small)
                .fixedSize()
                .accessibilityIdentifier("chat.bannerRetryButton")
            }

            Button {
                store.dismissBanner()
            } label: {
                Image(systemName: "xmark")
                    .font(KikoTypography.microMedium)
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(localizer.t(.bannerDismissAria))
            .accessibilityIdentifier("chat.bannerDismissButton")
        }
        .padding(.horizontal, KikoMetrics.Spacing.gutter)
        .padding(.vertical, KikoMetrics.Spacing.lg)
        .background(KikoColors.statusDangerSoft)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(KikoColors.subtleBorder)
                .frame(height: KikoMetrics.Border.hairline)
        }
        .accessibilityIdentifier("chat.errorBanner")
    }

    // MARK: - macOS 15 ScrollPosition Message List (Zero-Array-Diff Streaming)

    @ViewBuilder
    private func messageStreamView(summary: ConversationSummary) -> some View {
        switch store.conversationLoadState {
        case .idle, .loading:
            VStack(spacing: KikoMetrics.Spacing.lg) {
                ProgressView()
                Text(localizer.t(.chatLoading))
                    .font(KikoTypography.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

        case .failed(let message):
            VStack(spacing: KikoMetrics.Spacing.xl) {
                Image(systemName: "exclamationmark.triangle")
                    .font(.system(size: 26))
                    .foregroundStyle(KikoColors.statusWarning)
                Text(message)
                    .font(KikoTypography.control)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
                Button(localizer.t(.chatErrorRetry)) {
                    store.reloadCurrentConversation()
                }
                .buttonStyle(.borderedProminent)
            }
            .padding(KikoMetrics.Spacing.page)
            .frame(maxWidth: .infinity, maxHeight: .infinity)

        case .loaded:
            if !store.hasAnyMessages {
                welcomeConversationPrompt(employee: summary.employee)
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: KikoMetrics.Spacing.section) {
                        ForEach(store.committedMessages) { message in
                            MessageCardView(
                                message: message,
                                localizer: localizer,
                                onSelectTask: { taskID in
                                    store.focusTaskInInspector(taskID)
                                }
                            )
                            .id(message.id)
                        }

                        if let streamingTurn = store.activeStreamingTurn {
                            StreamingMessageCardView(
                                turn: streamingTurn,
                                localizer: localizer,
                                onSelectTask: { taskID in
                                    store.focusTaskInInspector(taskID)
                                }
                            )
                            .id(streamingTurn.id)
                        }
                    }
                    .scrollTargetLayout()
                    .padding(.horizontal, 22)
                    .padding(.vertical, 18)
                }
                .defaultScrollAnchor(.bottom)
                .scrollPosition($scrollPosition)
                .onScrollGeometryChange(for: Bool.self) { geometry in
                    let distanceToBottom = geometry.contentSize.height
                        - (geometry.contentOffset.y + geometry.containerSize.height)
                    return distanceToBottom <= 54
                } action: { _, nearBottom in
                    isNearBottom = nearBottom
                }
                .onChange(of: store.streamScrollTick) { _, _ in
                    if isNearBottom {
                        scrollPosition.scrollTo(edge: .bottom)
                    }
                }
            }
        }
    }

    private func welcomeConversationPrompt(employee: AIEmployee) -> some View {
        VStack(spacing: KikoMetrics.Spacing.section) {
            EmployeeAvatarBadge(employee: employee, size: 54)

            VStack(spacing: KikoMetrics.Spacing.sm) {
                Text(localizer.t(.chatWelcomeTitle, ["name": employee.name]))
                    .font(KikoTypography.heroTitle)

                Text(
                    localizer.t(
                        .chatWelcomeBody,
                        ["role": employee.roleTitle]
                    )
                )
                .font(KikoTypography.control)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 440)
            }

            ViewThatFits(in: .horizontal) {
                HStack(spacing: KikoMetrics.Spacing.lg) {
                    quickPromptChip(
                        label: localizer.t(.chatQuickPromptProgressLabel),
                        prompt: localizer.t(.chatQuickPromptProgressText),
                        icon: "list.bullet.clipboard"
                    )
                    quickPromptChip(
                        label: localizer.t(.chatQuickPromptFilesLabel),
                        prompt: localizer.t(.chatQuickPromptFilesText),
                        icon: "folder.badge.gearshape"
                    )
                }

                VStack(spacing: KikoMetrics.Spacing.md) {
                    quickPromptChip(
                        label: localizer.t(.chatQuickPromptProgressLabel),
                        prompt: localizer.t(.chatQuickPromptProgressText),
                        icon: "list.bullet.clipboard"
                    )
                    quickPromptChip(
                        label: localizer.t(.chatQuickPromptFilesLabel),
                        prompt: localizer.t(.chatQuickPromptFilesText),
                        icon: "folder.badge.gearshape"
                    )
                }
            }
            .padding(.top, KikoMetrics.Spacing.xs)
        }
        .padding(KikoMetrics.Spacing.hero)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func quickPromptChip(label: String, prompt: String, icon: String) -> some View {
        Button {
            store.sendPrompt(prompt)
        } label: {
            Label(label, systemImage: icon)
                .font(KikoTypography.subheadlineMedium)
                .padding(.horizontal, KikoMetrics.Spacing.xxl)
                .padding(.vertical, 9)
        }
        .buttonStyle(
            KikoSelectableCardButtonStyle(
                radius: KikoMetrics.Radius.lg,
                idleFill: KikoColors.surfaceCard,
                showIdleBorder: true
            )
        )
    }

    // MARK: - AppKit-Backed Composer Dock

    private func composerDock(employee: AIEmployee) -> some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
            if let artifact = store.referencedArtifact {
                HStack(spacing: KikoMetrics.Spacing.md) {
                    Image(systemName: "doc.text.magnifyingglass")
                        .font(KikoTypography.captionMedium)
                        .foregroundStyle(KikoColors.brandMint)

                    Text(
                        localizer.t(
                            .composerReferenceBanner,
                            ["path": artifact.relativePath, "version": artifact.versionLabel]
                        )
                    )
                    .font(KikoTypography.captionMedium)
                    .lineLimit(1)

                    Spacer()

                    Button {
                        store.referencedArtifact = nil
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .foregroundStyle(.secondary)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(localizer.t(.composerClearReferenceAria))
                }
                .padding(.horizontal, KikoMetrics.Spacing.lg)
                .padding(.vertical, KikoMetrics.Spacing.sm)
                .background(
                    RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous)
                        .fill(KikoColors.brandMintSoft)
                )
            }

            if !store.draftAttachments.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: KikoMetrics.Spacing.md) {
                        ForEach(store.draftAttachments) { attachment in
                            HStack(spacing: KikoMetrics.Spacing.sm) {
                                Image(systemName: attachment.isImage ? "photo" : "doc")
                                    .font(KikoTypography.footnote)
                                    .foregroundStyle(KikoColors.brandMint)

                                Text(attachment.fileName)
                                    .font(KikoTypography.captionMedium)
                                    .lineLimit(1)

                                if attachment.byteSize > 0 {
                                    Text(localizer.formatByteCount(attachment.byteSize))
                                        .font(KikoTypography.micro)
                                        .foregroundStyle(.secondary)
                                }

                                Button {
                                    store.removeDraftAttachment(attachment.id)
                                } label: {
                                    Image(systemName: "xmark.circle.fill")
                                        .font(KikoTypography.caption)
                                        .foregroundStyle(.secondary)
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(
                                    localizer.t(.composerRemoveAttachmentAria, ["name": attachment.fileName])
                                )
                            }
                            .padding(.horizontal, KikoMetrics.Spacing.lg)
                            .padding(.vertical, 5)
                            .kikoCard(fill: KikoColors.subtleSurface, radius: KikoMetrics.Radius.md)
                        }
                    }
                }
            }

            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.sm) {
                RichChatTextView(
                    text: $store.draftText,
                    calculatedHeight: $composerHeight,
                    placeholder: localizer.t(.composerPlaceholder, ["name": employee.name]),
                    minHeight: KikoMetrics.Layout.composerMinHeight,
                    maxHeight: KikoMetrics.Layout.composerMaxHeight,
                    isEditable: employee.availability != .disabled,
                    focusTick: store.composerFocusTick,
                    onSubmit: {
                        store.sendCurrentDraft()
                    },
                    onFilesReceived: { urls in
                        store.addDraftFiles(urls)
                    }
                )
                .frame(height: composerHeight)
                .accessibilityIdentifier("chat.richComposer")

                HStack(spacing: KikoMetrics.Spacing.lg) {
                    Button {
                        presentAttachmentPicker()
                    } label: {
                        Label(localizer.t(.composerAttachButton), systemImage: "paperclip")
                            .font(KikoTypography.captionMedium)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .fixedSize()
                    .accessibilityIdentifier("chat.attachButton")

                    Text(localizer.t(.composerHint))
                        .font(KikoTypography.micro)
                        .foregroundStyle(.tertiary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .layoutPriority(-1)

                    Spacer(minLength: KikoMetrics.Spacing.xs)

                    if store.isStreamingTurn {
                        Button(role: .destructive) {
                            store.stopActiveTurn()
                        } label: {
                            Label(localizer.t(.composerStopButton), systemImage: "stop.fill")
                                .font(KikoTypography.captionStrong)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(KikoColors.statusDanger)
                        .controlSize(.small)
                        .fixedSize()
                        .accessibilityIdentifier("chat.stopButton")
                    } else {
                        Button {
                            store.sendCurrentDraft()
                        } label: {
                            Label(localizer.t(.composerSendButton), systemImage: "paperplane.fill")
                                .font(KikoTypography.captionStrong)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(KikoColors.brandMint)
                        .controlSize(.small)
                        .fixedSize()
                        .disabled(!store.canSendDraft)
                        .accessibilityIdentifier("chat.sendButton")
                    }
                }
            }
            .padding(KikoMetrics.Spacing.lg)
            .kikoCard(radius: KikoMetrics.Radius.xl)
        }
        .padding(.horizontal, KikoMetrics.Spacing.gutter)
        .padding(.vertical, KikoMetrics.Spacing.xl)
        .background(KikoColors.canvasBackground)
    }

    private func presentAttachmentPicker() {
        let panel = NSOpenPanel()
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = true
        panel.prompt = localizer.t(.composerAttachPanelPrompt)
        if panel.runModal() == .OK {
            store.addDraftFiles(panel.urls)
        }
    }

    // MARK: - Other Sections & Empty States

    private var emptySelectionState: some View {
        VStack(spacing: KikoMetrics.Spacing.lg) {
            Image(systemName: "bubble.left.and.bubble.right")
                .font(.system(size: 32))
                .foregroundStyle(.tertiary)
            Text(localizer.t(.chatNoSelectionTitle))
                .font(KikoTypography.sectionTitle)
            Text(localizer.t(.chatNoSelectionBody))
                .font(KikoTypography.subheadline)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 360)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var employeesDirectoryContent: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xs) {
                    Text(localizer.t(.directoryEmployeesTitle))
                        .font(KikoTypography.pageTitle)
                    Text(localizer.t(.directoryEmployeesSubtitle))
                        .font(KikoTypography.control)
                        .foregroundStyle(.secondary)
                }

                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 260, maximum: 360), spacing: KikoMetrics.Spacing.xxl)],
                    spacing: KikoMetrics.Spacing.xxl
                ) {
                    ForEach(store.employees) { employee in
                        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xl) {
                            HStack(spacing: KikoMetrics.Spacing.xl) {
                                EmployeeAvatarBadge(employee: employee, size: 42)
                                VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                                    Text(employee.name)
                                        .font(KikoTypography.headerTitle)
                                    Text(employee.roleTitle)
                                        .font(KikoTypography.caption)
                                        .foregroundStyle(.secondary)
                                }
                                Spacer()
                            }

                            Text(employee.summary)
                                .font(KikoTypography.subheadline)
                                .foregroundStyle(.secondary)
                                .lineLimit(2)

                            HStack(spacing: KikoMetrics.Spacing.sm) {
                                ForEach(employee.capabilityTags, id: \.self) { tag in
                                    KikoTagCapsule(tag)
                                }
                            }

                            HStack {
                                Text(
                                    localizer.t(
                                        .employeeEngineModelMeta,
                                        ["engine": employee.engine.displayLabel, "model": employee.modelName]
                                    )
                                )
                                .font(KikoTypography.codeMeta)
                                .foregroundStyle(.tertiary)

                                Spacer()

                                Button(localizer.t(.directoryOpenDirectChat)) {
                                    store.openOrStartConversation(with: employee.id)
                                }
                                .buttonStyle(.borderedProminent)
                                .tint(KikoColors.brandMint)
                                .controlSize(.small)
                            }
                        }
                        .padding(KikoMetrics.Spacing.section)
                        .kikoCard(radius: KikoMetrics.Radius.xl)
                    }
                }
            }
            .padding(KikoMetrics.Spacing.page)
        }
    }

    private func milestoneSectionPlaceholder(for section: WorkbenchSection) -> some View {
        VStack(spacing: KikoMetrics.Spacing.xxl) {
            Image(systemName: "sparkles.rectangle.stack")
                .font(.system(size: 32))
                .foregroundStyle(KikoColors.brandMint)

            Text(
                localizer.t(
                    .sectionPlaceholderTitle,
                    ["section": localizer.sectionTitle(section)]
                )
            )
            .font(KikoTypography.sectionTitle)

            Text(localizer.t(.sectionPlaceholderBody))
                .font(KikoTypography.control)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 420)

            Button(localizer.t(.sectionBackToChat)) {
                store.selectedSection = .chat
            }
            .buttonStyle(.borderedProminent)
            .tint(KikoColors.brandMint)
        }
        .padding(KikoMetrics.Spacing.hero)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

// MARK: - Settled & Live-Streaming Message Cards (Concrete VStack Roots for LazyVStack Efficiency)

private struct MessageCardView: View {
    let message: ChatMessage
    let localizer: KikoLocalizer
    let onSelectTask: (String) -> Void

    var body: some View {
        MessageBubbleLayout(
            isUser: message.role == .user,
            senderName: message.senderName,
            createdAt: message.createdAt,
            deliveryState: message.deliveryState,
            thinkingSummary: message.thinkingSummary,
            content: message.content,
            attachments: message.attachments,
            linkedTaskID: message.linkedTaskID,
            linkedTaskTitle: message.linkedTaskTitle,
            localizer: localizer,
            onSelectTask: onSelectTask
        )
    }
}

private struct StreamingMessageCardView: View {
    var turn: StreamingTurnBuffer
    let localizer: KikoLocalizer
    let onSelectTask: (String) -> Void

    var body: some View {
        MessageBubbleLayout(
            isUser: false,
            senderName: turn.senderName,
            createdAt: turn.createdAt,
            deliveryState: turn.deliveryState,
            thinkingSummary: turn.thinkingSummary,
            content: turn.content,
            attachments: [],
            linkedTaskID: turn.linkedTaskID,
            linkedTaskTitle: turn.linkedTaskTitle,
            localizer: localizer,
            onSelectTask: onSelectTask
        )
    }
}

private struct MessageBubbleLayout: View {
    let isUser: Bool
    let senderName: String
    let createdAt: Date
    let deliveryState: MessageDeliveryState
    let thinkingSummary: String?
    let content: String
    let attachments: [DraftAttachment]
    let linkedTaskID: String?
    let linkedTaskTitle: String?
    let localizer: KikoLocalizer
    let onSelectTask: (String) -> Void

    @State private var isThinkingExpanded: Bool = false

    var body: some View {
        VStack(alignment: isUser ? .trailing : .leading, spacing: KikoMetrics.Spacing.sm) {
            HStack(spacing: KikoMetrics.Spacing.md) {
                Text(isUser ? localizer.t(.messageSenderYou) : senderName)
                    .font(KikoTypography.captionStrong)
                    .foregroundStyle(.secondary)

                Text(localizer.formatTime(createdAt))
                    .font(KikoTypography.micro)
                    .foregroundStyle(.tertiary)

                if deliveryState == .streaming {
                    Label(localizer.t(.messageStreamingBadge), systemImage: "waveform")
                        .font(KikoTypography.microMedium)
                        .foregroundStyle(KikoColors.brandMint)
                } else if deliveryState == .interrupted {
                    Label(localizer.t(.messageInterruptedBadge), systemImage: "stop.circle")
                        .font(KikoTypography.microMedium)
                        .foregroundStyle(KikoColors.statusWarning)
                }
            }

            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.lg) {
                if let thinking = thinkingSummary, !thinking.isEmpty {
                    DisclosureGroup(isExpanded: $isThinkingExpanded) {
                        Text(verbatim: thinking)
                            .font(KikoTypography.caption)
                            .foregroundStyle(.secondary)
                            .padding(.top, KikoMetrics.Spacing.xs)
                    } label: {
                        Label(localizer.t(.messageThinkingBadge), systemImage: "brain")
                            .font(KikoTypography.captionMedium)
                            .foregroundStyle(.secondary)
                    }
                    .padding(KikoMetrics.Spacing.md)
                    .background(
                        RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous)
                            .fill(KikoColors.subtleSurface)
                    )
                }

                if !attachments.isEmpty {
                    HStack(spacing: KikoMetrics.Spacing.sm) {
                        ForEach(attachments) { attachment in
                            Label(attachment.fileName, systemImage: attachment.isImage ? "photo" : "doc")
                                .font(KikoTypography.footnoteMedium)
                                .padding(.horizontal, KikoMetrics.Spacing.md)
                                .padding(.vertical, KikoMetrics.Spacing.xs)
                                .background(
                                    RoundedRectangle(cornerRadius: KikoMetrics.Radius.sm, style: .continuous)
                                        .fill(KikoColors.surfaceCard.opacity(0.75))
                                )
                        }
                    }
                }

                if !content.isEmpty {
                    KikoMarkdownView(source: content, localizer: localizer)
                }

                if let taskID = linkedTaskID,
                   let taskTitle = linkedTaskTitle {
                    HStack(spacing: KikoMetrics.Spacing.lg) {
                        Image(systemName: "bolt.horizontal.circle.fill")
                            .font(.system(size: 15))
                            .foregroundStyle(KikoColors.brandMint)

                        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                            Text(localizer.t(.messageSubSessionStarted))
                                .font(KikoTypography.microMedium)
                                .foregroundStyle(KikoColors.brandMint)
                            Text(taskTitle)
                                .font(KikoTypography.subheadlineMedium)
                                .lineLimit(1)
                        }

                        Spacer(minLength: KikoMetrics.Spacing.md)

                        Button(localizer.t(.messageOpenTaskInspector)) {
                            onSelectTask(taskID)
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                    }
                    .padding(KikoMetrics.Spacing.lg)
                    .kikoCard(fill: KikoColors.subtleSurface, radius: KikoMetrics.Radius.subCard)
                }
            }
            .padding(13)
            .kikoCard(
                fill: isUser ? KikoColors.userBubbleBackground : KikoColors.surfaceCard,
                radius: KikoMetrics.Radius.xl
            )
            .frame(maxWidth: KikoMetrics.Layout.messageMaxWidth, alignment: isUser ? .trailing : .leading)
        }
        .frame(maxWidth: .infinity, alignment: isUser ? .trailing : .leading)
    }
}
