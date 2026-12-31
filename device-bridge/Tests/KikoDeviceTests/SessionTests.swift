import Foundation
import KikoDeviceFiles
import Testing

@testable import KikoDeviceCore

private struct Step: Sendable {
    let suffix: String
    let result: Result<Reply, DeviceFailure>
    init(_ suffix: String, status: Int = 204, body: [String: Any] = [:]) throws {
        self.suffix = suffix
        result = .success(
            Reply(status: status, data: try JSONSerialization.data(withJSONObject: body), loginCookie: nil))
    }
    init(_ suffix: String, _ failure: DeviceFailure) {
        self.suffix = suffix
        result = .failure(failure)
    }
}

private actor Script: Transport {
    var steps: [Step]
    private(set) var completions: [Data] = []
    private(set) var closed = 0
    private(set) var permits = 0
    private(set) var renewals = 0
    let grant = UUID().uuidString
    let operation = UUID().uuidString

    init(_ capability: Capability = .create) throws {
        let expiry = Date().addingTimeInterval(60).ISO8601Format()
        steps = try [
            Step(
                "device-pairings", status: 201,
                body: [
                    "user_code": "TEST", "device_code": "test-secret", "interval": 1, "expires_at": expiry,
                ]),
            Step(
                "device-pairings/exchange", status: 200,
                body: [
                    "token": "test-token", "grant_id": grant, "device_id": UUID().uuidString,
                    "workspace_name": "Test", "workspace_id": UUID().uuidString, "owner_name": "Owner",
                    "capabilities": [capability.rawValue], "mode": "any", "expires_at": expiry,
                ]),
        ]
    }

    func append(_ list: [Step]) {
        steps.append(contentsOf: list)
    }

    func offer(tool: String, args: [String: String], id: String? = nil) throws -> Step {
        try Step(
            "/poll", status: 200,
            body: [
                "kind": "operation", "operation_id": id ?? operation,
                "tool": tool, "arguments": args, "expires_at": Date().addingTimeInterval(30).ISO8601Format(),
            ])
    }

    func call(_ path: String, auth: Auth, body: Data, timeout: TimeInterval) async throws -> Reply {
        if path.hasSuffix("/close") {
            closed += 1
            return Reply(status: 204, data: Data(), loginCookie: nil)
        }
        if path.hasSuffix("/complete") { completions.append(body) }
        if path.hasSuffix("/start") { permits += 1 }
        if path.hasSuffix("/poll"), body.count > 2 {
            renewals += 1
            #expect(try JSONDecoder().decode([String: String].self, from: body) == ["operation_id": operation])
        }
        guard !steps.isEmpty else {
            Issue.record("Unexpected request \(path)")
            throw DeviceFailure.invalidResponse
        }
        let step = steps.removeFirst()
        #expect(path.hasSuffix(step.suffix))
        if step.suffix == "/poll" && path.hasSuffix("/poll") && steps.isEmpty && (try? step.result.get().status) == 204
        {
            try await Task.sleep(for: .seconds(8))
        }
        return try step.result.get()
    }
}

private let end = Step("/poll", .server(status: 410, code: "grant_closed", requestID: nil))
private let local = URL(string: "http://127.0.0.1:8000")!

private func runSession(
    _ script: Script, in base: URL, executor: any DeviceExecutor,
    agentId: String? = nil, confirm: Bool = true
) async throws -> [DeviceEvent] {
    let bridge = DeviceBridge(transport: script, server: local, ledgerDirectory: base.appendingPathComponent("state"))
    let policy = try DevicePolicy(name: "Test", agentId: agentId, executor: executor)
    var events = [DeviceEvent]()
    for await event in try await bridge.start(policy: policy) {
        events.append(event)
        if case .confirm(let grant) = event {
            try await bridge.respond(to: grant.grantId, allow: confirm)
        }
    }
    #expect(await script.steps.isEmpty)
    return events
}

private func writableDirectory(_ base: URL) throws -> SharedDirectory {
    let root = base.appendingPathComponent("root")
    try FileManager.default.createDirectory(at: root, withIntermediateDirectories: false)
    return try SharedDirectory(root: root, capabilities: [.create])
}

