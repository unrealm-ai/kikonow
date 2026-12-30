import Foundation

public struct AccountProfile: Identifiable, Hashable, Sendable {
    public let id: String
    public var displayName: String
    public var email: String
    public var isPlatformAdmin: Bool

    public init(
        id: String,
        displayName: String,
        email: String,
        isPlatformAdmin: Bool = false
    ) {
        self.id = id
        self.displayName = displayName
        self.email = email
        self.isPlatformAdmin = isPlatformAdmin
    }
}

public enum WorkspaceRole: String, Hashable, Sendable, CaseIterable {
    case owner
    case admin
    case member
}

public struct WorkspaceSummary: Identifiable, Hashable, Sendable {
    public let id: String
    public var name: String
    public var role: WorkspaceRole
    public var pendingApprovalCount: Int

    public init(
        id: String,
        name: String,
        role: WorkspaceRole,
        pendingApprovalCount: Int = 0
    ) {
        self.id = id
        self.name = name
        self.role = role
        self.pendingApprovalCount = pendingApprovalCount
    }
}

public enum WorkbenchSection: String, Hashable, Sendable, CaseIterable, Identifiable {
    case chat
    case employees
    case tasks
    case templates
    case resources
    case settings

    public var id: String { rawValue }
}
