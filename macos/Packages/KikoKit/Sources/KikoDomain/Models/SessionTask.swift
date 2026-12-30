import Foundation

public enum TaskPhase: String, Hashable, Sendable {
    case queued
    case preparingEnvironment = "preparing_environment"
    case running
    case waitingConfirmation = "waiting_confirmation"
    case waitingAcceptance = "waiting_acceptance"
    case completed
    case stopped
    case failed

    public var isActive: Bool {
        switch self {
        case .queued, .preparingEnvironment, .running:
            return true
        case .waitingConfirmation, .waitingAcceptance, .completed, .stopped, .failed:
            return false
        }
    }
}

public enum TaskStepState: String, Hashable, Sendable {
    case pending
    case running
    case completed
    case awaitingAction = "awaiting_action"
    case failed
}

public struct TaskStep: Identifiable, Hashable, Sendable {
    public let id: String
    public var title: String
    public var detail: String?
    public var state: TaskStepState

    public init(
        id: String,
        title: String,
        detail: String? = nil,
        state: TaskStepState
    ) {
        self.id = id
        self.title = title
        self.detail = detail
        self.state = state
    }
}

public enum ArtifactKind: String, Hashable, Sendable {
    case markdown
    case spreadsheet
    case code
    case image
    case json
    case archive
}

public struct TaskArtifact: Identifiable, Hashable, Sendable {
    public let id: String
    public var relativePath: String
    public var displayName: String
    public var kind: ArtifactKind
    public var versionLabel: String
    public var byteSize: Int64
    public var previewExcerpt: String?
    public var updatedAt: Date

    public init(
        id: String,
        relativePath: String,
        displayName: String,
        kind: ArtifactKind,
        versionLabel: String,
        byteSize: Int64,
        previewExcerpt: String? = nil,
        updatedAt: Date
    ) {
        self.id = id
        self.relativePath = relativePath
        self.displayName = displayName
        self.kind = kind
        self.versionLabel = versionLabel
        self.byteSize = byteSize
        self.previewExcerpt = previewExcerpt
        self.updatedAt = updatedAt
    }
}

public enum SubSessionEventKind: String, Hashable, Sendable {
    case turnStarted = "turn_started"
    case toolActivity = "tool_activity"
    case stepUpdated = "step_updated"
    case requiresConfirmation = "requires_confirmation"
    case publicReply = "public_reply"
}

public struct SubSessionEvent: Identifiable, Hashable, Sendable {
    public let id: String
    public var kind: SubSessionEventKind
    public var title: String
    public var detail: String
    public var toolName: String?
    public var timestamp: Date

    public init(
        id: String,
        kind: SubSessionEventKind,
        title: String,
        detail: String,
        toolName: String? = nil,
        timestamp: Date
    ) {
        self.id = id
        self.kind = kind
        self.title = title
        self.detail = detail
        self.toolName = toolName
        self.timestamp = timestamp
    }
}

public struct PendingConfirmationPrompt: Identifiable, Hashable, Sendable {
    public let id: String
    public var question: String
    public var contextNote: String

    public init(id: String, question: String, contextNote: String) {
        self.id = id
        self.question = question
        self.contextNote = contextNote
    }
}

public struct SessionTask: Identifiable, Hashable, Sendable {
    public let id: String
    public var conversationID: String
    public var title: String
    public var phase: TaskPhase
    public var steps: [TaskStep]
    public var artifacts: [TaskArtifact]
    public var liveEvents: [SubSessionEvent]
    public var pendingConfirmation: PendingConfirmationPrompt?
    public var updatedAt: Date

    public init(
        id: String,
        conversationID: String,
        title: String,
        phase: TaskPhase,
        steps: [TaskStep],
        artifacts: [TaskArtifact],
        liveEvents: [SubSessionEvent],
        pendingConfirmation: PendingConfirmationPrompt? = nil,
        updatedAt: Date
    ) {
        self.id = id
        self.conversationID = conversationID
        self.title = title
        self.phase = phase
        self.steps = steps
        self.artifacts = artifacts
        self.liveEvents = liveEvents
        self.pendingConfirmation = pendingConfirmation
        self.updatedAt = updatedAt
    }
}
