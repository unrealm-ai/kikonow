import Foundation

public struct ConversationSummary: Identifiable, Hashable, Sendable {
    public let id: String
    public var workspaceID: String
    public var employee: AIEmployee
    public var lastMessagePreview: String
    public var updatedAt: Date
    public var runningTaskCount: Int
    public var pendingConfirmationCount: Int
    public var isArchived: Bool

    public init(
        id: String,
        workspaceID: String,
        employee: AIEmployee,
        lastMessagePreview: String,
        updatedAt: Date,
        runningTaskCount: Int = 0,
        pendingConfirmationCount: Int = 0,
        isArchived: Bool = false
    ) {
        self.id = id
        self.workspaceID = workspaceID
        self.employee = employee
        self.lastMessagePreview = lastMessagePreview
        self.updatedAt = updatedAt
        self.runningTaskCount = runningTaskCount
        self.pendingConfirmationCount = pendingConfirmationCount
        self.isArchived = isArchived
    }
}

public enum MessageRole: String, Hashable, Sendable {
    case user
    case assistant
    case taskReport = "task_report"
    case systemNotice = "system_notice"
}

public enum MessageDeliveryState: String, Hashable, Sendable {
    case sending
    case streaming
    case committed
    case interrupted
    case failed
}

public struct DraftAttachment: Identifiable, Hashable, Sendable {
    public let id: String
    public var fileName: String
    public var byteSize: Int64
    public var fileURL: URL?
    public var isImage: Bool
    public var isTemporaryPasteFile: Bool

    public init(
        id: String = UUID().uuidString,
        fileName: String,
        byteSize: Int64,
        fileURL: URL? = nil,
        isImage: Bool = false,
        isTemporaryPasteFile: Bool = false
    ) {
        self.id = id
        self.fileName = fileName
        self.byteSize = byteSize
        self.fileURL = fileURL
        self.isImage = isImage
        self.isTemporaryPasteFile = isTemporaryPasteFile
    }
}

public struct ChatMessage: Identifiable, Hashable, Sendable {
    public let id: String
    public var conversationID: String
    public var role: MessageRole
    public var senderName: String
    public var thinkingSummary: String?
    public var content: String
    public var attachments: [DraftAttachment]
    public var linkedTaskID: String?
    public var linkedTaskTitle: String?
    public var deliveryState: MessageDeliveryState
    public var createdAt: Date

    public init(
        id: String,
        conversationID: String,
        role: MessageRole,
        senderName: String,
        thinkingSummary: String? = nil,
        content: String,
        attachments: [DraftAttachment] = [],
        linkedTaskID: String? = nil,
        linkedTaskTitle: String? = nil,
        deliveryState: MessageDeliveryState = .committed,
        createdAt: Date
    ) {
        self.id = id
        self.conversationID = conversationID
        self.role = role
        self.senderName = senderName
        self.thinkingSummary = thinkingSummary
        self.content = content
        self.attachments = attachments
        self.linkedTaskID = linkedTaskID
        self.linkedTaskTitle = linkedTaskTitle
        self.deliveryState = deliveryState
        self.createdAt = createdAt
    }
}

public struct ConversationSnapshot: Hashable, Sendable {
    public var summary: ConversationSummary
    public var messages: [ChatMessage]
    public var tasks: [SessionTask]
    public var resumeCursor: Int64

    public init(
        summary: ConversationSummary,
        messages: [ChatMessage],
        tasks: [SessionTask],
        resumeCursor: Int64
    ) {
        self.summary = summary
        self.messages = messages
        self.tasks = tasks
        self.resumeCursor = resumeCursor
    }
}
