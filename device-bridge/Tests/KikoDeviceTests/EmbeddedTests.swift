import Foundation
import KikoDeviceCore
import KikoDeviceFiles
import Testing

// Driven by TestSwiftDeviceBridgeEndToEnd. This host imports only public APIs.
// A private, short-lived fixture supplies a loopback-only test login.
@Test(.enabled(if: ProcessInfo.processInfo.environment["KIKO_DEVICE_EMBEDDED_FIXTURE"] != nil))
func embeddedLoginSharesOnlyThisWorkspace() async throws {
    struct Login: Decodable {
        let server: URL
        let workspace: String
        let cookie: String
    }
    let path = try #require(ProcessInfo.processInfo.environment["KIKO_DEVICE_EMBEDDED_FIXTURE"])
    let location = URL(fileURLWithPath: path)
    let base = location.deletingLastPathComponent()
    let login = try JSONDecoder().decode(Login.self, from: Data(contentsOf: location))
    try #require(login.server.host == "127.0.0.1")
    let owner = try DeviceOwner(server: login.server, workspaceId: login.workspace, sessionCookie: login.cookie)
    let files = try SharedDirectory(root: base.appendingPathComponent("shared"))
    let policy = try DevicePolicy(name: "Embedded", executor: files)
    let bridge = try DeviceBridge(server: login.server, ledgerDirectory: base.appendingPathComponent("ledger"))
    var reads = 0
    for await event in try await bridge.start(policy: policy, owner: owner) {
        switch event {
        case .pairing:
            Issue.record("A signed-in host should pair without exposing a code")
            await bridge.stop()
        case .confirm(let grant):
            let valid = grant.mode == .any && grant.workspaceId == login.workspace && grant.capabilities == [.read]
            #expect(valid)
            try await bridge.respond(to: grant.grantId, allow: valid)
        case .completed(_, let status, _):
            #expect(status == "succeeded")
            reads += 1
        case .failed(let failure):
            throw failure
        default:
            break
        }
    }
    await bridge.stop()
    #expect(reads == 2)
}
