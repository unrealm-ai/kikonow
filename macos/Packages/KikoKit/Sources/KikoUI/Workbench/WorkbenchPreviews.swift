#if DEBUG
import Foundation
import KikoDomain
import SwiftUI

private struct PreviewWorkbenchRepository: WorkbenchRepository {
    func loadBootstrap() async throws -> WorkbenchBootstrapPayload {
        WorkbenchBootstrapPayload(
            account: AccountProfile(id: "u-1", displayName: "林远", email: "linyuan@kikoteam.com"),
            workspaces: [
                WorkspaceSummary(id: "ws-1", name: "KIKO 产品研发工作区", role: .owner, pendingApprovalCount: 1)
            ],
            defaultWorkspaceID: "ws-1"
        )
    }

    func listEmployees(workspaceID: String) async throws -> [AIEmployee] {
        [sampleEmployee]
    }

    func listConversations(workspaceID: String) async throws -> [ConversationSummary] {
        [sampleSummary]
    }

    func loadConversation(workspaceID: String, conversationID: String) async throws -> ConversationSnapshot {
        ConversationSnapshot(
            summary: sampleSummary,
            messages: [
                ChatMessage(
                    id: "m-1",
                    conversationID: sampleSummary.id,
                    role: .assistant,
                    senderName: sampleEmployee.name,
                    content: "三栏主工作台预览已就绪。",
                    createdAt: Date()
                )
            ],
            tasks: [],
            resumeCursor: 1
        )
    }

    func startConversation(workspaceID: String, employeeID: String) async throws -> ConversationSnapshot {
        try await loadConversation(workspaceID: workspaceID, conversationID: sampleSummary.id)
    }

    func sendMessage(
        workspaceID: String,
        conversationID: String,
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) -> AsyncThrowingStream<ConversationStreamEvent, Error> {
        AsyncThrowingStream { $0.finish() }
    }

    func stopActiveTurn(workspaceID: String, conversationID: String) async throws {}

    func submitConfirmation(
        workspaceID: String,
        conversationID: String,
        taskID: String,
        confirmationID: String,
        decision: ConfirmationDecision
    ) async throws -> SessionTask {
        SessionTask(
            id: taskID,
            conversationID: conversationID,
            title: "Preview",
            phase: .completed,
            steps: [],
            artifacts: [],
            liveEvents: [],
            updatedAt: Date()
        )
    }

    private var sampleEmployee: AIEmployee {
        AIEmployee(
            id: "emp-1",
            workspaceID: "ws-1",
            name: "沈知微",
            roleTitle: "研发交付与发布管家",
            summary: "版本验收与变更核查",
            engine: .codex,
            modelName: "gpt-5.4"
        )
    }

    private var sampleSummary: ConversationSummary {
        ConversationSummary(
            id: "conv-1",
            workspaceID: "ws-1",
            employee: sampleEmployee,
            lastMessagePreview: "三栏主工作台预览已就绪。",
            updatedAt: Date()
        )
    }
}

#Preview("Workbench · 简体中文") {
    let store = WorkbenchStore(repository: PreviewWorkbenchRepository())
    let localizer = KikoLocalizer(initialPreference: .specific("zh-Hans"))
    WorkbenchRootView(store: store, localizer: localizer)
        .frame(width: 1240, height: 780)
}

#Preview("Workbench · English") {
    let store = WorkbenchStore(repository: PreviewWorkbenchRepository())
    let localizer = KikoLocalizer(initialPreference: .specific("en"))
    WorkbenchRootView(store: store, localizer: localizer)
        .frame(width: 1240, height: 780)
}

#Preview("Workbench · 日本語") {
    let store = WorkbenchStore(repository: PreviewWorkbenchRepository())
    let localizer = KikoLocalizer(initialPreference: .specific("ja"))
    WorkbenchRootView(store: store, localizer: localizer)
        .frame(width: 1240, height: 780)
}

#Preview("Workbench · العربية (RTL)") {
    let store = WorkbenchStore(repository: PreviewWorkbenchRepository())
    let localizer = KikoLocalizer(initialPreference: .specific("ar"))
    WorkbenchRootView(store: store, localizer: localizer)
        .frame(width: 1240, height: 780)
}
#endif
