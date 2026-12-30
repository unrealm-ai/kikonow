import Foundation
import KikoDomain
import Observation

public enum WorkbenchLoadState: Equatable, Sendable {
    case idle
    case loading
    case loaded
    case failed(String)
}

public enum InspectorTab: String, CaseIterable, Identifiable, Hashable, Sendable {
    case steps
    case activity
    case artifacts

    public var id: String { rawValue }
}

public struct FailedDraftPayload: Equatable, Sendable {
    public var text: String
    public var attachments: [DraftAttachment]
    public var referencedArtifact: TaskArtifact?

    public init(
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) {
        self.text = text
        self.attachments = attachments
        self.referencedArtifact = referencedArtifact
    }
}

public struct WorkbenchNoticeBanner: Equatable, Sendable, Identifiable {
    public let id: String
    public var isSendFailure: Bool
    public var detail: String
    public var requestID: String?
    public var retryPayload: FailedDraftPayload?

    public init(
        id: String = UUID().uuidString,
        isSendFailure: Bool,
        detail: String,
        requestID: String? = nil,
        retryPayload: FailedDraftPayload? = nil
    ) {
        self.id = id
        self.isSendFailure = isSendFailure
        self.detail = detail
        self.requestID = requestID
        self.retryPayload = retryPayload
    }
}

/// Fine-grained observable state for the single actively-streaming assistant turn.
/// Isolating per-token mutations here keeps `WorkbenchStore.committedMessages` completely untouched
/// during high-frequency SSE streaming, avoiding O(N) `ForEach` array diffing across historical messages.
@MainActor
@Observable
public final class StreamingTurnBuffer: Identifiable {
    public let id: String
    public let conversationID: String
    public let senderName: String
    public let createdAt: Date
    public var thinkingSummary: String?
    public var content: String
    public var linkedTaskID: String?
    public var linkedTaskTitle: String?
    public var deliveryState: MessageDeliveryState

    public init(from message: ChatMessage) {
        self.id = message.id
        self.conversationID = message.conversationID
        self.senderName = message.senderName
        self.createdAt = message.createdAt
        self.thinkingSummary = message.thinkingSummary
        self.content = message.content
        self.linkedTaskID = message.linkedTaskID
        self.linkedTaskTitle = message.linkedTaskTitle
        self.deliveryState = message.deliveryState
    }

    public var snapshotMessage: ChatMessage {
        ChatMessage(
            id: id,
            conversationID: conversationID,
            role: .assistant,
            senderName: senderName,
            thinkingSummary: thinkingSummary,
            content: content,
            linkedTaskID: linkedTaskID,
            linkedTaskTitle: linkedTaskTitle,
            deliveryState: deliveryState,
            createdAt: createdAt
        )
    }
}

@MainActor
@Observable
public final class WorkbenchStore {
    public private(set) var account: AccountProfile?
    public private(set) var workspaces: [WorkspaceSummary] = []
    public private(set) var selectedWorkspaceID: String = ""

    public var selectedSection: WorkbenchSection = .chat
    public var searchQuery: String = ""
    public var isInspectorVisible: Bool = true
    public var inspectorTab: InspectorTab = .steps

    public private(set) var employees: [AIEmployee] = []
    public private(set) var conversations: [ConversationSummary] = []
    public private(set) var selectedConversationID: String?

    public private(set) var conversationLoadState: WorkbenchLoadState = .idle
    /// Historical / settled messages only. Does not mutate on per-token streaming deltas.
    public private(set) var committedMessages: [ChatMessage] = []
    /// Isolated active streaming turn updated at coalesced frame cadence.
    public private(set) var activeStreamingTurn: StreamingTurnBuffer?
    /// Monotonic tick incremented once per coalesced streaming flush for smooth scroll tracking.
    public private(set) var streamScrollTick: UInt64 = 0

    public private(set) var activeTasks: [SessionTask] = []
    public var selectedTaskID: String?
    public private(set) var isStreamingTurn: Bool = false
    public private(set) var activeBanner: WorkbenchNoticeBanner?

    // Composer Draft State
    public var draftText: String = ""
    public private(set) var draftAttachments: [DraftAttachment] = []
    public var referencedArtifact: TaskArtifact?

