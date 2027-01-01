#if os(macOS) && DEBUG
import AppKit
import KikoDeviceCore

/// An isolated echo form for real server tests without Accessibility access to any other app.
@MainActor
package final class DemoWindow: NSObject, NSWindowDelegate, WindowDriver {
    private let window = NSPanel(
        contentRect: NSRect(x: 0, y: 0, width: 420, height: 200),
        styleMask: [.titled, .closable, .nonactivatingPanel], backing: .buffered, defer: false)
    private let field = NSTextField(string: "")
    private let output = NSTextField(labelWithString: "")
    private lazy var button = NSButton(title: "", target: self, action: #selector(echo))
    private let bridge: DeviceBridge
    private var closed = false

    package static func make(english: Bool, bridge: DeviceBridge) -> SharedWindow {
        let form = DemoWindow(english: english, bridge: bridge)
        return SharedWindow(title: form.window.title, driver: form)
    }

    private init(english: Bool, bridge: DeviceBridge) {
        self.bridge = bridge
        super.init()
        window.isReleasedWhenClosed = false
        window.hidesOnDeactivate = false
        window.becomesKeyOnlyIfNeeded = true
        field.isEditable = false
        field.isSelectable = false
        window.delegate = self
        window.title = english ? "Kiko Device Test Form" : "Kiko 设备测试表单"
        field.placeholderString = english ? "Waiting for the device to enter text" : "等待设备填写测试文本"
        field.setAccessibilityLabel(english ? "Input" : "输入")
        output.setAccessibilityLabel(english ? "Result" : "结果")
        button.title = english ? "Echo" : "回显"
        field.frame = NSRect(x: 24, y: 138, width: 372, height: 28)
        button.frame = NSRect(x: 20, y: 80, width: 100, height: 32)
        output.frame = NSRect(x: 24, y: 22, width: 372, height: 40)
        for control in [field, button, output] { window.contentView?.addSubview(control) }
        window.center()
        window.orderFront(nil)
    }

    @objc private func echo() { output.stringValue = field.stringValue }

    package func windowWillClose(_ notification: Notification) {
        closed = true
        Task { await bridge.stop() }
    }

    func verify() throws {
        guard !closed, window.isVisible else { throw ActionFailure.wrongWindow }
    }

    func observe(_ operation: DeviceOperation) async throws -> [WindowElement] {
        guard field.stringValue.utf8.count <= 4096 else { throw ActionFailure.invalid }
        return [
            WindowElement(
                id: "input", role: "AXTextField", label: field.accessibilityLabel() ?? "",
                value: field.stringValue, actions: ["set_text"]),
            WindowElement(id: "echo", role: "AXButton", label: button.title, value: nil, actions: ["press"]),
            WindowElement(
                id: "result", role: "AXStaticText", label: output.accessibilityLabel() ?? "",
                value: output.stringValue, actions: []),
        ]
    }

    func perform(_ element: WindowElement, operation: DeviceOperation) throws {
        switch element.elementId {
        case "input":
            guard let text = operation.arguments["text"], field.stringValue == element.value else {
                throw ActionFailure.stale
            }
            field.stringValue = text
        case "echo":
            button.performClick(nil)
        default:
            throw ActionFailure.permission
        }
    }
}
#endif
