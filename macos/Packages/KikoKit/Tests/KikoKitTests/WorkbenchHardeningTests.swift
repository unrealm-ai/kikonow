import Foundation
import KikoDomain
import Testing
@testable import KikoUI

@Suite("Streaming Buffer Isolation, Error Retry & Temp File Hygiene")
@MainActor
struct WorkbenchHardeningTests {
    @Test("Active streaming deltas mutate only activeStreamingTurn without modifying committedMessages array")
    func streamingDeltasDoNotMutateCommittedMessagesArray() async throws {
        let harness = ControlledWorkbenchRepository()
        let store = WorkbenchStore(repository: harness, streamCoalesceNanoseconds: 0)
        await store.bootstrap()

        let initialCommittedCount = store.committedMessages.count
        store.draftText = "流式零数组抖动测试"
        store.sendCurrentDraft()

        // Wait for stream producer registration
        for _ in 0..<50 where await harness.activeContinuation == nil {
            await Task.yield()
        }

        await harness.yield(
            .userMessageAccepted(
                ChatMessage(
                    id: "u-100",
                    conversationID: "conv-1",
                    role: .user,
                    senderName: "林远",
                    content: "流式零数组抖动测试",
                    createdAt: Date()
                )
            )
        )
        await harness.yield(
            .assistantMessageStarted(
                ChatMessage(
                    id: "a-100",
                    conversationID: "conv-1",
                    role: .assistant,
                    senderName: "沈知微",
                    content: "",
                    deliveryState: .streaming,
                    createdAt: Date()
                )
            )
        )

        for _ in 0..<50 where store.activeStreamingTurn == nil {
            await Task.yield()
        }

        let committedCountDuringStream = store.committedMessages.count
        #expect(committedCountDuringStream == initialCommittedCount + 1)
        #expect(store.activeStreamingTurn != nil)

        // Emit multiple streaming deltas; committedMessages must remain completely unchanged
        for chunk in ["第一段 ", "第二段 ", "第三段"] {
            await harness.yield(.assistantContentDelta(messageID: "a-100", appendedText: chunk))
            await Task.yield()
            #expect(store.committedMessages.count == committedCountDuringStream)
        }

        #expect(store.activeStreamingTurn?.content == "第一段 第二段 第三段")

        // Finish turn -> activeStreamingTurn commits once into committedMessages
        await harness.yield(.assistantTurnCompleted(messageID: "a-100", resumeCursor: 2))
        await harness.finish()

        for _ in 0..<50 where store.isStreamingTurn {
            await Task.yield()
        }

        #expect(store.activeStreamingTurn == nil)
        #expect(store.committedMessages.count == committedCountDuringStream + 1)
        #expect(store.committedMessages.last?.content == "第一段 第二段 第三段")
        #expect(store.committedMessages.last?.deliveryState == .committed)
    }

    @Test("Send failure preserves draft, exposes requestID banner, and succeeds on 1-click retry")
    func sendFailurePreservesDraftAndSupportsOneClickRetry() async throws {
        let harness = ControlledWorkbenchRepository()
        await harness.setFailNextSend(
            KikoWorkbenchError(
                kind: .timeout,
                detail: "Upstream gateway timed out",
                requestID: "req-kiko-7781",
                isRetryable: true
            )
        )

        let store = WorkbenchStore(repository: harness, streamCoalesceNanoseconds: 0)
        await store.bootstrap()

        store.draftText = "整理私有化部署排障手册"
        store.sendCurrentDraft()

        for _ in 0..<50 where store.isStreamingTurn {
            await Task.yield()
        }

        // 1. Banner must surface with diagnostic requestID and retry payload, and draft must be restored
        let banner = try #require(store.activeBanner)
        #expect(banner.isSendFailure)
        #expect(banner.requestID == "req-kiko-7781")
        #expect(banner.retryPayload?.text == "整理私有化部署排障手册")
        #expect(store.draftText == "整理私有化部署排障手册")

        // 2. One-click retry succeeds and clears banner + restored draft
        store.retryFailedSend()
        for _ in 0..<50 where await harness.activeContinuation == nil {
            await Task.yield()
        }

        await harness.yield(
            .userMessageAccepted(
                ChatMessage(
                    id: "u-retry",
                    conversationID: "conv-1",
                    role: .user,
                    senderName: "林远",
                    content: "整理私有化部署排障手册",
                    createdAt: Date()
                )
            )
        )
        await harness.finish()

        for _ in 0..<50 where store.isStreamingTurn {
            await Task.yield()
        }

        #expect(store.activeBanner == nil)
        #expect(store.draftText.isEmpty)
        #expect(store.committedMessages.last?.id == "u-retry")
    }