@Test func reconnectWithoutReplayingSideEffects() async throws {
    try await withDirectory { base in
        let script = try Script()
        let offer = try await script.offer(
            tool: "device_create_text", args: ["path": "private.txt", "text": "sensitive-input"])
        await script.append(
            try [
                Step("/activate", .unavailable), Step("/activate"), Step("/poll", .unavailable), offer, Step("/start"),
                Step("/complete", .unavailable), Step("/complete"), offer, Step("/complete"), end,
            ])
        let events = try await runSession(script, in: base, executor: writableDirectory(base))
        #expect(
            events.contains {
                if case .reconnecting(attempt: 1) = $0 { return true }
                return false
            })
        #expect(
            !events.contains {
                if case .failed = $0 { return true }
                return false
            })
        #expect(await script.permits == 1)
        #expect(await script.closed == 1)
        let bodies = await script.completions
        #expect(bodies.count == 3)
        #expect(Set(bodies).count == 1)
        #expect(
            try String(contentsOf: base.appendingPathComponent("root/private.txt"), encoding: .utf8)
                == "sensitive-input")
        let state = base.appendingPathComponent("state")
        let ledger = try String(contentsOf: state.appendingPathComponent(script.grant + ".receipts"), encoding: .utf8)
        #expect(ledger.split(separator: "\n").count == 2)
        for value in ["private.txt", "sensitive-input", "test-secret", "test-token"] {
            #expect(!ledger.contains(value))
        }
        #expect(throws: DeviceFailure.ledgerUnavailable) { try ReceiptLedger(directory: state, grantID: script.grant) }
    }
}

@Test func refusesBroaderGrantOrLocalDenial() async throws {
    for agent in [UUID().uuidString, nil] {
        try await withDirectory { base in
            let script = try Script()
            let events = try await runSession(
                script, in: base, executor: writableDirectory(base), agentId: agent, confirm: false)
            #expect(
                events.contains {
                    if case .failed(.denied) = $0 { return true }
                    return false
                })
            #expect(
                !events.contains {
                    if case .online = $0 { return true }
                    return false
                })
            #expect(await script.closed == (agent == nil ? 1 : 0))
        }
    }
}

@Test func staleOfferAndLateReceiptLeaveConnectionUsable() async throws {
    try await withDirectory { base in
        let script = try Script()
        let stale = try await script.offer(tool: "device_create_text", args: ["path": "stale", "text": "stale"])
        let invalid = try await script.offer(
            tool: "device_create_text", args: ["path": "../outside", "text": "x"], id: UUID().uuidString)
        let fresh = try await script.offer(
            tool: "device_create_text", args: ["path": "ok", "text": "fresh"], id: UUID().uuidString)
        await script.append(
            try [
                Step("/activate"), stale,
                Step("/start", .server(status: 409, code: "operation_inactive", requestID: nil)),
                invalid, Step("/complete", .server(status: 409, code: "receipt_conflict", requestID: nil)),
                fresh, Step("/start"), Step("/complete"), end,
            ])
        _ = try await runSession(script, in: base, executor: writableDirectory(base))
        #expect(await script.permits == 2)
        #expect(try FileManager.default.contentsOfDirectory(atPath: base.appendingPathComponent("root").path) == ["ok"])
    }
}

private struct SlowRead: DeviceExecutor {
    let capabilities: Set<Capability> = [.read]
    func validate(_ operation: DeviceOperation) throws {}
    func execute(_ operation: DeviceOperation) async throws -> DeviceResult {
        try await Task.sleep(for: .seconds(5))
        return .text(text: "must not leak", truncated: false)
    }
}

