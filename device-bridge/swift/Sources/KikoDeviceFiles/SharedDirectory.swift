import Foundation
import KikoDeviceCore

#if os(macOS)
import Darwin
#else
import Glibc
#endif

/// A pinned root directory. Every component is opened relative to the already checked parent.
public final class SharedDirectory: DeviceExecutor {
    public let capabilities: Set<Capability>
    private let root: FileHandle
    private let rootURL: URL
    private let volume: dev_t
    private static let maxText = 32 * 1024

    public init(root url: URL, capabilities: Set<Capability> = [.read]) throws {
        guard url.isFileURL, !url.path.utf8.contains(0), !capabilities.isEmpty,
            capabilities.isSubset(of: [.read, .create, .countLines])
        else { throw DeviceFailure.invalidPolicy }
        let fd = open(url.path, O_RDONLY | O_NOFOLLOW | O_DIRECTORY | O_CLOEXEC)
        guard fd >= 0 else { throw ActionFailure.unsafePath }
        var info = stat()
        guard fstat(fd, &info) == 0 else {
            close(fd)
            throw ActionFailure.unsafePath
        }
        root = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        rootURL = url.resolvingSymlinksInPath().standardizedFileURL
        volume = info.st_dev
        self.capabilities = capabilities
    }

    public func validateLedgerLocation(_ directory: URL) throws {
        guard directory.isFileURL, !directory.path.utf8.contains(0) else { throw DeviceFailure.invalidPolicy }
        // resolvingSymlinksInPath() may leave the entire path unresolved if the leaf does not yet exist.
        var ancestor = directory
        var missing = [String]()
        while !FileManager.default.fileExists(atPath: ancestor.path) {
            guard ancestor.path != "/", !ancestor.lastPathComponent.isEmpty else { throw DeviceFailure.invalidPolicy }
            missing.append(ancestor.lastPathComponent)
            ancestor.deleteLastPathComponent()
        }
        var resolved = ancestor.resolvingSymlinksInPath()
        for part in missing.reversed() { resolved.appendPathComponent(part) }
        let components = resolved.standardizedFileURL.pathComponents.map { $0.lowercased() }
        let shared = rootURL.pathComponents.map { $0.lowercased() }
        guard !components.starts(with: shared), !shared.starts(with: components) else {
            throw DeviceFailure.invalidPolicy
        }
    }

    public func validate(_ operation: DeviceOperation) throws {
        let args = operation.arguments
        switch operation.tool {
        case "device_read_text" where capabilities.contains(.read):
            guard args.count == 1 else { throw ActionFailure.invalid }
        case "device_create_text" where capabilities.contains(.create):
            guard args.count == 2, let text = args["text"], !text.utf8.contains(0),
                text.utf8.count <= Self.maxText
            else { throw ActionFailure.invalid }
        case "device_run_action" where capabilities.contains(.countLines):
            guard args.count == 2, args["action"] == "count-lines" else { throw ActionFailure.invalid }
        default:
            throw ActionFailure.permission
        }
        guard let path = args["path"] else { throw ActionFailure.invalid }
        _ = try Self.parts(path)
    }

    private static func parts(_ path: String) throws -> [String] {
        guard path.utf8.count <= 1024, !path.contains("\\"),
            path.rangeOfCharacter(from: .controlCharacters) == nil
        else { throw ActionFailure.unsafePath }
        let parts = path.components(separatedBy: "/")
        guard !parts.isEmpty, parts.count <= 32,
            parts.allSatisfy({
                !$0.isEmpty && $0 != "." && $0 != ".." && $0.utf8.count <= 255
            })
        else { throw ActionFailure.unsafePath }
        return parts
    }

