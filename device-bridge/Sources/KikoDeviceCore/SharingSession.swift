import Foundation

private struct Message: Decodable {
    enum Kind: String, Decodable { case operation, cancel }
    let kind: Kind
    let operationId: String?
}

private struct Completion: Encodable, Sendable {
    var status: String
    var result: DeviceResult?
    var errorCode: String?

    static func failure(_ code: String) -> Self { .init(status: "failed", errorCode: code) }
}

extension DeviceFailure {
    var transient: Bool {
        switch self {
        case .unavailable: return true
        case .server(let status, _, _): return [408, 429, 502, 503, 504].contains(status)
        default: return false
        }
    }

    func backoff(attempt: Int) async throws {
        let delay: Int
        if case .server(429, _, _) = self {
            delay = 5_000
        } else {
            delay = min(5_000, 200 << attempt)
        }
        try await Task.sleep(for: .milliseconds(delay + Int.random(in: 0...150)))
    }
}

struct SharingSession: Sendable {
    let transport: any Transport
    let grant: DeviceGrant
    let auth: Auth
    let executor: any DeviceExecutor
    let sink: AsyncStream<DeviceEvent>.Continuation
    private var base: String { "device-grants/\(grant.grantId)" }

    func close() async {
        _ = try? await transport.request("\(base)/close", auth: auth, timeout: 2)
    }

    private func activate() async throws {
        for attempt in 0...3 {
            try Task.checkCancellation()
            guard grant.expiresAt > Date() else { throw DeviceFailure.expired }
            do {
                _ = try await transport.request("\(base)/activate", auth: auth)
                return
            } catch let error as DeviceFailure {
                guard error.transient, attempt < 3 else { throw error }
                sink.yield(.reconnecting(attempt: attempt + 1))
                try await error.backoff(attempt: attempt)
            }
        }
    }

    func serve(ledger: ReceiptLedger) async throws {
        try await activate()
        sink.yield(.online(grant))
        var history = [String: (DeviceOperation, Completion)]()
        var retries = 0
        var uncertain = false
        while grant.expiresAt > Date() {
            try Task.checkCancellation()
            let reply: Reply
            do {
                reply = try await transport.request(
                    "\(base)/poll", auth: auth,
                    timeout: min(grant.expiresAt.timeIntervalSinceNow, 15),
                    expecting: [200, 204])
                if retries > 0 {
                    sink.yield(.online(grant))
                    retries = 0
                }
            } catch let error as DeviceFailure {
                if case .server(410, "grant_closed", _) = error { return }
                guard error.transient || isPollConflict(error), retries < 8 else { throw error }
                retries += 1
                sink.yield(.reconnecting(attempt: retries))
                try await error.backoff(attempt: retries)
                continue
            }
            if reply.status == 204 { continue }
            let message = try reply.decode(Message.self)
            if message.kind == .cancel {
                if message.operationId == nil { return }
                continue
            }
            let operation = try reply.decode(DeviceOperation.self)
            let id = operation.operationId
            guard UUID(uuidString: id) != nil else { throw DeviceFailure.invalidResponse }
            if let (original, receipt) = history[id] {
                guard operation == original else { throw DeviceFailure.invalidResponse }
                try await deliver(receipt, id: id)
                continue
            }
            // A grant cannot evict earlier receipts to create space for new side effects.
            guard history.count < 256 else { throw DeviceFailure.denied }
            let receipt: Completion
            do {
                receipt = try await dispatch(operation, ledger: ledger, uncertain: uncertain)
            } catch DeviceFailure.server(409, "operation_inactive", _) {
                // The caller cancelled while the offer was in flight. The server has the final receipt.
                sink.yield(.completed(id: id, status: "cancelled", errorCode: "operation_inactive"))
                continue
            }
            if receipt.status == "unknown" { uncertain = true }
            history[id] = (operation, receipt)
            try await deliver(receipt, id: id)
            sink.yield(.completed(id: id, status: receipt.status, errorCode: receipt.errorCode))
        }
        throw DeviceFailure.expired
    }

    private func isPollConflict(_ error: DeviceFailure) -> Bool {
        if case .server(409, "poll_in_progress", _) = error { return true }
        return false
    }

    private func dispatch(_ op: DeviceOperation, ledger: ReceiptLedger, uncertain: Bool) async throws -> Completion {
        try Task.checkCancellation()
        guard grant.expiresAt > Date(), op.expiresAt > Date() else { return .failure("expired") }
        if uncertain && !["device_read_text", "device_window_snapshot"].contains(op.tool) {
            return .failure("outcome_unknown")
        }
        do { try executor.validate(op) } catch let error as ActionFailure { return .failure(error.rawValue) } catch {
            return .failure("invalid_arguments")
        }
        let path = "\(base)/operations/\(op.operationId)/start"
        do {
            _ = try await transport.request(path, auth: auth, timeout: 2)
        } catch let error as DeviceFailure {
            // No local work has started, even if the grant response is lost.
            guard error.transient else { throw error }
            return .failure("device_unavailable")
        }
        try Task.checkCancellation()
        guard grant.expiresAt > Date(), op.expiresAt > Date() else { return .failure("expired") }
        try ledger.append(op, status: "started")
        sink.yield(.executing(id: op.operationId, tool: op.tool))
        let receipt: Completion
        do {
            receipt = try await withThrowingTaskGroup(of: DeviceResult.self) { tasks in
                tasks.addTask {
                    try Task.checkCancellation()
                    return try await executor.execute(op)
                }
                tasks.addTask { try await monitor(op) }
                defer { tasks.cancelAll() }
                guard let result = try await tasks.next() else { throw DeviceFailure.cancelled }
                return Completion(status: "succeeded", result: result)
            }
        } catch let failure as ActionFailure where failure != .unknown {
            receipt = .failure(failure.rawValue)
        } catch {
            // A cancelled click or file creation may already have happened.
            if ["device_read_text", "device_run_action", "device_window_snapshot"].contains(op.tool) {
                receipt = Completion(status: "cancelled", errorCode: "cancelled")
            } else {
                receipt = Completion(status: "unknown", errorCode: "outcome_unknown")
            }
        }
        try ledger.append(op, status: receipt.status)
        return receipt
    }

    private func monitor(_ operation: DeviceOperation) async throws -> DeviceResult {
        let expires = min(grant.expiresAt, operation.expiresAt)
        while expires > Date() {
            try await Task.sleep(for: .seconds(max(0, min(1, expires.timeIntervalSinceNow))))
            guard expires > Date() else { break }
            let reply = try await transport.request(
                "\(base)/poll", auth: auth,
                body: ["operation_id": operation.operationId],
                timeout: min(1.8, max(0.01, expires.timeIntervalSinceNow)),
                expecting: [200, 204])
            if reply.status != 204 { throw DeviceFailure.cancelled }
        }
        throw DeviceFailure.expired
    }

    private func deliver(_ receipt: Completion, id: String) async throws {
        let path = "\(base)/operations/\(id)/complete"
        for attempt in 0...3 {
            try Task.checkCancellation()
            do {
                _ = try await transport.request(path, auth: auth, body: receipt, timeout: 2)
                return
            } catch DeviceFailure.server(409, "operation_inactive", _) {
                return
            } catch DeviceFailure.server(409, "receipt_conflict", _)
                where ["cancelled", "failed"].contains(receipt.status)
            {
                // A server-side cancellation won the race with a failed local validation or interrupted read.
                return
            } catch let error as DeviceFailure {
                guard error.transient, attempt < 3 else { throw error }
                try await error.backoff(attempt: attempt)
            }
        }
    }
}