@Test func interruptedOperationConsumesCancellation() async throws {
    try await withDirectory { base in
        let script = try Script(.read)
        let offer = try await script.offer(tool: "device_read_text", args: ["path": "read.txt"])
        await script.append(
            try [
                Step("/activate"), offer, Step("/start"),
                Step("/poll", status: 200, body: ["kind": "cancel", "operation_id": script.operation]),
                Step("/complete", .server(status: 409, code: "operation_inactive", requestID: nil)), end,
            ])
        _ = try await runSession(script, in: base, executor: SlowRead())
        #expect(await script.renewals == 1)
        let receipt = try #require(await script.completions.first)
        #expect(try JSONDecoder().decode([String: String].self, from: receipt)["status"] == "cancelled")
    }
}

private struct UncertainCreate: DeviceExecutor {
    let capabilities: Set<Capability> = [.create]
    func validate(_ operation: DeviceOperation) throws {}
    func execute(_ operation: DeviceOperation) async throws -> DeviceResult {
        throw ActionFailure.unknown
    }
}

@Test func unknownResultBlocksFurtherWrites() async throws {
    try await withDirectory { base in
        let script = try Script()
        let first = try await script.offer(tool: "device_create_text", args: ["path": "one", "text": "first"])
        let second = try await script.offer(
            tool: "device_create_text", args: ["path": "two", "text": "second"], id: UUID().uuidString)
        await script.append(
            try [
                Step("/activate"), first, Step("/start"), Step("/complete"), second, Step("/complete"), end,
            ])
        _ = try await runSession(script, in: base, executor: UncertainCreate())
        #expect(await script.permits == 1)
        let statuses = try await script.completions.map {
            try JSONDecoder().decode([String: String].self, from: $0)["status"]
        }
        #expect(statuses == ["unknown", "failed"])
    }
}

@Test func rejectsChangedReplay() async throws {
    try await withDirectory { base in
        let script = try Script()
        let first = try await script.offer(tool: "device_create_text", args: ["path": "one", "text": "first"])
        let altered = try await script.offer(tool: "device_create_text", args: ["path": "two", "text": "second"])
        await script.append(try [Step("/activate"), first, Step("/start"), Step("/complete"), altered])
        let events = try await runSession(script, in: base, executor: writableDirectory(base))
        #expect(
            events.contains {
                if case .failed(.invalidResponse) = $0 { return true }
                return false
            })
        #expect(await script.permits == 1)
        #expect(
            try FileManager.default.contentsOfDirectory(atPath: base.appendingPathComponent("root").path) == ["one"])
    }
}

@Test func stopDuringLongPoll() async throws {
    try await withDirectory { base in
        let script = try Script()
        await script.append(try [Step("/activate"), Step("/poll")])
        let bridge = DeviceBridge(
            transport: script, server: local, ledgerDirectory: base.appendingPathComponent("state"))
        let policy = try DevicePolicy(name: "Test", executor: writableDirectory(base))
        for await event in try await bridge.start(policy: policy) {
            switch event {
            case .confirm(let grant):
                try await bridge.respond(to: grant.grantId, allow: true)
            case .online:
                let deadline = ContinuousClock.now + .seconds(1)
                while await !script.steps.isEmpty, ContinuousClock.now < deadline { await Task.yield() }
                #expect(await script.steps.isEmpty)
                let start = ContinuousClock.now
                await bridge.stop()
                await bridge.stop()
                #expect(start.duration(to: .now) < .seconds(2))
            case .failed(let error): Issue.record("Stop failed \(error)")
            default: break
            }
        }
        #expect(await script.closed == 1)
    }
}

@Test func serverValidationAndWireKeys() throws {
    for address in [
        "http://example.com", "http://127.0.0.1.example.com", "https://user@host", "https://host/path",
        "https://host/?token=bad", "https://host/#test",
    ] {
        let url = try #require(URL(string: address))
        #expect(throws: DeviceFailure.invalidServer) { try DeviceBridge(server: url) }
    }
    let data = try JSONSerialization.data(withJSONObject: [
        "tool": "device_press", "operation_id": UUID().uuidString,
        "expires_at": Date().ISO8601Format(), "arguments": ["snapshot_id": "one", "element_id": "button"],
    ])
    let op = try Reply(status: 200, data: data, loginCookie: nil).decode(DeviceOperation.self)
    #expect(op.arguments == ["snapshot_id": "one", "element_id": "button"])
}
