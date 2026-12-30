import Foundation
import KikoDomain

public actor MockWorkbenchRepository: WorkbenchRepository {
    private var account: AccountProfile
    private var workspaces: [WorkspaceSummary]
    private var employeesByWorkspace: [String: [AIEmployee]]
    private var snapshotsByConversation: [String: ConversationSnapshot]
    private var conversationOrderByWorkspace: [String: [String]]
    private var cancelledConversationIDs: Set<String> = []
    private let simulatedStepDelayNanoseconds: UInt64

    public init(simulatedStepDelayNanoseconds: UInt64 = 55_000_000) {
        self.simulatedStepDelayNanoseconds = simulatedStepDelayNanoseconds
        let seed = Self.makeSeedData()
        self.account = seed.account
        self.workspaces = seed.workspaces
        self.employeesByWorkspace = seed.employeesByWorkspace
        self.snapshotsByConversation = seed.snapshotsByConversation
        self.conversationOrderByWorkspace = seed.conversationOrderByWorkspace
    }

    public func loadBootstrap() async throws -> WorkbenchBootstrapPayload {
        try Task.checkCancellation()
        return WorkbenchBootstrapPayload(
            account: account,
            workspaces: workspaces,
            defaultWorkspaceID: workspaces.first?.id ?? "ws-kiko-hq"
        )
    }

    public func listConversations(workspaceID: String) async throws -> [ConversationSummary] {
        try Task.checkCancellation()
        let ids = conversationOrderByWorkspace[workspaceID] ?? []
        return ids.compactMap { snapshotsByConversation[$0]?.summary }
    }

    public func listEmployees(workspaceID: String) async throws -> [AIEmployee] {
        try Task.checkCancellation()
        return employeesByWorkspace[workspaceID] ?? []
    }

    public func loadConversation(workspaceID: String, conversationID: String) async throws -> ConversationSnapshot {
        try Task.checkCancellation()
        guard let snapshot = snapshotsByConversation[conversationID],
              snapshot.summary.workspaceID == workspaceID else {
            throw MockRepositoryError.conversationNotFound(conversationID)
        }
        return snapshot
    }

    public func startConversation(workspaceID: String, employeeID: String) async throws -> ConversationSnapshot {
        try Task.checkCancellation()
        if let existingID = (conversationOrderByWorkspace[workspaceID] ?? []).first(where: {
            snapshotsByConversation[$0]?.summary.employee.id == employeeID
        }), let existing = snapshotsByConversation[existingID] {
            return existing
        }

        guard let employee = (employeesByWorkspace[workspaceID] ?? []).first(where: { $0.id == employeeID }) else {
            throw MockRepositoryError.employeeNotFound(employeeID)
        }

        let convID = "conv-\(employee.id)"
        let summary = ConversationSummary(
            id: convID,
            workspaceID: workspaceID,
            employee: employee,
            lastMessagePreview: employee.roleTitle,
            updatedAt: Date()
        )
        let snapshot = ConversationSnapshot(
            summary: summary,
            messages: [],
            tasks: [],
            resumeCursor: 1
        )
        snapshotsByConversation[convID] = snapshot
        var order = conversationOrderByWorkspace[workspaceID] ?? []
        order.insert(convID, at: 0)
        conversationOrderByWorkspace[workspaceID] = order
        return snapshot
    }

    public nonisolated func sendMessage(
        workspaceID: String,
        conversationID: String,
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) -> AsyncThrowingStream<ConversationStreamEvent, Error> {
        AsyncThrowingStream { continuation in
            let producer = Task {
                do {
                    try await self.streamSimulatedTurn(
                        workspaceID: workspaceID,
                        conversationID: conversationID,
                        text: text,
                        attachments: attachments,
                        referencedArtifact: referencedArtifact,
                        continuation: continuation
                    )
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { @Sendable _ in
                producer.cancel()
            }
        }
    }

    public func stopActiveTurn(workspaceID: String, conversationID: String) async throws {
        guard let snapshot = snapshotsByConversation[conversationID],
              snapshot.summary.workspaceID == workspaceID else {
            return
        }
        cancelledConversationIDs.insert(conversationID)
    }

    public func submitConfirmation(
        workspaceID: String,
        conversationID: String,
        taskID: String,
        confirmationID: String,
        decision: ConfirmationDecision
    ) async throws -> SessionTask {
        try Task.checkCancellation()
        guard var snapshot = snapshotsByConversation[conversationID],
              snapshot.summary.workspaceID == workspaceID,
              let taskIndex = snapshot.tasks.firstIndex(where: { $0.id == taskID }) else {
            throw MockRepositoryError.taskNotFound(taskID)
        }

        var task = snapshot.tasks[taskIndex]
        guard task.pendingConfirmation?.id == confirmationID else {
            return task
        }

        let now = Date()
        task.pendingConfirmation = nil

        switch decision {
        case .approve(let note):
            task.phase = .completed
            for index in task.steps.indices where task.steps[index].state == .awaitingAction || task.steps[index].state == .pending {
                task.steps[index].state = .completed
            }
            let detailSuffix = (note?.isEmpty == false) ? " (\(note!))" : ""
            task.liveEvents.append(
                SubSessionEvent(
                    id: "evt-\(UUID().uuidString.prefix(8))",
                    kind: .publicReply,
                    title: "人工确认已通过",
                    detail: "已按确认结果完成投递归档\(detailSuffix)",
                    timestamp: now
                )
            )
        case .reject(let reason):
            task.phase = .stopped
            for index in task.steps.indices where task.steps[index].state == .awaitingAction {
                task.steps[index].state = .failed
            }
            let detailSuffix = (reason?.isEmpty == false) ? "：\(reason!)" : ""
            task.liveEvents.append(
                SubSessionEvent(
                    id: "evt-\(UUID().uuidString.prefix(8))",
                    kind: .stepUpdated,
                    title: "人工确认已退回",
                    detail: "已暂停后续外部写入\(detailSuffix)",
                    timestamp: now
                )
            )
        }

        task.updatedAt = now
        snapshot.tasks[taskIndex] = task
        snapshot.summary.pendingConfirmationCount = snapshot.tasks.filter { $0.pendingConfirmation != nil }.count
        snapshot.summary.runningTaskCount = snapshot.tasks.filter { $0.phase.isActive }.count
        snapshotsByConversation[conversationID] = snapshot
        recalculateWorkspacePendingCount(workspaceID: workspaceID)
        return task
    }

    // MARK: - Internal Streaming Simulation

    private func streamSimulatedTurn(
        workspaceID: String,
        conversationID: String,
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?,
        continuation: AsyncThrowingStream<ConversationStreamEvent, Error>.Continuation
    ) async throws {
        cancelledConversationIDs.remove(conversationID)
        guard var snapshot = snapshotsByConversation[conversationID],
              snapshot.summary.workspaceID == workspaceID else {
            throw MockRepositoryError.conversationNotFound(conversationID)
        }

        let now = Date()
        let trimmedText = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let composedText: String
        if let referencedArtifact {
            composedText = "[\(referencedArtifact.relativePath) \(referencedArtifact.versionLabel)]\n\(trimmedText)"
        } else {
            composedText = trimmedText
        }

        let userMessage = ChatMessage(
            id: "msg-u-\(UUID().uuidString.prefix(8))",
            conversationID: conversationID,
            role: .user,
            senderName: account.displayName,
            content: composedText,
            attachments: attachments,
            deliveryState: .committed,
            createdAt: now
        )
        snapshot.messages.append(userMessage)
        snapshot.summary.lastMessagePreview = composedText.isEmpty ? (attachments.first?.fileName ?? "") : composedText
        snapshot.summary.updatedAt = now
        snapshotsByConversation[conversationID] = snapshot
        continuation.yield(.userMessageAccepted(userMessage))

        let assistantMessageID = "msg-a-\(UUID().uuidString.prefix(8))"
        let taskID = "task-\(UUID().uuidString.prefix(6))"
        let taskTitle = Self.deriveTaskTitle(from: trimmedText, attachments: attachments)

        var activeTask = SessionTask(
            id: taskID,
            conversationID: conversationID,
            title: taskTitle,
            phase: .running,
            steps: [
                TaskStep(id: "\(taskID)-s1", title: "解析指令与上下文文件", detail: "读取工作区目录与近期协作记录", state: .running),
                TaskStep(id: "\(taskID)-s2", title: "在沙箱环境执行分析与核对", detail: "调用受管工作区工具生成结果", state: .pending),
                TaskStep(id: "\(taskID)-s3", title: "整理并发布结构化交付产物", detail: "写入任务空间供预览与下载", state: .pending)
            ],
            artifacts: [],
            liveEvents: [
                SubSessionEvent(
                    id: "\(taskID)-e1",
                    kind: .turnStarted,
                    title: "已启动子会话",
                    detail: "分配沙箱工作目录并载入员工能力包",
                    timestamp: Date()
                )
            ],
            updatedAt: Date()
        )

        let placeholderAssistant = ChatMessage(
            id: assistantMessageID,
            conversationID: conversationID,
            role: .assistant,
            senderName: snapshot.summary.employee.name,
            thinkingSummary: "正在核对当前工作区上下文与附件约束…",
            content: "",
            linkedTaskID: taskID,
            linkedTaskTitle: taskTitle,
            deliveryState: .streaming,
            createdAt: Date()
        )

        appendAssistantPlaceholder(placeholderAssistant, task: activeTask, to: conversationID)
        continuation.yield(.assistantMessageStarted(placeholderAssistant))
        continuation.yield(.taskUpdated(activeTask))

        try await pauseStep()
        try checkNotCancelled(conversationID: conversationID)

        let updatedThinking = "已定位目标资源，正在同步生成沙箱报告与关键结论摘要。"
        continuation.yield(.assistantThinkingUpdated(messageID: assistantMessageID, thinking: updatedThinking))

        activeTask.steps[0].state = .completed
        activeTask.steps[1].state = .running
        activeTask.liveEvents.append(
            SubSessionEvent(
                id: "\(taskID)-e2",
                kind: .toolActivity,
                title: "读取工作区文件树",
                detail: "project/reports/ 与最近 3 份变更记录已核对",
                toolName: "workspace.read_tree",
                timestamp: Date()
            )
        )
        activeTask.updatedAt = Date()
        persistTask(activeTask, in: conversationID)
        continuation.yield(.taskUpdated(activeTask))

        let replyChunks = Self.buildReplyChunks(
            employee: snapshot.summary.employee,
            userPrompt: trimmedText,
            attachments: attachments,
            referencedArtifact: referencedArtifact
        )

        for (index, chunk) in replyChunks.enumerated() {
            try await pauseStep()
            try checkNotCancelled(conversationID: conversationID)
            appendAssistantDelta(chunk, messageID: assistantMessageID, thinking: updatedThinking, in: conversationID)
            continuation.yield(.assistantContentDelta(messageID: assistantMessageID, appendedText: chunk))

            if index == replyChunks.count / 2 {
                activeTask.steps[1].state = .completed
                activeTask.steps[2].state = .running
                let generatedArtifact = TaskArtifact(
                    id: "art-\(UUID().uuidString.prefix(6))",
                    relativePath: "reports/\(taskID)-summary.md",
                    displayName: "\(taskTitle).md",
                    kind: .markdown,
                    versionLabel: "v1",
                    byteSize: 4_820,
                    previewExcerpt: "# \(taskTitle)\n\n- 执行引擎：\(snapshot.summary.employee.engine.displayLabel)\n- 状态：已完成结构化梳理并同步至任务空间。",
                    updatedAt: Date()
                )
                activeTask.artifacts.insert(generatedArtifact, at: 0)
                activeTask.liveEvents.append(
                    SubSessionEvent(
                        id: "\(taskID)-e3",
                        kind: .stepUpdated,
                        title: "已发布任务产物",
                        detail: generatedArtifact.relativePath,
                        toolName: "artifact.publish",
                        timestamp: Date()
                    )
                )
                activeTask.updatedAt = Date()
                persistTask(activeTask, in: conversationID)
                continuation.yield(.taskUpdated(activeTask))
            }
        }

        try await pauseStep()
        try checkNotCancelled(conversationID: conversationID)

        activeTask.steps[2].state = .completed
        activeTask.phase = .completed
        activeTask.liveEvents.append(
            SubSessionEvent(
                id: "\(taskID)-e4",
                kind: .publicReply,
                title: "本轮执行已完成",
                detail: "关键结论已回传主对话，产物可在右侧任务栏直接预览或引用。",
                timestamp: Date()
            )
        )
        activeTask.updatedAt = Date()
        persistTask(activeTask, in: conversationID)
        continuation.yield(.taskUpdated(activeTask))

        let nextCursor = markAssistantCompleted(messageID: assistantMessageID, in: conversationID)
        continuation.yield(.assistantTurnCompleted(messageID: assistantMessageID, resumeCursor: nextCursor))
        continuation.finish()
    }

    private func pauseStep() async throws {
        if simulatedStepDelayNanoseconds > 0 {
            try await Task.sleep(nanoseconds: simulatedStepDelayNanoseconds)
        }
        try Task.checkCancellation()
    }

    private func checkNotCancelled(conversationID: String) throws {
        try Task.checkCancellation()
        if cancelledConversationIDs.contains(conversationID) {
            markTurnInterrupted(in: conversationID)
            throw CancellationError()
        }
    }

    private func appendAssistantPlaceholder(_ message: ChatMessage, task: SessionTask, to conversationID: String) {
        guard var snapshot = snapshotsByConversation[conversationID] else { return }
        snapshot.messages.append(message)
        snapshot.tasks.insert(task, at: 0)
        snapshot.summary.runningTaskCount = snapshot.tasks.filter { $0.phase.isActive }.count
        snapshotsByConversation[conversationID] = snapshot
    }

    private func appendAssistantDelta(_ delta: String, messageID: String, thinking: String, in conversationID: String) {
        guard var snapshot = snapshotsByConversation[conversationID],
              let idx = snapshot.messages.firstIndex(where: { $0.id == messageID }) else { return }
        snapshot.messages[idx].content.append(delta)
        snapshot.messages[idx].thinkingSummary = thinking
        snapshot.summary.lastMessagePreview = snapshot.messages[idx].content
        snapshot.summary.updatedAt = Date()
        snapshotsByConversation[conversationID] = snapshot
    }

    private func persistTask(_ task: SessionTask, in conversationID: String) {
        guard var snapshot = snapshotsByConversation[conversationID] else { return }
        if let idx = snapshot.tasks.firstIndex(where: { $0.id == task.id }) {
            snapshot.tasks[idx] = task
        } else {
            snapshot.tasks.insert(task, at: 0)
        }
        snapshot.summary.runningTaskCount = snapshot.tasks.filter { $0.phase.isActive }.count
        snapshot.summary.pendingConfirmationCount = snapshot.tasks.filter { $0.pendingConfirmation != nil }.count
        snapshotsByConversation[conversationID] = snapshot
    }

    private func markAssistantCompleted(messageID: String, in conversationID: String) -> Int64 {
        guard var snapshot = snapshotsByConversation[conversationID],
              let idx = snapshot.messages.firstIndex(where: { $0.id == messageID }) else { return 1 }
        snapshot.messages[idx].deliveryState = .committed
        snapshot.resumeCursor += 1
        snapshot.summary.runningTaskCount = snapshot.tasks.filter { $0.phase.isActive }.count
        snapshotsByConversation[conversationID] = snapshot
        return snapshot.resumeCursor
    }

    private func markTurnInterrupted(in conversationID: String) {
        guard var snapshot = snapshotsByConversation[conversationID] else { return }
        if let lastIdx = snapshot.messages.lastIndex(where: { $0.deliveryState == .streaming }) {
            snapshot.messages[lastIdx].deliveryState = .interrupted
        }
        for idx in snapshot.tasks.indices where snapshot.tasks[idx].phase.isActive {
            snapshot.tasks[idx].phase = .stopped
        }
        snapshot.summary.runningTaskCount = 0
        snapshotsByConversation[conversationID] = snapshot
    }

    private func recalculateWorkspacePendingCount(workspaceID: String) {
        let convIDs = conversationOrderByWorkspace[workspaceID] ?? []
        let total = convIDs.reduce(0) { acc, id in
            acc + (snapshotsByConversation[id]?.summary.pendingConfirmationCount ?? 0)
        }
        if let idx = workspaces.firstIndex(where: { $0.id == workspaceID }) {
            workspaces[idx].pendingApprovalCount = total
        }
    }

    private static func deriveTaskTitle(from prompt: String, attachments: [DraftAttachment]) -> String {
        if !prompt.isEmpty {
            let firstLine = prompt.split(whereSeparator: \.isNewline).first.map(String.init) ?? prompt
            if firstLine.count <= 22 {
                return firstLine
            }
            return String(firstLine.prefix(22)) + "…"
        }
        if let firstAttachment = attachments.first {
            return "处理附件 \(firstAttachment.fileName)"
        }
        return "协同任务跟进"
    }

    private static func buildReplyChunks(
        employee: AIEmployee,
        userPrompt: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) -> [String] {
        var header = "收到，我已按 **\(employee.roleTitle)** 的职责启动沙箱任务并完成核对：\n\n"
        if let referencedArtifact {
            header += "- 已关联参考产物：`\(referencedArtifact.relativePath)`（\(referencedArtifact.versionLabel)）\n"
        }
        if !attachments.isEmpty {
            let names = attachments.map(\.fileName).joined(separator: "、")
            header += "- 已载入本次传入的 \(attachments.count) 份附件：`\(names)`\n"
        }
        let body = """
        - 核心需求「\(userPrompt.isEmpty ? "附件梳理" : userPrompt)」已拆解为 3 个可追踪步骤，右侧 **当前任务** 面板已实时同步执行实况。

        | 检查维度 | 当前状态 | 责任模块 |
        | :--- | :---: | :--- |
        | 协议边界 | 已就绪 | `KikoDomain` |
        | 视图渲染 | 实时流式 | `KikoUI` |

        ```swift
        let snapshot = try await repository.loadConversation(
            workspaceID: "\(employee.workspaceID)",
            conversationID: "conv-\(employee.id)"
        )
        ```
        """
        let combined = header + body
        var chunks: [String] = []
        var buffer = ""
        for char in combined {
            buffer.append(char)
            if buffer.count >= 14 {
                chunks.append(buffer)
                buffer.removeAll(keepingCapacity: true)
            }
        }
        if !buffer.isEmpty {
            chunks.append(buffer)
        }
        return chunks
    }
}

public enum MockRepositoryError: LocalizedError, Sendable {
    case conversationNotFound(String)
    case employeeNotFound(String)
    case taskNotFound(String)

    public var errorDescription: String? {
        switch self {
        case .conversationNotFound(let id):
            return "Conversation not found: \(id)"
        case .employeeNotFound(let id):
            return "AI Employee not found: \(id)"
        case .taskNotFound(let id):
            return "Session task not found: \(id)"
        }
    }
}

// MARK: - Seed Data

extension MockWorkbenchRepository {
    struct SeedBundle {
        var account: AccountProfile
        var workspaces: [WorkspaceSummary]
        var employeesByWorkspace: [String: [AIEmployee]]
        var snapshotsByConversation: [String: ConversationSnapshot]
        var conversationOrderByWorkspace: [String: [String]]
    }

    static func makeSeedData() -> SeedBundle {
        let now = Date()
        let account = AccountProfile(
            id: "usr-01",
            displayName: "林远",
            email: "linyuan@kikoteam.com",
            isPlatformAdmin: true
        )

        let workspaces = [
            WorkspaceSummary(id: "ws-kiko-hq", name: "KIKO 产品研发工作区", role: .owner, pendingApprovalCount: 1),
            WorkspaceSummary(id: "ws-growth-ops", name: "企业增长与运营中心", role: .admin, pendingApprovalCount: 0)
        ]

        let empRelease = AIEmployee(
            id: "emp-release",
            workspaceID: "ws-kiko-hq",
            name: "沈知微",
            roleTitle: "研发交付与发布管家",
            summary: "跟进多端版本验收、变更风险核查与发布清单推进。",
            engine: .codex,
            modelName: "gpt-5.4",
            availability: .active,
            avatarTone: .mint,
            capabilityTags: ["GitHub PR", "版本验收", "风险巡检"]
        )

        let empProduct = AIEmployee(
            id: "emp-product",
            workspaceID: "ws-kiko-hq",
            name: "顾言希",
            roleTitle: "产品体验与需求分析师",
            summary: "汇总用户反馈、输出竞品拆解与桌面端交互规格说明。",
            engine: .claudeCode,
            modelName: "claude-sonnet-4-6",
            availability: .active,
            avatarTone: .peach,
            capabilityTags: ["需求规格", "用户访谈", "双语文案"]
        )

        let empCustomer = AIEmployee(
            id: "emp-customer",
            workspaceID: "ws-kiko-hq",
            name: "周牧野",
            roleTitle: "大客户技术交付顾问",
            summary: "跟进私有化部署工单、跨群协同事项与 SLA 回执。",
            engine: .pi,
            modelName: "gemini-3.1-pro",
            availability: .busy,
            avatarTone: .cobalt,
            capabilityTags: ["飞书协同", "私有化排障", "客户周报"]
        )

        let empGrowth = AIEmployee(
            id: "emp-growth",
            workspaceID: "ws-growth-ops",
            name: "苏清禾",
            roleTitle: "内容增长与渠道运营专员",
            summary: "负责多渠道专题排期、案例画廊整理与转化复盘。",
            engine: .pi,
            modelName: "gpt-5.4",
            availability: .active,
            avatarTone: .amber,
            capabilityTags: ["内容排期", "渠道复盘"]
        )

        // Conversation 1: Release Manager (with an active confirmation card + published artifacts)
        let releaseTask1 = SessionTask(
            id: "task-rel-101",
            conversationID: "conv-emp-release",
            title: "macOS 客户端首期交付检查单与发布门禁",
            phase: .waitingConfirmation,
            steps: [
                TaskStep(id: "s-1", title: "扫描仓库多语言与静态检查规范", detail: "核对 AGENTS.md、frontend.md 与 i18n.md 约束", state: .completed),
                TaskStep(id: "s-2", title: "生成 macOS 客户端首期里程碑检查单", detail: "已写入 release/macos-m1-checklist.md", state: .completed),
                TaskStep(id: "s-3", title: "同步检查单到团队飞书发布群", detail: "等待负责人确认投递范围", state: .awaitingAction)
            ],
            artifacts: [
                TaskArtifact(
                    id: "art-rel-1",
                    relativePath: "release/macos-m1-checklist.md",
                    displayName: "macos-m1-checklist.md",
                    kind: .markdown,
                    versionLabel: "v2",
                    byteSize: 6_412,
                    previewExcerpt: """
                    # macOS 客户端 M1 交付清单
                    - 最低系统基线：macOS 15.0 (Sequoia)
                    - 三栏主工作台：侧栏导航、流式会话、右侧任务与文件面板
                    - 双语词典对齐：zh-CN / en-US 零硬编码与禁用箭头守卫
                    """,
                    updatedAt: now.addingTimeInterval(-420)
                ),
                TaskArtifact(
                    id: "art-rel-2",
                    relativePath: "release/module-boundaries.json",
                    displayName: "module-boundaries.json",
                    kind: .json,
                    versionLabel: "v1",
                    byteSize: 2_180,
                    previewExcerpt: """
                    {
                      "packages": ["KikoDomain", "KikoMock", "KikoUI"],
                      "minimumOS": "15.0"
                    }
                    """,
                    updatedAt: now.addingTimeInterval(-540)
                )
            ],
            liveEvents: [
                SubSessionEvent(
                    id: "ev-1",
                    kind: .turnStarted,
                    title: "已启动子会话",
                    detail: "分配云端沙箱环境，加载仓库发布规则",
                    timestamp: now.addingTimeInterval(-600)
                ),
                SubSessionEvent(
                    id: "ev-2",
                    kind: .toolActivity,
                    title: "核对多语言与视觉门禁",
                    detail: "确认双语同步要求与禁用装饰箭头规则",
                    toolName: "repo.inspect_rules",
                    timestamp: now.addingTimeInterval(-510)
                ),
                SubSessionEvent(
                    id: "ev-3",
                    kind: .stepUpdated,
                    title: "已发布里程碑检查单 v2",
                    detail: "release/macos-m1-checklist.md",
                    toolName: "artifact.publish",
                    timestamp: now.addingTimeInterval(-420)
                ),
                SubSessionEvent(
                    id: "ev-4",
                    kind: .requiresConfirmation,
                    title: "等待人工确认",
                    detail: "向「客户端研发协同群」推送 M1 检查单前需你拍板确认",
                    timestamp: now.addingTimeInterval(-300)
                )
            ],
            pendingConfirmation: PendingConfirmationPrompt(
                id: "cfm-rel-01",
                question: "是否将《macOS 客户端 M1 交付清单 v2》同步至飞书「客户端研发协同群」并创建跟进事项？",
                contextNote: "确认后仅推送脱敏摘要与仓库相对路径，不包含内部测试密钥。"
            ),
            updatedAt: now.addingTimeInterval(-300)
        )

        let convReleaseMessages: [ChatMessage] = [
            ChatMessage(
                id: "m-rel-1",
                conversationID: "conv-emp-release",
                role: .user,
                senderName: account.displayName,
                content: "帮我整理一份 macOS 原生客户端首期（三栏工作台 + AppKit 输入框）的交付检查单，确认好后准备发到研发群。",
                createdAt: now.addingTimeInterval(-650)
            ),
            ChatMessage(
                id: "m-rel-2",
                conversationID: "conv-emp-release",
                role: .assistant,
                senderName: empRelease.name,
                thinkingSummary: "已读取仓库前端规范、多语言门禁与 Swift 模块边界，提取首期必验项并准备群通知草稿。",
                content: """
                ### macOS 客户端 M1 交付清单（v2）

                我已在沙箱内完成交付项核对，核心验收状态如下：

                | 验收模块 | 关键门禁 | 状态 |
                | :--- | :--- | :---: |
                | `KikoDomain` | 纯值类型 `Sendable` 与协议隔离 | 已通过 |
                | `KikoUI` | 三栏自适应、5 语种与 RTL 镜像 | 已通过 |
                | `AppKitBridge` | `hasMarkedText()` 中文候选词防误发 | 已通过 |

                ```sh
                make -C macos check
                ```

                > 右侧 **当前任务** 有一项待你拍板的外发确认：确认后我将把清单摘要同步至飞书研发协同群。在任务等待期间，我们仍可继续对话。
                """,
                linkedTaskID: releaseTask1.id,
                linkedTaskTitle: releaseTask1.title,
                deliveryState: .committed,
                createdAt: now.addingTimeInterval(-300)
            )
        ]

        let convReleaseSnapshot = ConversationSnapshot(
            summary: ConversationSummary(
                id: "conv-emp-release",
                workspaceID: "ws-kiko-hq",
                employee: empRelease,
                lastMessagePreview: "右侧当前任务有一项待你拍板的外发确认，确认后同步至研发协同群。",
                updatedAt: now.addingTimeInterval(-300),
                runningTaskCount: 0,
                pendingConfirmationCount: 1
            ),
            messages: convReleaseMessages,
            tasks: [releaseTask1],
            resumeCursor: 12
        )

        // Conversation 2: Product Analyst
        let productTask = SessionTask(
            id: "task-prd-204",
            conversationID: "conv-emp-product",
            title: "梳理桌面端快捷键与三栏自适应交互",
            phase: .completed,
            steps: [
                TaskStep(id: "p-1", title: "对比 Web 工作台与 macOS 原生导航习惯", state: .completed),
                TaskStep(id: "p-2", title: "输出快捷键映射与右侧面板宽度建议", state: .completed)
            ],
            artifacts: [
                TaskArtifact(
                    id: "art-prd-1",
                    relativePath: "specs/macos-shortcuts.md",
                    displayName: "macos-shortcuts.md",
                    kind: .markdown,
                    versionLabel: "v1",
                    byteSize: 3_290,
                    previewExcerpt: "# macOS 桌面快捷键建议\n- Cmd + K：快速聚焦会话搜索\n- Cmd + Shift + I：展开或收起右侧任务栏",
                    updatedAt: now.addingTimeInterval(-3_600)
                )
            ],
            liveEvents: [
                SubSessionEvent(
                    id: "pev-1",
                    kind: .publicReply,
                    title: "交互规格已归档",
                    detail: "specs/macos-shortcuts.md 已就绪",
                    timestamp: now.addingTimeInterval(-3_600)
                )
            ],
            updatedAt: now.addingTimeInterval(-3_600)
        )

        let convProductSnapshot = ConversationSnapshot(
            summary: ConversationSummary(
                id: "conv-emp-product",
                workspaceID: "ws-kiko-hq",
                employee: empProduct,
                lastMessagePreview: "已输出桌面端快捷键建议与三栏自适应断点表。",
                updatedAt: now.addingTimeInterval(-3_600),
                runningTaskCount: 0,
                pendingConfirmationCount: 0
            ),
            messages: [
                ChatMessage(
                    id: "m-prd-1",
                    conversationID: "conv-emp-product",
                    role: .user,
                    senderName: account.displayName,
                    content: "把 Mac 客户端首期的核心键盘快捷键与右侧任务栏宽度建议列一份简表。",
                    createdAt: now.addingTimeInterval(-3_900)
                ),
                ChatMessage(
                    id: "m-prd-2",
                    conversationID: "conv-emp-product",
                    role: .assistant,
                    senderName: empProduct.name,
                    content: "已经整理好放进 `specs/macos-shortcuts.md`：主对话保持 `Enter` 发送、`Shift + Enter` 换行，右侧任务与产物面板理想宽度建议 `330pt`（支持工具栏一键折叠）。",
                    linkedTaskID: productTask.id,
                    linkedTaskTitle: productTask.title,
                    createdAt: now.addingTimeInterval(-3_600)
                )
            ],
            tasks: [productTask],
            resumeCursor: 6
        )

        // Workspace 2 Conversation: Growth Ops
        let convGrowthSnapshot = ConversationSnapshot(
            summary: ConversationSummary(
                id: "conv-emp-growth",
                workspaceID: "ws-growth-ops",
                employee: empGrowth,
                lastMessagePreview: "随时可以开始本周案例画廊与多渠道排期复盘。",
                updatedAt: now.addingTimeInterval(-7_200)
            ),
            messages: [],
            tasks: [],
            resumeCursor: 1
        )

        return SeedBundle(
            account: account,
            workspaces: workspaces,
            employeesByWorkspace: [
                "ws-kiko-hq": [empRelease, empProduct, empCustomer],
                "ws-growth-ops": [empGrowth]
            ],
            snapshotsByConversation: [
                "conv-emp-release": convReleaseSnapshot,
                "conv-emp-product": convProductSnapshot,
                "conv-emp-growth": convGrowthSnapshot
            ],
            conversationOrderByWorkspace: [
                "ws-kiko-hq": ["conv-emp-release", "conv-emp-product"],
                "ws-growth-ops": ["conv-emp-growth"]
            ]
        )
    }
}
