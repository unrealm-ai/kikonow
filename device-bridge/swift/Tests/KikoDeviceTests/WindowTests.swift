#if os(macOS)
import AppKit
import KikoDeviceCore
@testable import KikoDeviceMac
import Testing

/// Real, private AppKit controls. The test driver never asks for access to another process.
@MainActor
private final class LocalForm: NSObject, WindowDriver {
    let field = NSTextField(string: "")
    let output = NSTextField(labelWithString: "")
    lazy var button = NSButton(title: "Echo", target: self, action: #selector(echo))
    var active = true
    var presses = 0
    @objc func echo() {
        output.stringValue = field.stringValue
        presses += 1
    }
    func verify() throws {
        guard active else { throw ActionFailure.wrongWindow }
    }
    func observe(_ operation: DeviceOperation) async throws -> [WindowElement] {
        let fieldCell = try #require(field.cell)
        let buttonCell = try #require(button.cell)
        let outputCell = try #require(output.cell)
        return [
            WindowElement(
                id: "edit", role: fieldCell.accessibilityRole()?.rawValue ?? "", label: "Input",
                value: fieldCell.accessibilityValue() as? String, actions: ["set_text"]),
            WindowElement(
                id: "echo", role: buttonCell.accessibilityRole()?.rawValue ?? "", label: "Echo",
                value: nil, actions: ["press"]),
            WindowElement(
                id: "out", role: outputCell.accessibilityRole()?.rawValue ?? "", label: "Output",
                value: outputCell.accessibilityValue() as? String, actions: []),
        ]
    }
    func perform(_ element: WindowElement, operation: DeviceOperation) throws {
        if element.elementId == "edit", let text = operation.arguments["text"] {
            field.cell?.setAccessibilityValue(text)
        } else if element.elementId == "echo" {
            _ = button.cell?.accessibilityPerformPress()
        } else {
            throw ActionFailure.permission
        }
    }
}

@Test @MainActor func desktopControlsAndFocus() async throws {
    _ = NSApplication.shared
    let form = LocalForm()
    let window = SharedWindow(title: "Test", driver: form)
    func snapshot() async throws -> (String, [WindowElement]) {
        guard case .snapshot(let id, let elements) = try await window.execute(op("window_snapshot", [:])) else {
            throw DeviceFailure.invalidResponse
        }
        return (id, elements)
    }
    let (first, elements) = try await snapshot()
    #expect(elements.map(\.role) == ["AXTextField", "AXButton", "AXStaticText"])
    let phrase = UUID().uuidString
    let edit = op("set_text", ["snapshot_id": first, "element_id": "edit", "text": phrase])
    #expect(try await window.execute(edit) == .ok)
    await #expect(throws: ActionFailure.stale) { try await window.execute(edit) }
    let (second, _) = try await snapshot()
    let click = op("press", ["snapshot_id": second, "element_id": "echo"])
    #expect(try await window.execute(click) == .ok)
    await #expect(throws: ActionFailure.stale) { try await window.execute(click) }
    let (third, result) = try await snapshot()
    #expect(result.last?.value == phrase)
    form.active = false
    let changed = op("press", ["snapshot_id": third, "element_id": "echo"])
    await #expect(throws: ActionFailure.wrongWindow) { try await window.execute(changed) }
    form.active = true
    await #expect(throws: ActionFailure.stale) { try await window.execute(changed) }
    #expect(form.presses == 1)
}

@Test @MainActor func noTrustDoesNotOpenWindowPicker() throws {
    if !AXIsProcessTrusted() {
        #expect(throws: ActionFailure.permission) { try SharedWindow.choices() }
    }
}
#endif
