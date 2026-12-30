import Foundation
import KikoDomain
import KikoMock
import Testing
@testable import KikoUI

@Suite("WorkbenchStore State & Context Isolation")
@MainActor
struct WorkbenchStoreTests {
    @Test("Bootstrap loads initial workspace, conversations, and pending confirmations")
    func bootstrapPopulatesInitialWorkspace() async {
        let repo = MockWorkbenchRepository(simulatedStepDelayNanoseconds: 0)
        let store = WorkbenchStore(repository: repo)

        await store.bootstrap()

        #expect(store.conversationLoadState == .loaded)
        #expect(store.selectedWorkspaceID == "ws-kiko-hq")
        #expect(store.workspaces.count == 2)
        #expect(store.conversations.count == 2)
        #expect(store.selectedConversationID == "conv-emp-release")
        #expect(!store.activeMessages.isEmpty)
        #expect(store.currentWorkspace?.pendingApprovalCount == 1)
    }

    @Test("Sending draft streams reply chunks, creates task, and publishes artifact")
    func sendDraftStreamsToCompletion() async throws {
        let repo = MockWorkbenchRepository(simulatedStepDelayNanoseconds: 1_000_000)
        let store = WorkbenchStore(repository: repo)
        await store.bootstrap()

        let initialMessageCount = store.activeMessages.count
        store.draftText = "请输出本周客户端迭代风险摘要"
        store.sendCurrentDraft()

        for _ in 0..<200 where store.isStreamingTurn {
            try await Task.sleep(nanoseconds: 5_000_000)
        }

        #expect(!store.isStreamingTurn)
        #expect(store.activeMessages.count == initialMessageCount + 2)
        #expect(store.activeMessages.last?.deliveryState == .committed)
        #expect(store.activeMessages.last?.content.isEmpty == false)
        #expect(store.selectedTask?.phase == .completed)
        #expect(store.selectedTask?.artifacts.isEmpty == false)
    }

    @Test("Switching workspace mid-stream discards stale stream events from previous workspace")
    func switchingWorkspaceCancelsInFlightStream() async throws {
        let repo = MockWorkbenchRepository(simulatedStepDelayNanoseconds: 40_000_000)
        let store = WorkbenchStore(repository: repo)
        await store.bootstrap()

        store.draftText = "触发一条慢速流式回复"
        store.sendCurrentDraft()
        #expect(store.isStreamingTurn)

        // Immediately switch workspace while stream is in flight
        store.selectWorkspace("ws-growth-ops")

        // Wait until new workspace finishes loading and past old stream step window
        try await Task.sleep(nanoseconds: 120_000_000)

        #expect(store.selectedWorkspaceID == "ws-growth-ops")
        #expect(!store.isStreamingTurn)
        #expect(store.selectedConversationID == "conv-emp-growth")
        // Growth Ops seeded conversation starts empty; no chunks from ws-kiko-hq may leak here.
        #expect(store.activeMessages.isEmpty)
    }

    @Test("Approving human confirmation clears pending prompt and updates workspace badge")
    func confirmationDecisionUpdatesTaskAndBadge() async throws {
        let repo = MockWorkbenchRepository(simulatedStepDelayNanoseconds: 0)
        let store = WorkbenchStore(repository: repo)
        await store.bootstrap()

        let task = try #require(store.selectedTask)
        let prompt = try #require(task.pendingConfirmation)

        store.respondToConfirmation(
            taskID: task.id,
            confirmationID: prompt.id,
            approved: true
        )

        for _ in 0..<50 where store.selectedTask?.pendingConfirmation != nil {
            try await Task.sleep(nanoseconds: 2_000_000)
        }

        #expect(store.selectedTask?.pendingConfirmation == nil)
        #expect(store.selectedTask?.phase == .completed)
        #expect(store.currentWorkspace?.pendingApprovalCount == 0)
    }
}
