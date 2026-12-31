import Foundation

public enum DeviceFailure: Error, Equatable, Sendable {
    case invalidServer, invalidPolicy, invalidResponse, invalidOperation, alreadyRunning
    case denied, expired, unavailable, ledgerUnavailable, cancelled
    case server(status: Int, code: String, requestID: String?)
}

public enum Capability: String, Codable, Sendable, CaseIterable {
    case read, create
    case countLines = "count-lines"
    case window
}

public struct DeviceEnvironment: Codable, Sendable {
    public let os: String
    public let osVersion: String
    public let arch: String
    public let cpuCount: Int
    public let memoryBytes: UInt64
    public let clientVersion: String

    public init() {
        #if os(macOS)
        os = "macos"
        #else
        os = "linux"
        #endif
        #if arch(arm64)
        arch = "arm64"
        #elseif arch(x86_64)
        arch = "x86_64"
        #else
        arch = "other"
        #endif
        let p = ProcessInfo.processInfo
        let v = p.operatingSystemVersion
        osVersion = "\(v.majorVersion).\(v.minorVersion).\(v.patchVersion)"
        cpuCount = p.activeProcessorCount
        memoryBytes = p.physicalMemory
        clientVersion = "1.0.0"
    }
}

public struct PairingPreview: Decodable, Sendable {
    public let name: String
    public let agentId: String?
    public let agentName: String?
    public let capabilities: [Capability]
    public let environment: DeviceEnvironment
    public let expiresAt: Date
}

public struct DeviceGrant: Decodable, Sendable {
    public enum Mode: String, Decodable, Sendable {
        case single, any
    }

    public let grantId: String
    public let deviceId: String
    public let workspaceId: String
    public let workspaceName: String
    public let ownerName: String
    public let agentId: String?
    public let agentName: String?
    public let mode: Mode
    public let capabilities: [Capability]
    public let expiresAt: Date
}

public enum DeviceEvent: Sendable {
    case pairing(code: String, expiresAt: Date)
    case confirm(DeviceGrant)
    case online(DeviceGrant)
    case executing(id: String, tool: String)
    case completed(id: String, status: String, errorCode: String?)
    case reconnecting(attempt: Int)
    case failed(DeviceFailure)
    case stopped
}

public struct DeviceOperation: Decodable, Sendable, Equatable {
    public let operationId: String
    public let tool: String
    public let arguments: [String: String]
    public let expiresAt: Date

    public init(id: String, tool: String, arguments: [String: String], expiresAt: Date) {
        self.operationId = id
        self.tool = tool
        self.arguments = arguments
        self.expiresAt = expiresAt
    }

    public func checkDeadline() throws {
        try Task.checkCancellation()
        guard expiresAt > Date() else { throw DeviceFailure.expired }
    }
}

/// Only these structured results can be sent to the server. Local errors never carry paths or content.
public enum DeviceResult: Encodable, Sendable, Equatable {
    case text(text: String, truncated: Bool)
    case created(path: String, bytes: Int)
    case count(lines: Int)
    case snapshot(id: String, elements: [WindowElement])
    case ok

    public func encode(to encoder: Encoder) throws {
        var values = encoder.container(keyedBy: Key.self)
        switch self {
        case .text(let text, let truncated):
            try values.encode(text, forKey: .text)
            try values.encode(truncated, forKey: .truncated)
        case .created(let path, let bytes):
            try values.encode(path, forKey: .path)
            try values.encode(bytes, forKey: .bytes)
        case .count(let lines):
            try values.encode(0, forKey: .exitCode)
            try values.encode(lines, forKey: .lineCount)
        case .snapshot(let id, let elements):
            try values.encode(id, forKey: .snapshotId)
            try values.encode(elements, forKey: .elements)
        case .ok:
            try values.encode(true, forKey: .ok)
        }
    }

    private enum Key: String, CodingKey {
        case text, truncated, path, bytes, exitCode, lineCount, snapshotId, elements, ok
    }
}

public struct WindowElement: Encodable, Sendable, Equatable {
    public let elementId: String
    public let role: String
    public let label: String
    public let value: String?
    public let actions: [String]

    public init(id: String, role: String, label: String, value: String?, actions: [String]) {
        self.elementId = id
        self.role = role
        self.label = label
        self.value = value
        self.actions = actions
    }
}

public enum ActionFailure: String, Sendable, Error {
    case unavailable = "device_unavailable"
    case permission = "permission_denied"
    case invalid = "invalid_arguments"
    case unsafePath = "unsafe_path"
    case notFound = "file_not_found"
    case exists = "already_exists"
    case invalidText = "invalid_text"
    case tooLarge = "file_too_large"
    case command = "command_failed"
    case timeout = "command_timeout"
    case stale = "stale_snapshot"
    case wrongWindow = "window_changed"
    case unknown = "outcome_unknown"
}

public protocol DeviceExecutor: Sendable {
    var capabilities: Set<Capability> { get }
    func validateLedgerLocation(_ directory: URL) throws
    func validate(_ operation: DeviceOperation) throws
    func execute(_ operation: DeviceOperation) async throws -> DeviceResult
}

extension DeviceExecutor {
    public func validateLedgerLocation(_ directory: URL) throws {}
}

public struct DevicePolicy: Sendable {
    public let name: String
    public let agentId: String?
    public let executor: any DeviceExecutor

    public init(name: String, agentId: String? = nil, executor: any DeviceExecutor) throws {
        guard !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, name.unicodeScalars.count <= 80,
            name.rangeOfCharacter(from: .controlCharacters) == nil,
            !executor.capabilities.isEmpty,
            agentId.map({ UUID(uuidString: $0) != nil }) ?? true
        else { throw DeviceFailure.invalidPolicy }
        self.name = name
        self.agentId = agentId?.lowercased()
        self.executor = executor
    }
}
