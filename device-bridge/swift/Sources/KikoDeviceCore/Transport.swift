import Foundation

#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

struct Reply: Sendable {
    let status: Int
    let data: Data
    let loginCookie: String?

    func decode<T: Decodable>(_ type: T.Type) throws -> T {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .custom { decoder in
            let value = try decoder.singleValueContainer().decode(String.self)
            let formatter = ISO8601DateFormatter()
            if let date = formatter.date(from: value) { return date }
            formatter.formatOptions.insert(.withFractionalSeconds)
            guard let date = formatter.date(from: value) else { throw DeviceFailure.invalidResponse }
            return date
        }
        do { return try decoder.decode(type, from: data) } catch { throw DeviceFailure.invalidResponse }
    }
}

enum Auth: Sendable {
    case pairing
    case login
    case device(String)
    case user(String)
}

struct Empty: Encodable {}

protocol Transport: Sendable {
    func call(_ path: String, auth: Auth, body: Data, timeout: TimeInterval) async throws -> Reply
}

extension Transport {
    func request(
        _ path: String, auth: Auth, body: some Encodable = Empty(), timeout: TimeInterval = 5,
        expecting: Set<Int> = [204]
    ) async throws -> Reply {
        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        // Retried receipts must have the same byte representation.
        encoder.outputFormatting = [.sortedKeys]
        let reply = try await call(path, auth: auth, body: encoder.encode(body), timeout: timeout)
        guard expecting.contains(reply.status) else { throw DeviceFailure.invalidResponse }
        return reply
    }
}

private final class NoRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(
        _ session: URLSession, task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}

/// The user and device use independent credentials. Never inherit the host's cookie jar.
final class HTTPS: Transport {
    let server: URL
    private let session: URLSession

    init(server: URL) throws {
        guard let components = URLComponents(url: server, resolvingAgainstBaseURL: false),
            components.user == nil, components.password == nil,
            components.query == nil, components.fragment == nil,
            components.path.isEmpty || components.path == "/",
            let host = components.host?.lowercased(), !host.isEmpty,
            components.scheme == "https"
                || (components.scheme == "http" && ["localhost", "127.0.0.1", "::1", "[::1]"].contains(host))
        else { throw DeviceFailure.invalidServer }
        self.server = server
        let config = URLSessionConfiguration.ephemeral
        config.urlCache = nil
        config.httpCookieStorage = nil
        config.urlCredentialStorage = nil
        config.httpShouldSetCookies = false
        config.timeoutIntervalForResource = 20
        session = URLSession(configuration: config, delegate: NoRedirects(), delegateQueue: nil)
    }

    deinit { session.invalidateAndCancel() }

    func call(_ path: String, auth: Auth, body: Data, timeout: TimeInterval) async throws -> Reply {
        var req = URLRequest(url: server.appendingPathComponent("api/v1/\(path)"))
        req.httpMethod = path == "auth/session" ? "DELETE" : "POST"
        req.httpBody = body
        req.timeoutInterval = timeout
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("no-store", forHTTPHeaderField: "Cache-Control")
        switch auth {
        case .pairing: break
        case .login: req.setValue("1", forHTTPHeaderField: "X-CSRF-Protection")
        case .device(let token):
            guard Self.validToken(token) else { throw DeviceFailure.invalidResponse }
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        case .user(let value):
            guard Self.validToken(value) else { throw DeviceFailure.invalidPolicy }
            req.setValue("1", forHTTPHeaderField: "X-CSRF-Protection")
            req.setValue("kiko_session=\(value)", forHTTPHeaderField: "Cookie")
        }
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            try Task.checkCancellation()
            throw DeviceFailure.unavailable
        }
        guard let http = response as? HTTPURLResponse, data.count <= 512 * 1024 else {
            throw DeviceFailure.invalidResponse
        }
        guard (200..<300).contains(http.statusCode) else {
            let code = (try? JSONDecoder().decode(ErrorResponse.self, from: data))?.error.code ?? "request_failed"
            let id = http.value(forHTTPHeaderField: "X-Request-ID")
            throw DeviceFailure.server(status: http.statusCode, code: code, requestID: id)
        }
        var cookie: String?
        if case .login = auth, let raw = http.value(forHTTPHeaderField: "Set-Cookie") {
            cookie =
                HTTPCookie.cookies(withResponseHeaderFields: ["Set-Cookie": raw], for: server)
                .first { $0.name == "kiko_session" }?.value
        }
        return Reply(status: http.statusCode, data: data, loginCookie: cookie)
    }

    private static func validToken(_ value: String) -> Bool {
        !value.isEmpty && value.utf8.count <= 4096 && value.utf8.allSatisfy { (33...126).contains($0) && $0 != 59 }
    }
}

private struct ErrorResponse: Decodable {
    struct Details: Decodable { let code: String }
    let error: Details
}
