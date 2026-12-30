import Foundation

public struct WorkbenchBootstrapPayload: Hashable, Sendable {
    public var account: AccountProfile
    public var workspaces: [WorkspaceSummary]
    public var defaultWorkspaceID: String

    public init(
        account: AccountProfile,
        workspaces: [WorkspaceSummary],
        defaultWorkspaceID: String
    ) {
        self.account = account
        self.workspaces = workspaces
        self.defaultWorkspaceID = defaultWorkspaceID
    }
}

public enum ConfirmationDecision: Hashable, Sendable {
    case approve(note: String?)
    case reject(reason: String?)
}

public enum KikoWorkbenchErrorKind: String, Hashable, Sendable {
    case network
    case timeout
    case unauthorized
    case conflict
    case server
}

public struct KikoWorkbenchError: LocalizedError, Equatable, Sendable {
    public var kind: KikoWorkbenchErrorKind
    public var detail: String
    public var requestID: String?
    public var isRetryable: Bool

    public init(
        kind: KikoWorkbenchErrorKind,
        detail: String,
        requestID: String? = nil,
        isRetryable: Bool = true
    ) {
        self.kind = kind
        self.detail = detail
        self.requestID = requestID
        self.isRetryable = isRetryable
    }

    public var errorDescription: String? { detail }
}

public enum ConversationStreamEvent: Hashable, Sendable {
    case userMessageAccepted(ChatMessage)
    case assistantMessageStarted(ChatMessage)
    case assistantThinkingUpdated(messageID: String, thinking: String)
    case assistantContentDelta(messageID: String, appendedText: String)
    case taskUpdated(SessionTask)
    case assistantTurnCompleted(messageID: String, resumeCursor: Int64)
}

/// Side-effect boundary between Mac UI/interaction state and the underlying transport layer
/// (local Mock repository today; webgw HTTP + SSE client or local daemon adapter later).
public protocol WorkbenchRepository: Sendable {
    func loadBootstrap() async throws -> WorkbenchBootstrapPayload
    func listConversations(workspaceID: String) async throws -> [ConversationSummary]
    func listEmployees(workspaceID: String) async throws -> [AIEmployee]
    func loadConversation(workspaceID: String, conversationID: String) async throws -> ConversationSnapshot
    func startConversation(workspaceID: String, employeeID: String) async throws -> ConversationSnapshot
    func sendMessage(
        workspaceID: String,
        conversationID: String,
        text: String,
        attachments: [DraftAttachment],
        referencedArtifact: TaskArtifact?
    ) -> AsyncThrowingStream<ConversationStreamEvent, Error>
    func stopActiveTurn(workspaceID: String, conversationID: String) async throws
    func submitConfirmation(
        workspaceID: String,
        conversationID: String,
        taskID: String,
        confirmationID: String,
        decision: ConfirmationDecision
    ) async throws -> SessionTask
}
