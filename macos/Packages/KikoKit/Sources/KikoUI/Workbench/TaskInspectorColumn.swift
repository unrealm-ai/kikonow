import KikoDomain
import SwiftUI

struct TaskInspectorColumn: View {
    @Bindable var store: WorkbenchStore
    var localizer: KikoLocalizer
    @State private var expandedArtifactIDs: Set<String> = []

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            inspectorHeader

            if let task = store.selectedTask {
                ScrollView {
                    VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxl) {
                        taskSummaryCard(task)

                        if let prompt = task.pendingConfirmation {
                            confirmationCard(task: task, prompt: prompt)
                        }

                        inspectorTabBar(artifactCount: task.artifacts.count)

                        switch store.inspectorTab {
                        case .steps:
                            stepsList(task.steps)
                        case .activity:
                            liveActivityTimeline(task.liveEvents)
                        case .artifacts:
                            publishedArtifactsList(task.artifacts)
                        }
                    }
                    .padding(KikoMetrics.Spacing.xxl)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            } else {
                emptyInspectorView
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(KikoColors.subtleSurface)
    }

    // MARK: - Header & Task Switcher

    private var inspectorHeader: some View {
        HStack {
            Text(localizer.t(.inspectorTitle))
                .font(KikoTypography.cardTitle)

            Spacer()

            if store.activeTasks.count > 1 {
                Menu {
                    ForEach(store.activeTasks) { task in
                        Button {
                            store.selectedTaskID = task.id
                        } label: {
                            HStack {
                                Text(task.title)
                                if task.id == store.selectedTask?.id {
                                    Image(systemName: "checkmark")
                                }
                            }
                        }
                    }
                } label: {
                    Label(localizer.t(.inspectorSwitchTask), systemImage: "rectangle.stack")
                        .font(KikoTypography.footnoteMedium)
                }
                .menuStyle(.borderlessButton)
                .fixedSize()
            }
        }
        .padding(.horizontal, KikoMetrics.Spacing.xxl)
        .padding(.vertical, KikoMetrics.Spacing.xl)
        .kikoHeaderBar()
    }

    private func taskSummaryCard(_ task: SessionTask) -> some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
            HStack(spacing: KikoMetrics.Spacing.sm) {
                KikoStatusPill(
                    title: localizer.phaseTitle(task.phase),
                    systemImage: KikoTheme.phaseSystemImage(for: task.phase),
                    tone: KikoTheme.semanticTone(for: task.phase)
                )

                Spacer()

                Text(localizer.formatTime(task.updatedAt))
                    .font(KikoTypography.micro)
                    .foregroundStyle(.tertiary)
            }