    // Focus & Command Triggers for macOS Menu Bar / Keyboard Flow
    public private(set) var composerFocusTick: UInt64 = 0
    public private(set) var searchFocusTick: UInt64 = 0
    public var isNewChatPopoverPresented: Bool = false

    @ObservationIgnored
    private let repository: any WorkbenchRepository

    @ObservationIgnored
    private let streamCoalesceNanoseconds: UInt64

    @ObservationIgnored
    private var contextGeneration: UInt64 = 0

    @ObservationIgnored
    private var loadTask: Task<Void, Never>?

    @ObservationIgnored
    private var streamTask: Task<Void, Never>?

    @ObservationIgnored
    private var coalesceFlushTask: Task<Void, Never>?

    @ObservationIgnored
    private var pendingContentDelta: String = ""

    @ObservationIgnored
    private var pendingThinkingUpdate: String?

    public init(
        repository: any WorkbenchRepository,
        streamCoalesceNanoseconds: UInt64 = 24_000_000
    ) {
        self.repository = repository
        self.streamCoalesceNanoseconds = streamCoalesceNanoseconds
    }

    deinit {
        loadTask?.cancel()
        streamTask?.cancel()
        coalesceFlushTask?.cancel()
    }

    // MARK: - Computed Properties

    /// Combined view of settled messages plus the live streaming turn (if any).
    public var activeMessages: [ChatMessage] {
        if let activeStreamingTurn {
            return committedMessages + [activeStreamingTurn.snapshotMessage]
        }
        return committedMessages
    }

    public var hasAnyMessages: Bool {
        !committedMessages.isEmpty || activeStreamingTurn != nil
    }

    public var currentWorkspace: WorkspaceSummary? {
        workspaces.first { $0.id == selectedWorkspaceID }
    }

