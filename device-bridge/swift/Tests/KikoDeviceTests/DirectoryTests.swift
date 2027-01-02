import Foundation
import KikoDeviceCore
import KikoDeviceFiles
import Testing

func withDirectory(_ body: (URL) async throws -> Void) async throws {
    let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: directory) }
    try await body(directory)
}

func op(_ name: String, _ args: [String: String], expiry: TimeInterval = 5) -> DeviceOperation {
    DeviceOperation(
        id: UUID().uuidString, tool: "device_" + name, arguments: args,
        expiresAt: Date().addingTimeInterval(expiry))
}

@Test func realCommandAndCreate() async throws {
    try await withDirectory { url in
        let directory = try SharedDirectory(root: url, capabilities: [.create, .read, .countLines])
        let path = "demo ;$(literal).txt"
        let text = "一\n二\n三\n"
        let create = op("create_text", ["path": path, "text": text])
        #expect(try await directory.execute(create) == .created(path: path, bytes: text.utf8.count))
        #expect(try await directory.execute(op("read_text", ["path": path])) == .text(text: text, truncated: false))
        #expect(
            try await directory.execute(op("run_action", ["path": path, "action": "count-lines"])) == .count(lines: 3))
        await #expect(throws: ActionFailure.exists) { try await directory.execute(create) }
        await #expect(throws: ActionFailure.invalid) {
            try await directory.execute(op("run_action", ["path": path, "action": "count-lines", "args": "--version"]))
        }
    }
}

@Test func rejectsEscapesAndLinks() async throws {
    try await withDirectory { base in
        let root = base.appendingPathComponent("root")
        let fm = FileManager.default
        try fm.createDirectory(at: root, withIntermediateDirectories: false)
        let secret = base.appendingPathComponent("secret")
        try Data("test-only".utf8).write(to: secret)
        try fm.createSymbolicLink(at: root.appendingPathComponent("sym"), withDestinationURL: base)
        try fm.linkItem(at: secret, to: root.appendingPathComponent("link"))
        try fm.createSymbolicLink(at: root.appendingPathComponent("file"), withDestinationURL: secret)
        let directory = try SharedDirectory(root: root, capabilities: [.read, .create])
        #expect(throws: DeviceFailure.invalidPolicy) {
            try directory.validateLedgerLocation(root.appendingPathComponent("receipts"))
        }
        try fm.createSymbolicLink(at: base.appendingPathComponent("alias"), withDestinationURL: root)
        #expect(throws: DeviceFailure.invalidPolicy) {
            try directory.validateLedgerLocation(base.appendingPathComponent("alias/receipts"))
        }
        for path in [
            "/secret", "../secret", "./secret", "sym/secret", "file", "link", "a//b", "x\u{0}y", "a\\..\\b", "",
        ] {
            await #expect(throws: ActionFailure.unsafePath) {
                try await directory.execute(op("read_text", ["path": path]))
            }
        }
        for path in ["../new", "sym/new"] {
            await #expect(throws: ActionFailure.unsafePath) {
                try await directory.execute(op("create_text", ["path": path, "text": "test"]))
            }
        }
        #expect(!fm.fileExists(atPath: base.appendingPathComponent("new").path))
        #expect(try String(contentsOf: secret, encoding: .utf8) == "test-only")
    }
}

@Test func boundedUTF8AndPermissions() async throws {
    try await withDirectory { root in
        let dir = try SharedDirectory(root: root)
        let path = "text"
        let file = root.appendingPathComponent(path)
        let text = String(repeating: "a", count: 32767)
        try Data((text + "🙂").utf8).write(to: file)
        #expect(try await dir.execute(op("read_text", ["path": path])) == .text(text: text, truncated: true))
        try Data([0xC0, 0xAF]).write(to: file)
        await #expect(throws: ActionFailure.invalidText) { try await dir.execute(op("read_text", ["path": path])) }
        await #expect(throws: ActionFailure.permission) {
            try await dir.execute(op("create_text", ["path": path, "text": "test"]))
        }
        await #expect(throws: ActionFailure.permission) {
            try await dir.execute(op("run_action", ["path": path, "action": "count-lines"]))
        }
        await #expect(throws: DeviceFailure.expired) {
            try await dir.execute(op("read_text", ["path": path], expiry: -3))
        }
    }
}

@Test func concurrentExclusiveCreate() async throws {
    try await withDirectory { root in
        let directory = try SharedDirectory(root: root, capabilities: [.create])
        try await withThrowingTaskGroup(of: Bool.self) { tasks in
            for n in 0..<100 {
                tasks.addTask {
                    do {
                        _ = try await directory.execute(op("create_text", ["path": "unique", "text": String(n)]))
                        return true
                    } catch ActionFailure.exists { return false }
                }
            }
            var winners = 0
            for try await success in tasks where success { winners += 1 }
            #expect(winners == 1)
        }
    }
}
