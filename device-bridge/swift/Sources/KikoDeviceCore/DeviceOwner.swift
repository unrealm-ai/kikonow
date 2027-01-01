import Foundation

/// Use init for an existing login. A CLI login is temporary and must be logged out after approval.
public struct DeviceOwner: Sendable {
    public let workspaceId: String
    let server: URL
    private let http: HTTPS
    private let auth: Auth
    private let embedded: Bool
    private var base: String { "workspaces/\(workspaceId)" }

    public init(server: URL, workspaceId: String, sessionCookie: String) throws {
        try self.init(server: server, workspaceId: workspaceId, cookie: sessionCookie, embedded: true)
    }

    private init(server: URL, workspaceId: String, cookie: String, embedded: Bool) throws {
        guard UUID(uuidString: workspaceId) != nil, !cookie.isEmpty else { throw DeviceFailure.invalidPolicy }
        self.server = server
        self.workspaceId = workspaceId.lowercased()
        self.auth = .user(cookie)
        self.http = try HTTPS(server: server)
        self.embedded = embedded
    }

    public static func login(
        server: URL, workspaceId: String, email: String, password: String,
        verificationCode: () throws -> String
    ) async throws -> DeviceOwner {
        guard UUID(uuidString: workspaceId) != nil else { throw DeviceFailure.invalidPolicy }
        let http = try HTTPS(server: server)
        var args = ["method": "password", "email": email, "password": password]
        var reply = try await http.request("auth/sessions", auth: .login, body: args, expecting: [200, 202])
        if reply.status == 202 {
            struct Challenge: Decodable { let challengeId: String }
            args["challenge_id"] = try reply.decode(Challenge.self).challengeId
            args["code"] = try verificationCode()
            reply = try await http.request("auth/sessions", auth: .login, body: args, expecting: [200])
        }
        guard let cookie = reply.loginCookie else { throw DeviceFailure.invalidResponse }
        return try DeviceOwner(server: server, workspaceId: workspaceId, cookie: cookie, embedded: false)
    }

    public func logoutTemporarySession() async throws {
        guard !embedded else { return }
        _ = try await http.request("auth/session", auth: auth)
    }

    public func inspect(userCode: String) async throws -> PairingPreview {
        try await http.request(
            "\(base)/device-pairings/inspect", auth: auth, body: ["user_code": userCode], expecting: [200]
        )
        .decode(PairingPreview.self)
    }

    public func authorize(userCode: String, agentId: String? = nil) async throws -> DeviceGrant {
        struct Approval: Encodable {
            let userCode: String
            let agentId: String?
            let bindSession: Bool?
        }
        if let agentId, UUID(uuidString: agentId) == nil { throw DeviceFailure.invalidPolicy }
        let body = Approval(userCode: userCode, agentId: agentId?.lowercased(), bindSession: embedded ? true : nil)
        return try await http.request("\(base)/device-grants", auth: auth, body: body, expecting: [200, 201])
            .decode(DeviceGrant.self)
    }

    public func revoke(grantId: String) async throws {
        guard UUID(uuidString: grantId) != nil else { throw DeviceFailure.invalidPolicy }
        _ = try await http.request("\(base)/device-grants/\(grantId)/revoke", auth: auth)
    }
}