    public var filteredConversations: [ConversationSummary] {
        let trimmed = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return conversations
        }
        return conversations.filter { conv in
            conv.employee.name.localizedStandardContains(trimmed)
                || conv.employee.roleTitle.localizedStandardContains(trimmed)
                || conv.lastMessagePreview.localizedStandardContains(trimmed)
        }
    }

    public var selectedConversationSummary: ConversationSummary? {
        guard let selectedConversationID else { return nil }
        return conversations.first { $0.id == selectedConversationID }
    }

    public var selectedTask: SessionTask? {
        if let selectedTaskID,
           let matched = activeTasks.first(where: { $0.id == selectedTaskID }) {
            return matched
        }
        return activeTasks.first
    }

    public var canSendDraft: Bool {
        guard let summary = selectedConversationSummary,
              summary.employee.availability != .disabled,
              !isStreamingTurn else { return false }
        let hasText = !draftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return hasText || !draftAttachments.isEmpty
    }

    // MARK: - Keyboard & Menu Commands

    public func requestComposerFocus() {
        selectedSection = .chat
        composerFocusTick &+= 1
    }

    public func requestSearchFocus() {
        selectedSection = .chat
        searchFocusTick &+= 1
    }

    public func requestNewChatPicker() {
        selectedSection = .chat
        isNewChatPopoverPresented = true
    }

    public func dismissBanner() {
        activeBanner = nil
    }

    // MARK: - Lifecycle & Context Switching

    public func bootstrap() async {
        cancelInFlightWork(discardStreamingTurn: true)
        let generation = nextGeneration()
        conversationLoadState = .loading
        activeBanner = nil

        do {
            let payload = try await repository.loadBootstrap()
            guard generation == contextGeneration else { return }
            account = payload.account
            workspaces = payload.workspaces
            selectedWorkspaceID = payload.defaultWorkspaceID
            try await loadWorkspaceDirectory(workspaceID: payload.defaultWorkspaceID, generation: generation)
        } catch is CancellationError {
            return
        } catch {
            guard generation == contextGeneration else { return }
            conversationLoadState = .failed(error.localizedDescription)
        }
    }

    public func selectWorkspace(_ workspaceID: String) {
        guard workspaceID != selectedWorkspaceID else { return }
        cancelInFlightWork(discardStreamingTurn: true)
        let generation = nextGeneration()

        cleanupTemporaryDraftFiles()
        selectedWorkspaceID = workspaceID
        searchQuery = ""
        selectedConversationID = nil
        committedMessages = []
        activeTasks = []
        selectedTaskID = nil
        referencedArtifact = nil
        draftAttachments = []
        activeBanner = nil
        conversationLoadState = .loading

        loadTask = Task { [weak self] in
            guard let self else { return }
            do {
                try await self.loadWorkspaceDirectory(workspaceID: workspaceID, generation: generation)
            } catch is CancellationError {
                return
            } catch {
                guard generation == self.contextGeneration else { return }
                self.conversationLoadState = .failed(error.localizedDescription)
            }
        }
    }

    public func selectConversation(_ conversationID: String?) {
        guard conversationID != selectedConversationID else { return }
        cancelInFlightWork(discardStreamingTurn: true)
        let generation = nextGeneration()

        selectedConversationID = conversationID
        committedMessages = []
        activeTasks = []
        selectedTaskID = nil
        referencedArtifact = nil
        activeBanner = nil

        guard let conversationID else {
            conversationLoadState = .loaded
            return
        }

        conversationLoadState = .loading
        let workspaceID = selectedWorkspaceID

        loadTask = Task { [weak self] in
            guard let self else { return }
            do {
                let snapshot = try await self.repository.loadConversation(
                    workspaceID: workspaceID,
                    conversationID: conversationID
                )
                guard generation == self.contextGeneration else { return }
                self.applySnapshot(snapshot)
                self.requestComposerFocus()
            } catch is CancellationError {
                return
            } catch {
                guard generation == self.contextGeneration else { return }
                self.conversationLoadState = .failed(error.localizedDescription)
            }
        }
    }

    public func reloadCurrentConversation() {
        guard let conversationID = selectedConversationID else {
            Task { await bootstrap() }
            return
        }
        let targetID = conversationID
        selectedConversationID = nil
        selectConversation(targetID)
    }

    public func openOrStartConversation(with employeeID: String) {
        selectedSection = .chat
        isNewChatPopoverPresented = false
        if let existing = conversations.first(where: { $0.employee.id == employeeID }) {
            selectConversation(existing.id)
            return
        }

        cancelInFlightWork(discardStreamingTurn: true)
        let generation = nextGeneration()
        conversationLoadState = .loading
        let workspaceID = selectedWorkspaceID

        loadTask = Task { [weak self] in
            guard let self else { return }
            do {
                let snapshot = try await self.repository.startConversation(
                    workspaceID: workspaceID,
                    employeeID: employeeID
                )
                let updatedList = try await self.repository.listConversations(workspaceID: workspaceID)
                guard generation == self.contextGeneration else { return }
                self.conversations = updatedList
                self.selectedConversationID = snapshot.summary.id
                self.applySnapshot(snapshot)
                self.requestComposerFocus()
            } catch is CancellationError {
                return
            } catch {
                guard generation == self.contextGeneration else { return }
                self.conversationLoadState = .failed(error.localizedDescription)
            }
        }
    }

    // MARK: - Messaging, Coalesced Streaming & Error Retry

    public func sendPrompt(_ promptText: String) {
        draftText = promptText
        sendCurrentDraft()
    }

    public func sendCurrentDraft() {
        guard canSendDraft, let conversationID = selectedConversationID else { return }

        let payload = FailedDraftPayload(
            text: draftText,
            attachments: draftAttachments,
            referencedArtifact: referencedArtifact
        )
        draftText = ""
        draftAttachments = []
        referencedArtifact = nil
        activeBanner = nil

        executeStreamSend(payload: payload, conversationID: conversationID)
    }

    public func retryFailedSend() {
        guard !isStreamingTurn,
              let conversationID = selectedConversationID,
              let payload = activeBanner?.retryPayload else { return }

        // Clear draft if it matches the restored failed draft so we don't duplicate it in the input box
        if draftText == payload.text {
            draftText = ""
        }
        if draftAttachments == payload.attachments {
            draftAttachments = []
        }
        if referencedArtifact == payload.referencedArtifact {
            referencedArtifact = nil
        }
        activeBanner = nil

        executeStreamSend(payload: payload, conversationID: conversationID)
    }

    private func executeStreamSend(payload: FailedDraftPayload, conversationID: String) {
        let workspaceID = selectedWorkspaceID
        let generation = contextGeneration
        isStreamingTurn = true

        streamTask?.cancel()
        streamTask = Task { [weak self] in
            guard let self else { return }
            let stream = self.repository.sendMessage(
                workspaceID: workspaceID,
                conversationID: conversationID,
                text: payload.text,
                attachments: payload.attachments,
                referencedArtifact: payload.referencedArtifact
            )

            do {
                for try await event in stream {
                    try Task.checkCancellation()
                    guard generation == self.contextGeneration,
                          self.selectedConversationID == conversationID else {
                        return
                    }
                    self.applyStreamEvent(event, conversationID: conversationID)
                }
                guard generation == self.contextGeneration else { return }
                self.flushPendingStreamBuffer()
                self.commitActiveStreamingTurn(state: .committed)
                self.isStreamingTurn = false
                self.cleanupSentTemporaryFiles(payload.attachments)
            } catch is CancellationError {
                guard generation == self.contextGeneration else { return }
                self.flushPendingStreamBuffer()
                self.markStreamingTurnInterrupted()
                self.isStreamingTurn = false
            } catch {
                guard generation == self.contextGeneration else { return }
                self.flushPendingStreamBuffer()
                self.markStreamingTurnInterrupted()
                self.isStreamingTurn = false
                self.handleSendFailure(error, payload: payload)
            }
        }
    }

    public func stopActiveTurn() {
        guard isStreamingTurn, let conversationID = selectedConversationID else { return }
        let workspaceID = selectedWorkspaceID
        streamTask?.cancel()
        streamTask = nil
        flushPendingStreamBuffer()
        markStreamingTurnInterrupted()
        isStreamingTurn = false

        Task {
            try? await repository.stopActiveTurn(workspaceID: workspaceID, conversationID: conversationID)
        }
    }

    // MARK: - Draft Attachments & Temporary File Hygiene

    public func addDraftFiles(_ urls: [URL], markTemporaryPasteFiles: Bool = false) {
        let imageExtensions: Set<String> = ["png", "jpg", "jpeg", "webp", "gif", "heic", "tiff"]
        let tempDirPath = FileManager.default.temporaryDirectory.standardizedFileURL.path

        for url in urls {
            guard !draftAttachments.contains(where: { $0.fileURL == url }) else { continue }
            let resourceValues = try? url.resourceValues(forKeys: [.fileSizeKey, .nameKey])
            let fileName = resourceValues?.name ?? url.lastPathComponent
            let byteSize = Int64(resourceValues?.fileSize ?? 0)
            let isImage = imageExtensions.contains(url.pathExtension.lowercased())
            let standardizedPath = url.standardizedFileURL.path
            let isTempScreenshot = markTemporaryPasteFiles || (
                standardizedPath.hasPrefix(tempDirPath) && fileName.hasPrefix("kiko-screenshot-")
            )

            draftAttachments.append(
                DraftAttachment(
                    fileName: fileName,
                    byteSize: byteSize,
                    fileURL: url,
                    isImage: isImage,
                    isTemporaryPasteFile: isTempScreenshot
                )
            )
        }
    }

    public func removeDraftAttachment(_ attachmentID: String) {
        guard let index = draftAttachments.firstIndex(where: { $0.id == attachmentID }) else { return }
        let removed = draftAttachments.remove(at: index)
        unlinkTemporaryFileIfNeeded(removed)
    }

    public func referenceArtifactInChat(_ artifact: TaskArtifact) {
        referencedArtifact = artifact
        requestComposerFocus()
    }

    public func focusTaskInInspector(_ taskID: String) {
        selectedTaskID = taskID
        isInspectorVisible = true
    }

    // MARK: - Human Confirmation

    public func respondToConfirmation(
        taskID: String,
        confirmationID: String,
        approved: Bool
    ) {
        guard let conversationID = selectedConversationID else { return }
        let workspaceID = selectedWorkspaceID
        let generation = contextGeneration
        let decision: ConfirmationDecision = approved ? .approve(note: nil) : .reject(reason: nil)

        Task { [weak self] in
            guard let self else { return }
            do {
                let updatedTask = try await self.repository.submitConfirmation(
                    workspaceID: workspaceID,
                    conversationID: conversationID,
                    taskID: taskID,
                    confirmationID: confirmationID,
                    decision: decision
                )
                guard generation == self.contextGeneration,
                      self.selectedConversationID == conversationID else { return }
                self.upsertTask(updatedTask)
                self.refreshSidebarCounts(for: conversationID)
            } catch is CancellationError {
                return
            } catch {
                guard generation == self.contextGeneration,
                      self.selectedConversationID == conversationID else { return }
                let (detail, requestID) = Self.extractErrorDiagnostics(error)
                self.activeBanner = WorkbenchNoticeBanner(
                    isSendFailure: false,
                    detail: detail,
                    requestID: requestID
                )
            }
        }
    }

    // MARK: - Private Helpers & Coalescing Buffer

    private func nextGeneration() -> UInt64 {
        contextGeneration &+= 1
        return contextGeneration
    }

    private func cancelInFlightWork(discardStreamingTurn: Bool) {
        loadTask?.cancel()
        loadTask = nil
        streamTask?.cancel()
        streamTask = nil
        coalesceFlushTask?.cancel()
        coalesceFlushTask = nil
        pendingContentDelta = ""
        pendingThinkingUpdate = nil
        if discardStreamingTurn {
            activeStreamingTurn = nil
        }
        isStreamingTurn = false
    }

    private func loadWorkspaceDirectory(workspaceID: String, generation: UInt64) async throws {
        async let fetchedEmployees = repository.listEmployees(workspaceID: workspaceID)
        async let fetchedConversations = repository.listConversations(workspaceID: workspaceID)
        let (empList, convList) = try await (fetchedEmployees, fetchedConversations)
        guard generation == contextGeneration else { return }

        employees = empList
        conversations = convList

        if let firstConversation = convList.first {
            selectedConversationID = firstConversation.id
            let snapshot = try await repository.loadConversation(
                workspaceID: workspaceID,
                conversationID: firstConversation.id
            )
            guard generation == contextGeneration else { return }
            applySnapshot(snapshot)
        } else {
            selectedConversationID = nil
            committedMessages = []
            activeStreamingTurn = nil
            activeTasks = []
            selectedTaskID = nil
            conversationLoadState = .loaded
        }
    }

    private func applySnapshot(_ snapshot: ConversationSnapshot) {
        committedMessages = snapshot.messages
        activeStreamingTurn = nil
        activeTasks = snapshot.tasks
        selectedTaskID = snapshot.tasks.first?.id
        conversationLoadState = .loaded
        if let idx = conversations.firstIndex(where: { $0.id == snapshot.summary.id }) {
            conversations[idx] = snapshot.summary
        }
    }

    private func applyStreamEvent(_ event: ConversationStreamEvent, conversationID: String) {
        switch event {
        case .userMessageAccepted(let message):
            committedMessages.append(message)
            streamScrollTick &+= 1
            updateSidebarPreview(for: conversationID, preview: message.content)

        case .assistantMessageStarted(let message):
            flushPendingStreamBuffer()
            commitActiveStreamingTurn(state: .committed)
            activeStreamingTurn = StreamingTurnBuffer(from: message)
            streamScrollTick &+= 1
            if let linkedTaskID = message.linkedTaskID {
                selectedTaskID = linkedTaskID
            }

        case .assistantThinkingUpdated(_, let thinking):
            pendingThinkingUpdate = thinking
            scheduleCoalescedFlush(for: conversationID)

        case .assistantContentDelta(_, let appendedText):
            pendingContentDelta.append(appendedText)
            scheduleCoalescedFlush(for: conversationID)

        case .taskUpdated(let task):
            upsertTask(task)
            refreshSidebarCounts(for: conversationID)

        case .assistantTurnCompleted:
            flushPendingStreamBuffer()
            commitActiveStreamingTurn(state: .committed)
            refreshSidebarCounts(for: conversationID)
        }
    }

    private func scheduleCoalescedFlush(for conversationID: String) {
        if streamCoalesceNanoseconds == 0 {
            flushPendingStreamBuffer(conversationID: conversationID)
            return
        }
        guard coalesceFlushTask == nil else { return }
        let interval = streamCoalesceNanoseconds
        let generation = contextGeneration
        coalesceFlushTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: interval)
            guard let self, generation == self.contextGeneration else { return }
            self.coalesceFlushTask = nil
            self.flushPendingStreamBuffer(conversationID: conversationID)
        }
    }

    private func flushPendingStreamBuffer(conversationID: String? = nil) {
        coalesceFlushTask?.cancel()
        coalesceFlushTask = nil

        guard let turn = activeStreamingTurn else {
            pendingContentDelta = ""
            pendingThinkingUpdate = nil
            return
        }

        var didMutate = false
        if let thinking = pendingThinkingUpdate {
            turn.thinkingSummary = thinking
            pendingThinkingUpdate = nil
            didMutate = true
        }
        if !pendingContentDelta.isEmpty {
            turn.content.append(pendingContentDelta)
            pendingContentDelta.removeAll(keepingCapacity: true)
            didMutate = true
            let targetConvID = conversationID ?? turn.conversationID
            updateSidebarPreview(for: targetConvID, preview: turn.content)
        }
        if didMutate {
            streamScrollTick &+= 1
        }
    }

    private func commitActiveStreamingTurn(state: MessageDeliveryState) {
        guard let turn = activeStreamingTurn else { return }
        turn.deliveryState = state
        committedMessages.append(turn.snapshotMessage)
        activeStreamingTurn = nil
        streamScrollTick &+= 1
    }

    private func markStreamingTurnInterrupted() {
        if activeStreamingTurn != nil {
            commitActiveStreamingTurn(state: .interrupted)
        }
        for idx in activeTasks.indices where activeTasks[idx].phase.isActive {
            activeTasks[idx].phase = .stopped
        }
        if let conversationID = selectedConversationID {
            refreshSidebarCounts(for: conversationID)
        }
    }

    private func handleSendFailure(_ error: Error, payload: FailedDraftPayload) {
        let (detail, requestID) = Self.extractErrorDiagnostics(error)
        let retryable: Bool
        if let wbError = error as? KikoWorkbenchError {
            retryable = wbError.isRetryable
        } else {
            retryable = true
        }

        // Restore draft into composer if the user has not begun typing a new draft
        if draftText.isEmpty && draftAttachments.isEmpty && referencedArtifact == nil {
            draftText = payload.text
            draftAttachments = payload.attachments
            referencedArtifact = payload.referencedArtifact
        }

        activeBanner = WorkbenchNoticeBanner(
            isSendFailure: true,
            detail: detail,
            requestID: requestID,
            retryPayload: retryable ? payload : nil
        )
    }

    private static func extractErrorDiagnostics(_ error: Error) -> (detail: String, requestID: String?) {
        if let wbError = error as? KikoWorkbenchError {
            return (wbError.detail, wbError.requestID)
        }
        return (error.localizedDescription, nil)
    }

    private func upsertTask(_ task: SessionTask) {
        if let idx = activeTasks.firstIndex(where: { $0.id == task.id }) {
            activeTasks[idx] = task
        } else {
            activeTasks.insert(task, at: 0)
            selectedTaskID = task.id
        }
        if selectedTaskID == nil {
            selectedTaskID = task.id
        }
    }

    private func updateSidebarPreview(for conversationID: String, preview: String) {
        guard let idx = conversations.firstIndex(where: { $0.id == conversationID }) else { return }
        if !preview.isEmpty {
            conversations[idx].lastMessagePreview = preview
        }
        conversations[idx].updatedAt = Date()
    }

    private func refreshSidebarCounts(for conversationID: String) {
        let running = activeTasks.filter { $0.phase.isActive }.count
        let pending = activeTasks.filter { $0.pendingConfirmation != nil }.count
        if let idx = conversations.firstIndex(where: { $0.id == conversationID }) {
            conversations[idx].runningTaskCount = running
            conversations[idx].pendingConfirmationCount = pending
        }
        if let wsIdx = workspaces.firstIndex(where: { $0.id == selectedWorkspaceID }) {
            let totalPending = conversations.reduce(0) { $0 + $1.pendingConfirmationCount }
            workspaces[wsIdx].pendingApprovalCount = totalPending
        }
    }

    private func cleanupTemporaryDraftFiles() {
        for attachment in draftAttachments {
            unlinkTemporaryFileIfNeeded(attachment)
        }
    }

    private func cleanupSentTemporaryFiles(_ attachments: [DraftAttachment]) {
        for attachment in attachments {
            unlinkTemporaryFileIfNeeded(attachment)
        }
    }

    private func unlinkTemporaryFileIfNeeded(_ attachment: DraftAttachment) {
        guard attachment.isTemporaryPasteFile, let fileURL = attachment.fileURL else { return }
        try? FileManager.default.removeItem(at: fileURL)
    }
}
