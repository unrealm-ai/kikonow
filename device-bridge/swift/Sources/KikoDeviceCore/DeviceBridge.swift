import Foundation

private struct PairingRequest: Encodable {
    let protocolVersion = "v1"
    let name: String
    let agentId: String?
    let capabilities: [Capability]
    let environment = DeviceEnvironment()
}

private struct Pairing: Decodable {
    let deviceCode: String
    let userCode: String
    let interval: Int
    let expiresAt: Date
}

private struct Credential: Decodable { let token: String }

/// Start once per local sharing decision. The caller must stop sharing on logout.
public actor DeviceBridge {
    private let server: URL
    private let transport: any Transport
    private let directory: URL
    private var active: Task<Void, Never>?
    private var pending: (id: String, answer: AsyncStream<Bool>.Continuation)?

    public init(server: URL, ledgerDirectory: URL? = nil) throws {
        self.server = server
        self.transport = try HTTPS(server: server)
        self.directory = ledgerDirectory ?? ReceiptLedger.defaultDirectory
    }

    init(transport: any Transport, server: URL, ledgerDirectory: URL) {
        self.server = server
        self.transport = transport
        self.directory = ledgerDirectory
    }

    /// With an authenticated owner, pairing happens inside the host app. Local approval is still required.
    public func start(policy: DevicePolicy, owner: DeviceOwner? = nil) throws -> AsyncStream<DeviceEvent> {
        guard active == nil else { throw DeviceFailure.alreadyRunning }
        guard owner == nil || owner?.server == server else { throw DeviceFailure.invalidPolicy }
        try policy.executor.validateLedgerLocation(directory)
        let (stream, sink) = AsyncStream.makeStream(of: DeviceEvent.self, bufferingPolicy: .bufferingNewest(64))
        let task = Task {
            await run(policy: policy, owner: owner, sink: sink)
            active = nil
            sink.yield(.stopped)
            sink.finish()
        }
        active = task
        sink.onTermination = { _ in task.cancel() }
        return stream
    }

    public func respond(to requestID: String, allow: Bool) throws {
        guard let request = pending, request.id == requestID else { throw DeviceFailure.invalidOperation }
        pending = nil
        request.answer.yield(allow)
        request.answer.finish()
    }

    public func stop() async {
        active?.cancel()
        pending?.answer.finish()
        await active?.value
    }

    private func confirm(_ grant: DeviceGrant, sink: AsyncStream<DeviceEvent>.Continuation) async throws {
        try Task.checkCancellation()
        let (answers, continuation) = AsyncStream.makeStream(of: Bool.self)
        pending = (grant.grantId, continuation)
        let limit = min(grant.expiresAt.timeIntervalSinceNow, 90)
        guard limit > 0 else {
            pending = nil
            throw DeviceFailure.expired
        }
        let timer = Task {
            try await Task.sleep(for: .seconds(limit))
            continuation.finish()
        }
        defer {
            timer.cancel()
            pending = nil
        }
        sink.yield(.confirm(grant))
        for await answer in answers {
            if answer { return }
            throw DeviceFailure.denied
        }
        throw DeviceFailure.expired
    }

    private func enroll(
        policy: DevicePolicy, owner: DeviceOwner?, sink: AsyncStream<DeviceEvent>.Continuation
    ) async throws -> (DeviceGrant, String) {
        let requested = policy.executor.capabilities.sorted { $0.rawValue < $1.rawValue }
        let request = PairingRequest(name: policy.name, agentId: policy.agentId, capabilities: requested)
        let pairing = try await transport.request("device-pairings", auth: .pairing, body: request, expecting: [201])
            .decode(Pairing.self)
        var approved: DeviceGrant?
        if let owner {
            approved = try await owner.authorize(userCode: pairing.userCode, agentId: policy.agentId)
        } else {
            sink.yield(.pairing(code: pairing.userCode, expiresAt: pairing.expiresAt))
        }
        var retries = 0
        while pairing.expiresAt > Date() {
            try Task.checkCancellation()
            let reply: Reply
            do {
                reply = try await transport.request(
                    "device-pairings/exchange", auth: .device(pairing.deviceCode),
                    expecting: [200, 202])
                retries = 0
            } catch let error as DeviceFailure {
                // A consumed or expired code is terminal. Never begin a new pairing in the background.
                guard error.transient, retries < 3 else { throw error }
                retries += 1
                sink.yield(.reconnecting(attempt: retries))
                try await error.backoff(attempt: retries)
                continue
            }
            if reply.status == 202 {
                try await Task.sleep(for: .seconds(max(1, min(10, pairing.interval))))
                continue
            }
            let grant = try reply.decode(DeviceGrant.self)
            guard UUID(uuidString: grant.grantId) != nil,
                approved == nil || approved?.grantId == grant.grantId,
                owner == nil || owner?.workspaceId == grant.workspaceId,
                grant.mode == .any ? grant.agentId == nil : grant.agentId.flatMap(UUID.init(uuidString:)) != nil,
                policy.agentId == nil || grant.agentId == policy.agentId,
                Set(grant.capabilities) == policy.executor.capabilities
            else { throw DeviceFailure.denied }
            return (grant, try reply.decode(Credential.self).token)
        }
        throw DeviceFailure.expired
    }

    private func run(policy: DevicePolicy, owner: DeviceOwner?, sink: AsyncStream<DeviceEvent>.Continuation) async {
        var session: SharingSession?
        do {
            let (grant, token) = try await enroll(policy: policy, owner: owner, sink: sink)
            let connected = SharingSession(
                transport: transport, grant: grant, auth: .device(token),
                executor: policy.executor, sink: sink)
            session = connected
            try await confirm(grant, sink: sink)
            try Task.checkCancellation()
            let ledger = try ReceiptLedger(directory: directory, grantID: grant.grantId)
            try policy.executor.validateLedgerLocation(directory)
            try await connected.serve(ledger: ledger)
        } catch {
            if !Task.isCancelled { sink.yield(.failed(error as? DeviceFailure ?? .unavailable)) }
        }
        // Let close run even when the active task has been cancelled locally.
        if let session { await Task.detached { await session.close() }.value }
    }
}
