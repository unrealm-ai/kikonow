import Foundation

#if os(macOS)
import Darwin
#else
import Glibc
#endif

/// Append-only, one process-local grant per file. Never includes input, output, paths, or credentials.
struct ReceiptLedger: Sendable {
    static var defaultDirectory: URL {
        let manager = FileManager.default
        let support =
            manager.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? manager.homeDirectoryForCurrentUser.appendingPathComponent(".local/share", isDirectory: true)
        return support.appendingPathComponent("kiko-device", isDirectory: true)
    }
    let file: FileHandle

    init(directory: URL, grantID: String) throws {
        guard directory.isFileURL, !directory.path.utf8.contains(0), let grant = UUID(uuidString: grantID)
        else { throw DeviceFailure.ledgerUnavailable }
        do {
            try FileManager.default.createDirectory(
                at: directory, withIntermediateDirectories: true,
                attributes: [.posixPermissions: 0o700])
        } catch { throw DeviceFailure.ledgerUnavailable }
        let parent = open(directory.path, O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC | O_RDONLY)
        guard parent >= 0 else { throw DeviceFailure.ledgerUnavailable }
        defer { close(parent) }
        var info = stat()
        guard fstat(parent, &info) == 0, info.st_uid == getuid(), info.st_mode & 0o077 == 0 else {
            throw DeviceFailure.ledgerUnavailable
        }
        let fd = openat(
            parent, "\(grant.uuidString).receipts", O_CREAT | O_EXCL | O_CLOEXEC | O_NOFOLLOW | O_WRONLY,
            mode_t(0o600))
        guard fd >= 0 else { throw DeviceFailure.ledgerUnavailable }
        file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    }

    func append(_ operation: DeviceOperation, status: String) throws {
        do {
            let record = [
                "time": Date().ISO8601Format(),
                "operation_id": operation.operationId,
                "tool": operation.tool,
                "status": status,
            ]
            var row = try JSONEncoder().encode(record)
            row.append(10)
            try file.write(contentsOf: row)
            try file.synchronize()
        } catch {
            throw DeviceFailure.ledgerUnavailable
        }
    }
}
