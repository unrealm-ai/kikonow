import Foundation

public enum ExecutionEngine: String, Hashable, Sendable, CaseIterable {
    case pi
    case codex
    case claudeCode = "claude_code"

    public var displayLabel: String {
        switch self {
        case .pi:
            return "Pi"
        case .codex:
            return "Codex"
        case .claudeCode:
            return "Claude Code"
        }
    }
}

public enum EmployeeAvailability: String, Hashable, Sendable {
    case active
    case busy
    case disabled
}

public enum EmployeeAvatarTone: String, Hashable, Sendable {
    case mint
    case peach
    case cobalt
    case amber
}

public struct AIEmployee: Identifiable, Hashable, Sendable {
    public let id: String
    public var workspaceID: String
    public var name: String
    public var roleTitle: String
    public var summary: String
    public var engine: ExecutionEngine
    public var modelName: String
    public var availability: EmployeeAvailability
    public var avatarTone: EmployeeAvatarTone
    public var capabilityTags: [String]

    public init(
        id: String,
        workspaceID: String,
        name: String,
        roleTitle: String,
        summary: String,
        engine: ExecutionEngine,
        modelName: String,
        availability: EmployeeAvailability = .active,
        avatarTone: EmployeeAvatarTone = .mint,
        capabilityTags: [String] = []
    ) {
        self.id = id
        self.workspaceID = workspaceID
        self.name = name
        self.roleTitle = roleTitle
        self.summary = summary
        self.engine = engine
        self.modelName = modelName
        self.availability = availability
        self.avatarTone = avatarTone
        self.capabilityTags = capabilityTags
    }

    public var initials: String {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let first = trimmed.first else { return "K" }
        return String(first).uppercased()
    }
}