    public func execute(_ operation: DeviceOperation) async throws -> DeviceResult {
        try validate(operation)
        try operation.checkDeadline()
        guard let path = operation.arguments["path"] else { throw ActionFailure.invalid }
        var parts = try Self.parts(path)
        let leaf = parts.removeLast()
        var parent = root
        for name in parts {
            let fd = openat(parent.fileDescriptor, name, O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_DIRECTORY)
            guard fd >= 0 else { throw ActionFailure.unsafePath }
            parent = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
            var info = stat()
            guard fstat(fd, &info) == 0, info.st_dev == volume else { throw ActionFailure.unsafePath }
        }
        defer { withExtendedLifetime(parent) {} }
        try operation.checkDeadline()
        if let text = operation.arguments["text"] {
            return try create(parent: parent.fileDescriptor, leaf: leaf, path: path, text: text)
        }
        let file = try openFile(parent: parent.fileDescriptor, leaf: leaf)
        if operation.tool == "device_read_text" {
            return try readFile(file)
        }
        return try await countLines(file, operation: operation)
    }

    private func openFile(parent: Int32, leaf: String) throws -> FileHandle {
        var before = stat()
        guard fstatat(parent, leaf, &before, AT_SYMLINK_NOFOLLOW) == 0 else { throw ActionFailure.notFound }
        guard before.st_mode & S_IFMT == S_IFREG, before.st_nlink == 1, before.st_dev == volume else {
            throw ActionFailure.unsafePath
        }
        let fd = openat(parent, leaf, O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK)
        guard fd >= 0 else { throw ActionFailure.permission }
        let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        var after = stat()
        guard fstat(fd, &after) == 0, after.st_mode & S_IFMT == S_IFREG, after.st_nlink == 1,
            after.st_dev == volume, after.st_ino == before.st_ino
        else {
            throw ActionFailure.unsafePath
        }
        guard after.st_size <= 16 * 1024 * 1024 else { throw ActionFailure.tooLarge }
        return file
    }

    private func readFile(_ file: FileHandle) throws -> DeviceResult {
        var bytes = Data()
        while bytes.count <= Self.maxText {
            guard let chunk = try file.read(upToCount: Self.maxText + 1 - bytes.count), !chunk.isEmpty else { break }
            bytes.append(chunk)
        }
        let truncated = bytes.count > Self.maxText
        if truncated {
            // Avoid returning a partial UTF-8 code point on the cut.
            var end = Self.maxText
            while end > Self.maxText - 3 && bytes[end] & 0xc0 == 0x80 { end -= 1 }
            bytes.removeSubrange(end...)
        }
        guard !bytes.contains(0), let text = String(data: bytes, encoding: .utf8) else {
            throw ActionFailure.invalidText
        }
        return .text(text: text, truncated: truncated)
    }

    private func create(parent: Int32, leaf: String, path: String, text: String) throws -> DeviceResult {
        let fd = openat(parent, leaf, O_WRONLY | O_CLOEXEC | O_NOFOLLOW | O_CREAT | O_EXCL, mode_t(0o600))
        guard fd >= 0 else { throw errno == EEXIST ? ActionFailure.exists : ActionFailure.permission }
        let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        do {
            try file.write(contentsOf: Data(text.utf8))
            try file.synchronize()
            try file.close()
        } catch {
            // Exclusive creation has already happened. Never delete or retry on a partial write.
            throw ActionFailure.unknown
        }
        return .created(path: path, bytes: text.utf8.count)
    }

    private func countLines(_ input: FileHandle, operation: DeviceOperation) async throws -> DeviceResult {
        let command = Process()
        command.executableURL = URL(fileURLWithPath: "/usr/bin/wc")
        command.arguments = ["-l"]
        command.environment = [:]
        command.standardInput = input
        command.standardError = FileHandle.nullDevice
        let pipe = Pipe()
        command.standardOutput = pipe
        let deadline = ContinuousClock.now + .seconds(3)
        try operation.checkDeadline()
        do { try command.run() } catch { throw ActionFailure.command }
        do {
            while command.isRunning {
                try operation.checkDeadline()
                guard ContinuousClock.now < deadline else { throw ActionFailure.timeout }
                try await Task.sleep(for: .milliseconds(20))
            }
        } catch {
            if command.isRunning { command.terminate() }
            command.waitUntilExit()
            throw error
        }
        guard command.terminationReason == .exit, command.terminationStatus == 0,
            let data = try pipe.fileHandleForReading.read(upToCount: 64),
            let count = Int(String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)),
            count >= 0
        else { throw ActionFailure.command }
        return .count(lines: count)
    }
}