    @Test("Removing temporary pasted screenshot attachment deletes temporary PNG from disk")
    func removingTemporaryPasteAttachmentDeletesFile() throws {
        let harness = ControlledWorkbenchRepository()
        let store = WorkbenchStore(repository: harness, streamCoalesceNanoseconds: 0)

        let tempURL = FileManager.default.temporaryDirectory
            .appendingPathComponent("kiko-screenshot-unit-\(UUID().uuidString).png")
        try Data([0x89, 0x50, 0x4E, 0x47]).write(to: tempURL)
        #expect(FileManager.default.fileExists(atPath: tempURL.path))

        store.addDraftFiles([tempURL])
        let added = try #require(store.draftAttachments.first)
        #expect(added.isTemporaryPasteFile)

        store.removeDraftAttachment(added.id)
        #expect(store.draftAttachments.isEmpty)
        #expect(!FileManager.default.fileExists(atPath: tempURL.path))
    }
}

// MARK: - Deterministic Test Double

private actor ControlledWorkbenchRepository: WorkbenchRepository {
    var activeContinuation: AsyncThrowingStream<ConversationStreamEvent, Error>.Continuation?
    private var nextSendError: KikoWorkbenchError?

    func setFailNextSend(_ error: KikoWorkbenchError?) {
        nextSendError = error
    }

    func yield(_ event: ConversationStreamEvent) {
        activeContinuation?.yield(event)
    }

    func finish() {
        activeContinuation?.finish()
        activeContinuation = nil
    }

    func loadBootstrap() async throws -> WorkbenchBootstrapPayload {
        WorkbenchBootstrapPayload(
            account: AccountProfile(id: "u-1", displayName: "林远", email: "linyuan@kikoteam.com"),
            workspaces: [WorkspaceSummary(id: "ws-1", name: "测试工作区", role: .owner)],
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
        ConversationSnapshot(summary: sampleSummary, messages: [], tasks: [], resumeCursor: 1)
    }

    func startConversation(workspaceID: String, employeeID: String) async throws -> ConversationSnapshot {
        ConversationSnapshot(summary: sampleSummary, messages: [], tasks: [], resumeCursor: 1)
    }

    nonisolated func sendMessage(
        workspaceID: String,
        conversationID: String,
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) -> AsyncThrowingStream<ConversationStreamEvent, Error> {
        AsyncThrowingStream { continuation in
            Task {
                await self.registerContinuation(continuation)
            }
        }
    }

    private func registerContinuation(
        _ continuation: AsyncThrowingStream<ConversationStreamEvent, Error>.Continuation
    ) {
        if let error = nextSendError {
            nextSendError = nil
            continuation.finish(throwing: error)
            return
        }
        activeContinuation = continuation
    }

    func stopActiveTurn(workspaceID: String, conversationID: String) async throws {}

    func submitConfirmation(
        workspaceID: String,
        conversationID: String,
        taskID: String,
        confirmationID: String,
        decision: ConfirmationDecision
    ) async throws -> SessionTask {
        throw KikoWorkbenchError(kind: .conflict, detail: "Not used")
    }

    private var sampleEmployee: AIEmployee {
        AIEmployee(
            id: "emp-1",
            workspaceID: "ws-1",
            name: "沈知微",
            roleTitle: "研发交付管家",
            summary: "测试员工",
            engine: .codex,
            modelName: "gpt-5.4"
        )
    }

    private var sampleSummary: ConversationSummary {
        ConversationSummary(
            id: "conv-1",
            workspaceID: "ws-1",
            employee: sampleEmployee,
            lastMessagePreview: "",
            updatedAt: Date()
        )
    }
}
