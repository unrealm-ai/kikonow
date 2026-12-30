import KikoDomain
import SwiftUI

struct SidebarNavigationColumn: View {
    @Bindable var store: WorkbenchStore
    var localizer: KikoLocalizer
    @FocusState private var isSearchFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xl) {
            workspaceHeaderMenu

            primaryNavigationGrid

            if store.selectedSection == .chat {
                conversationsSection
            } else {
                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, KikoMetrics.Spacing.xl)
        .padding(.vertical, KikoMetrics.Spacing.lg)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(KikoColors.subtleSurface)
    }

    // MARK: - Workspace Switcher

    private var workspaceHeaderMenu: some View {
        Menu {
            ForEach(store.workspaces) { workspace in
                Button {
                    store.selectWorkspace(workspace.id)
                } label: {
                    HStack {
                        Text(workspace.name)
                        if workspace.id == store.selectedWorkspaceID {
                            Image(systemName: "checkmark")
                        }
                    }
                }
            }
        } label: {
            HStack(spacing: KikoMetrics.Spacing.lg) {
                ZStack {
                    RoundedRectangle(cornerRadius: KikoMetrics.Radius.md, style: .continuous)
                        .frame(width: 32, height: 32)
                        .hidden()
                    KikoBrandMarkView()
                        .frame(width: 22, height: 19)
                }
                .frame(width: 32, height: 32)
                .kikoCard(fill: KikoColors.subtleSurface, radius: KikoMetrics.Radius.md)

                VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                    Text(store.currentWorkspace?.name ?? localizer.t(.appTitle))
                        .font(KikoTypography.controlStrong)
                        .foregroundStyle(.primary)
                        .lineLimit(1)

                    if let workspace = store.currentWorkspace {
                        HStack(spacing: KikoMetrics.Spacing.sm) {
                            Text(localizer.roleTitle(workspace.role))
                                .font(KikoTypography.micro)
                                .foregroundStyle(.secondary)

                            if workspace.pendingApprovalCount > 0 {
                                Text(
                                    localizer.plural(
                                        .pluralWorkspacePendingBadge,
                                        count: workspace.pendingApprovalCount
                                    )
                                )
                                .font(KikoTypography.nanoMedium)
                                .foregroundStyle(KikoColors.statusWarning)
                            }
                        }
                    }
                }

                Spacer(minLength: KikoMetrics.Spacing.xs)

                Image(systemName: "chevron.up.chevron.down")
                    .font(KikoTypography.nanoStrong)
                    .foregroundStyle(.secondary)
            }
            .padding(KikoMetrics.Spacing.md)
            .kikoCard(radius: KikoMetrics.Radius.lg)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(localizer.t(.workspaceSwitchLabel))
        .accessibilityIdentifier("sidebar.workspaceSwitcher")
    }

    // MARK: - Primary Workbench Sections

    private var primaryNavigationGrid: some View {
        VStack(alignment: .leading, spacing: 3) {
            ForEach(WorkbenchSection.allCases) { section in
                let isSelected = (store.selectedSection == section)
                Button {
                    store.selectedSection = section
                } label: {
                    HStack(spacing: 9) {
                        Image(systemName: iconName(for: section))
                            .font(isSelected ? KikoTypography.controlStrong : KikoTypography.control)
                            .foregroundStyle(isSelected ? KikoColors.brandMint : .secondary)
                            .frame(width: 18)

                        Text(localizer.sectionTitle(section))
                            .font(isSelected ? KikoTypography.controlStrong : KikoTypography.control)
                            .foregroundStyle(.primary)

                        Spacer(minLength: KikoMetrics.Spacing.xs)

                        if section == .tasks,
                           let pending = store.currentWorkspace?.pendingApprovalCount,
                           pending > 0 {
                            Text(localizer.formatNumber(pending))
                                .font(KikoTypography.nanoStrong)
                                .foregroundStyle(KikoColors.statusWarning)
                                .padding(.horizontal, KikoMetrics.Spacing.sm)
                                .padding(.vertical, 1.5)
                                .background(Capsule().fill(KikoColors.statusWarningSoft))
                        }
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, KikoMetrics.Spacing.sm)
                }
                .buttonStyle(KikoRowButtonStyle(isSelected: isSelected, radius: KikoMetrics.Radius.md))
                .accessibilityIdentifier("sidebar.nav.\(section.rawValue)")
            }
        }
    }

    // MARK: - Active Conversations List

    private var conversationsSection: some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.md) {
            HStack {
                Text(localizer.t(.sidebarConversationsHeader))
                    .font(KikoTypography.footnoteStrong)
                    .foregroundStyle(.secondary)

                Spacer()

                Button {
                    store.isNewChatPopoverPresented = true
                } label: {
                    Label(localizer.t(.toolbarNewChat), systemImage: "plus")
                        .font(KikoTypography.footnoteMedium)
                }
                .buttonStyle(.borderless)
                .tint(KikoColors.brandMint)
                .popover(isPresented: $store.isNewChatPopoverPresented, arrowEdge: .bottom) {
                    newChatPopoverContent
                }
                .accessibilityIdentifier("sidebar.newChatButton")
            }
            .padding(.top, KikoMetrics.Spacing.xs)

            HStack(spacing: KikoMetrics.Spacing.sm) {
                Image(systemName: "magnifyingglass")
                    .font(KikoTypography.caption)
                    .foregroundStyle(.secondary)

                TextField(localizer.t(.sidebarSearchPlaceholder), text: $store.searchQuery)
                    .textFieldStyle(.plain)
                    .font(KikoTypography.subheadline)
                    .focused($isSearchFocused)

                if !store.searchQuery.isEmpty {
                    Button {
                        store.searchQuery = ""
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(KikoTypography.caption)
                            .foregroundStyle(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, KikoMetrics.Spacing.md)
            .padding(.vertical, KikoMetrics.Spacing.sm)
            .kikoCard(radius: KikoMetrics.Radius.md)
            .onChange(of: store.searchFocusTick) { _, _ in
                isSearchFocused = true
            }

            ScrollView {
                LazyVStack(alignment: .leading, spacing: 5) {
                    let list = store.filteredConversations
                    if list.isEmpty {
                        emptyConversationsNotice
                    } else {
                        ForEach(list) { summary in
                            conversationRow(summary)
                        }
                    }
                }
                .padding(.vertical, KikoMetrics.Spacing.xxs)
            }
        }
    }

    private func conversationRow(_ summary: ConversationSummary) -> some View {
        let isSelected = (store.selectedConversationID == summary.id)
        return Button {
            store.selectConversation(summary.id)
        } label: {
            HStack(alignment: .top, spacing: KikoMetrics.Spacing.lg) {
                EmployeeAvatarBadge(employee: summary.employee, size: 34)

                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: KikoMetrics.Spacing.sm) {
                        Text(summary.employee.name)
                            .font(KikoTypography.controlStrong)
                            .foregroundStyle(.primary)
                            .lineLimit(1)

                        Spacer(minLength: KikoMetrics.Spacing.xs)

                        Text(localizer.formatTime(summary.updatedAt))
                            .font(KikoTypography.nano)
                            .foregroundStyle(.tertiary)
                    }

                    Text(summary.employee.roleTitle)
                        .font(KikoTypography.micro)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)

                    Text(summary.lastMessagePreview)
                        .font(KikoTypography.footnote)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)

                    if summary.runningTaskCount > 0 || summary.pendingConfirmationCount > 0 {
                        HStack(spacing: KikoMetrics.Spacing.sm) {
                            if summary.runningTaskCount > 0 {
                                Label(
                                    localizer.plural(
                                        .pluralSidebarRunningTasksCount,
                                        count: summary.runningTaskCount
                                    ),
                                    systemImage: "bolt.horizontal.fill"
                                )
                                .font(KikoTypography.nanoMedium)
                                .foregroundStyle(KikoColors.statusInfo)
                            }
                            if summary.pendingConfirmationCount > 0 {
                                Label(
                                    localizer.t(.sidebarPendingConfirmTag),
                                    systemImage: "hand.raised.fill"
                                )
                                .font(KikoTypography.nanoMedium)
                                .foregroundStyle(KikoColors.statusWarning)
                            }
                        }
                        .padding(.top, KikoMetrics.Spacing.xxs)
                    }
                }
            }
            .padding(KikoMetrics.Spacing.md)
        }
        .buttonStyle(KikoSelectableCardButtonStyle(isSelected: isSelected, radius: KikoMetrics.Radius.lg))
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("sidebar.conversation.\(summary.id)")
    }

    private var emptyConversationsNotice: some View {
        let trimmed = store.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        let label = trimmed.isEmpty
            ? localizer.t(.sidebarEmptyConversations)
            : localizer.t(.sidebarEmptySearch, ["query": trimmed])
        return Text(label)
            .font(KikoTypography.caption)
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity, alignment: .center)
            .padding(.vertical, KikoMetrics.Spacing.page)
    }

    private var newChatPopoverContent: some View {
        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.lg) {
            VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                Text(localizer.t(.sidebarNewChatTitle))
                    .font(KikoTypography.cardTitle)
                Text(localizer.t(.sidebarNewChatSubtitle))
                    .font(KikoTypography.footnote)
                    .foregroundStyle(.secondary)
            }

            ForEach(store.employees) { employee in
                Button {
                    store.openOrStartConversation(with: employee.id)
                } label: {
                    HStack(spacing: KikoMetrics.Spacing.lg) {
                        EmployeeAvatarBadge(employee: employee, size: 30)
                        VStack(alignment: .leading, spacing: KikoMetrics.Spacing.xxs) {
                            Text(employee.name)
                                .font(KikoTypography.controlMedium)
                                .foregroundStyle(.primary)
                            Text(employee.roleTitle)
                                .font(KikoTypography.micro)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                        Spacer(minLength: KikoMetrics.Spacing.md)
                        Text(localizer.t(.sidebarStartCollaboration))
                            .font(KikoTypography.footnoteMedium)
                            .foregroundStyle(KikoColors.brandMint)
                    }
                    .padding(KikoMetrics.Spacing.sm)
                }
                .buttonStyle(
                    KikoSelectableCardButtonStyle(
                        radius: KikoMetrics.Radius.md,
                        idleFill: KikoColors.subtleSurface,
                        showIdleBorder: true
                    )
                )
            }
        }
        .padding(KikoMetrics.Spacing.xxl)
        .frame(width: 310)
    }

    private func iconName(for section: WorkbenchSection) -> String {
        switch section {
        case .chat:
            return "bubble.left.and.bubble.right"
        case .employees:
            return "person.2"
        case .tasks:
            return "checklist"
        case .templates:
            return "square.grid.2x2"
        case .resources:
            return "shippingbox"
        case .settings:
            return "gearshape"
        }
    }
}

struct EmployeeAvatarBadge: View {
    let employee: AIEmployee
    var size: CGFloat = 34

    var body: some View {
        ZStack(alignment: .bottomTrailing) {
            Circle()
                .fill(KikoColors.avatarGradient(for: employee.avatarTone))
                .frame(width: size, height: size)
                .overlay {
                    Text(employee.initials)
                        .font(KikoTypography.avatarInitials(for: size))
                        .foregroundStyle(.white)
                }

            Circle()
                .fill(availabilityDotColor)
                .frame(width: max(8, size * 0.26), height: max(8, size * 0.26))
                .overlay(
                    Circle()
                        .strokeBorder(KikoColors.surfaceCard, lineWidth: KikoMetrics.Border.avatarRing)
                )
        }
        .accessibilityHidden(true)
    }

    private var availabilityDotColor: Color {
        switch employee.availability {
        case .active:
            return KikoColors.statusSuccess
        case .busy:
            return KikoColors.statusInfo
        case .disabled:
            return .secondary
        }
    }
}
