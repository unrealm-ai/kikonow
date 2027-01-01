#if os(macOS)
import AppKit
import KikoDeviceCore

@MainActor
protocol WindowDriver: AnyObject {
    func verify() throws
    func observe(_ operation: DeviceOperation) async throws -> [WindowElement]
    func perform(_ element: WindowElement, operation: DeviceOperation) throws
}

/// A window is chosen locally. No process identifier or global mouse coordinates enter the tool surface.
@MainActor
public final class SharedWindow: DeviceExecutor {
    public nonisolated let capabilities: Set<Capability> = [.window]
    public let title: String
    private let driver: any WindowDriver
    private var snapshot: (id: String, elements: [WindowElement], expires: ContinuousClock.Instant)?
    private var executing = false

    init(title: String, driver: any WindowDriver) {
        self.title = title
        self.driver = driver
    }

    public static func choices() throws -> [SharedWindow] {
        try AccessibilityDriver.windows()
    }

    public nonisolated func validate(_ operation: DeviceOperation) throws {
        let args = operation.arguments
        switch operation.tool {
        case "device_window_snapshot":
            guard args.isEmpty else { throw ActionFailure.invalid }
            return
        case "device_set_text":
            guard args.count == 3, let text = args["text"], text.utf8.count <= 4096, !text.utf8.contains(0)
            else { throw ActionFailure.invalid }
        case "device_press":
            guard args.count == 2 else { throw ActionFailure.invalid }
        default: throw ActionFailure.permission
        }
        guard let id = args["element_id"], let snapshot = args["snapshot_id"],
            !id.isEmpty, !snapshot.isEmpty, id.utf8.count <= 128, snapshot.utf8.count <= 128
        else {
            throw ActionFailure.invalid
        }
    }

    public func execute(_ operation: DeviceOperation) async throws -> DeviceResult {
        try validate(operation)
        guard !executing else { throw ActionFailure.unavailable }
        executing = true
        defer { executing = false }
        let previous = snapshot
        snapshot = nil
        try operation.checkDeadline()
        try driver.verify()
        if operation.tool == "device_window_snapshot" {
            let elements = try await driver.observe(operation)
            try operation.checkDeadline()
            try driver.verify()
            let id = UUID().uuidString
            snapshot = (id, elements, .now + .seconds(30))
            return .snapshot(id: id, elements: elements)
        }
        let args = operation.arguments
        guard let previous, previous.id == args["snapshot_id"], previous.expires > .now,
            let target = previous.elements.first(where: { $0.elementId == args["element_id"] }),
            target.actions.contains(operation.tool == "device_press" ? "press" : "set_text")
        else { throw ActionFailure.stale }
        try operation.checkDeadline()
        try driver.perform(target, operation: operation)
        return .ok
    }
}
#endif