            Text(task.title)
                .font(KikoTypography.cardTitle)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(KikoMetrics.Spacing.xl)
        .kikoCard(radius: KikoMetrics.Radius.lg)
    }

    // MARK: - Human Confirmation Card

    private func confirmationCard(task: SessionTask, prompt: PendingConfirmationPrompt) -> some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.lg) {
            Label(localizer.t(.confirmationCardTitle), systemImage: "hand.raised.fill")
                .font(KikoTypography.captionStrong)
                .foregroundStyle(KikoColors.statusWarning)

            Text(prompt.question)
                .font(KikoTypography.controlMedium)
                .fixedSize(horizontal: false, vertical: true)

            if !prompt.contextNote.isEmpty {
                Text(prompt.contextNote)
                    .font(KikoTypography.footnote)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }

            HStack(spacing: KikoMetrics.Spacing.md) {
                Button {
                    store.respondToConfirmation(
                        taskID: task.id,
                        confirmationID: prompt.id,
                        approved: true
                    )
                } label: {
                    Text(localizer.t(.confirmationApproveButton))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .tint(KikoColors.brandMint)
                .controlSize(.small)
                .accessibilityIdentifier("inspector.confirmApprove")

                Button {
                    store.respondToConfirmation(
                        taskID: task.id,
                        confirmationID: prompt.id,
                        approved: false
                    )
                } label: {
                    Text(localizer.t(.confirmationRejectButton))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .accessibilityIdentifier("inspector.confirmReject")
            }
        }
        .padding(KikoMetrics.Spacing.xl)
        .kikoCard(
            radius: KikoMetrics.Radius.lg,
            borderColor: KikoColors.statusWarningBorder
        )
    }

    private func inspectorTabBar(artifactCount: Int) -> some View {
        HStack(spacing: KikoMetrics.Spacing.xs) {
            inspectorTabButton(
                tab: .steps,
                title: localizer.t(.inspectorTabSteps)
            )
            inspectorTabButton(
                tab: .activity,
                title: localizer.t(.inspectorTabActivity)
            )
            inspectorTabButton(
                tab: .artifacts,
                title: artifactCount > 0
                    ? localizer.plural(.pluralInspectorArtifactsTab, count: artifactCount)
                    : localizer.t(.inspectorTabArtifacts)
            )
        }
        .padding(3)
        .kikoCard(radius: KikoMetrics.Radius.subCard)
        .accessibilityIdentifier("inspector.tabPicker")
    }

    private func inspectorTabButton(tab: InspectorTab, title: String) -> some View {
        let isSelected = (store.inspectorTab == tab)
        return Button {
            store.inspectorTab = tab
        } label: {
            Text(title)
                .font(isSelected ? KikoTypography.footnoteStrong : KikoTypography.footnoteMedium)
                .foregroundStyle(isSelected ? .primary : .secondary)
                .lineLimit(1)
                .minimumScaleFactor(0.82)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 5)
                .padding(.horizontal, KikoMetrics.Spacing.sm)
        }
        .buttonStyle(KikoRowButtonStyle(isSelected: isSelected, radius: KikoMetrics.Radius.sm))
    }

    // MARK: - Steps Tab

    private func stepsList(_ steps: [TaskStep]) -> some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
            ForEach(steps) { step in
                HStack(alignment: .top, spacing: KikoMetrics.Spacing.lg) {
                    stepStatusIcon(for: step.state)
                        .frame(width: 18, height: 18)

                    VStack(alignment: .leading, spacing: 3) {
                        Text(step.title)
                            .font(KikoTypography.subheadlineMedium)
                            .foregroundStyle(step.state == .pending ? .secondary : .primary)

                        if let detail = step.detail, !detail.isEmpty {
                            Text(detail)
                                .font(KikoTypography.footnote)
                                .foregroundStyle(.secondary)
                        }
                    }

                    Spacer(minLength: 0)
                }
                .padding(KikoMetrics.Spacing.lg)
                .kikoCard(radius: KikoMetrics.Radius.subCard)
            }
        }
    }

    @ViewBuilder
    private func stepStatusIcon(for state: TaskStepState) -> some View {
        switch state {
        case .completed:
            Image(systemName: "checkmark.circle.fill")
                .foregroundStyle(KikoColors.statusSuccess)
        case .running:
            ProgressView()
                .controlSize(.small)
        case .awaitingAction:
            Image(systemName: "hand.raised.circle.fill")
                .foregroundStyle(KikoColors.statusWarning)
        case .failed:
            Image(systemName: "xmark.circle.fill")
                .foregroundStyle(KikoColors.statusDanger)
        case .pending:
            Image(systemName: "circle")
                .foregroundStyle(.tertiary)
        }
    }

    // MARK: - Live Activity Tab

    @ViewBuilder
    private func liveActivityTimeline(_ events: [SubSessionEvent]) -> some View {
        if events.isEmpty {
            Text(localizer.t(.activityEmpty))
                .font(KikoTypography.subheadline)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.vertical, KikoMetrics.Spacing.page)
        } else {
            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
                ForEach(events) { event in
                    VStack(alignment: .leading, spacing: 5) {
                        HStack(spacing: KikoMetrics.Spacing.sm) {
                            Image(systemName: iconName(for: event.kind))
                                .font(KikoTypography.footnoteStrong)
                                .foregroundStyle(accentColor(for: event.kind))

                            Text(event.title)
                                .font(KikoTypography.captionStrong)

                            Spacer()

                            Text(localizer.formatTime(event.timestamp))
                                .font(KikoTypography.nano)
                                .foregroundStyle(.tertiary)
                        }

                        Text(event.detail)
                            .font(KikoTypography.footnote)
                            .foregroundStyle(.secondary)

                        if let toolName = event.toolName {
                            Text(toolName)
                                .font(KikoTypography.codeNano)
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, KikoMetrics.Spacing.sm)
                                .padding(.vertical, KikoMetrics.Spacing.xxs)
                                .background(
                                    RoundedRectangle(cornerRadius: KikoMetrics.Radius.xs, style: .continuous)
                                        .fill(KikoColors.subtleSurface)
                                )
                                .environment(\.layoutDirection, .leftToRight)
                        }
                    }
                    .padding(KikoMetrics.Spacing.lg)
                    .kikoCard(radius: KikoMetrics.Radius.subCard)
                }
            }
        }
    }

    // MARK: - Published Artifacts Tab

    @ViewBuilder
    private func publishedArtifactsList(_ artifacts: [TaskArtifact]) -> some View {
        if artifacts.isEmpty {
            Text(localizer.t(.artifactsEmpty))
                .font(KikoTypography.subheadline)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.vertical, KikoMetrics.Spacing.page)
        } else {
            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.lg) {
                ForEach(artifacts) { artifact in
                    let isExpanded = expandedArtifactIDs.contains(artifact.id)
                    VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
                        HStack(spacing: KikoMetrics.Spacing.md) {
                            Image(systemName: artifactIcon(for: artifact.kind))
                                .font(.system(size: 14))
                                .foregroundStyle(KikoColors.brandMint)

                            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                                HStack(spacing: KikoMetrics.Spacing.sm) {
                                    Text(artifact.displayName)
                                        .font(KikoTypography.subheadlineStrong)
                                        .lineLimit(1)

                                    KikoTagCapsule(
                                        artifact.versionLabel,
                                        tone: .brand,
                                        monospaced: true
                                    )
                                }

                                Text("\(artifact.relativePath) · \(localizer.formatByteCount(artifact.byteSize))")
                                    .font(KikoTypography.micro)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                            }

                            Spacer(minLength: 0)
                        }

                        if isExpanded, let excerpt = artifact.previewExcerpt {
                            Group {
                                if artifact.kind == .markdown {
                                    KikoMarkdownView(source: excerpt, localizer: localizer)
                                } else {
                                    Text(verbatim: excerpt)
                                        .font(KikoTypography.codeExcerpt)
                                        .foregroundStyle(.secondary)
                                        .textSelection(.enabled)
                                        .environment(\.layoutDirection, .leftToRight)
                                }
                            }
                            .padding(KikoMetrics.Spacing.md)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(
                                RoundedRectangle(cornerRadius: KikoMetrics.Radius.sm, style: .continuous)
                                    .fill(KikoColors.subtleSurface)
                            )
                        }

                        HStack(spacing: KikoMetrics.Spacing.md) {
                            if artifact.previewExcerpt != nil {
                                Button(
                                    isExpanded
                                        ? localizer.t(.artifactsHideExcerpt)
                                        : localizer.t(.artifactsPreviewExcerpt)
                                ) {
                                    if isExpanded {
                                        expandedArtifactIDs.remove(artifact.id)
                                    } else {
                                        expandedArtifactIDs.insert(artifact.id)
                                    }
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                            }

                            Button(localizer.t(.artifactsReferenceInChat)) {
                                store.referenceArtifactInChat(artifact)
                            }
                            .buttonStyle(.bordered)
                            .tint(KikoColors.brandMint)
                            .controlSize(.mini)
                        }
                    }
                    .padding(KikoMetrics.Spacing.lg)
                    .kikoCard(radius: KikoMetrics.Radius.subCard)
                }
            }
        }
    }

    private var emptyInspectorView: some View {
        VStack(spacing: KikoMetrics.Spacing.lg) {
            Image(systemName: "sidebar.squares.right")
                .font(.system(size: 28))
                .foregroundStyle(.tertiary)

            Text(localizer.t(.inspectorEmptyTitle))
                .font(KikoTypography.cardTitle)

            Text(localizer.t(.inspectorEmptyBody))
                .font(KikoTypography.caption)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 18)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func iconName(for kind: SubSessionEventKind) -> String {
        switch kind {
        case .turnStarted:
            return "play.circle.fill"
        case .toolActivity:
            return "wrench.and.screwdriver.fill"
        case .stepUpdated:
            return "arrow.triangle.2.circlepath.circle.fill"
        case .requiresConfirmation:
            return "hand.raised.circle.fill"
        case .publicReply:
            return "checkmark.circle.fill"
        }
    }

    private func accentColor(for kind: SubSessionEventKind) -> Color {
        switch kind {
        case .turnStarted, .toolActivity, .stepUpdated:
            return KikoColors.statusInfo
        case .requiresConfirmation:
            return KikoColors.statusWarning
        case .publicReply:
            return KikoColors.statusSuccess
        }
    }

    private func artifactIcon(for kind: ArtifactKind) -> String {
        switch kind {
        case .markdown:
            return "doc.richtext"
        case .spreadsheet:
            return "tablecells"
        case .code:
            return "chevron.left.forwardslash.chevron.right"
        case .image:
            return "photo"
        case .json:
            return "curlybraces"
        case .archive:
            return "doc.zipper"
        }
    }
}
