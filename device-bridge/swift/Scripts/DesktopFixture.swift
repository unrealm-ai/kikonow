// Run from Terminal using swift Scripts/DesktopFixture.swift.
import AppKit

@MainActor
final class Form: NSObject, NSApplicationDelegate {
    let window = NSWindow(
        contentRect: NSRect(x: 0, y: 0, width: 420, height: 200),
        styleMask: [.titled, .closable], backing: .buffered, defer: false)
    let input = NSTextField(string: "")
    let output = NSTextField(labelWithString: "")

    func applicationDidFinishLaunching(_ notification: Notification) {
        let chinese = Locale.preferredLanguages.first?.hasPrefix("zh") ?? true
        window.title = chinese ? "Kiko 设备测试表单" : "Kiko Device Test Form"
        window.isReleasedWhenClosed = false
        let button = NSButton(title: chinese ? "回显" : "Echo", target: self, action: #selector(echo))
        input.placeholderString = chinese ? "输入测试短句" : "Enter a test phrase"
        input.setAccessibilityLabel(chinese ? "输入" : "Input")
        output.setAccessibilityLabel(chinese ? "结果" : "Result")
        input.frame = NSRect(x: 24, y: 138, width: 372, height: 28)
        button.frame = NSRect(x: 20, y: 80, width: 100, height: 32)
        output.frame = NSRect(x: 24, y: 22, width: 372, height: 40)
        for control in [input, button, output] { window.contentView?.addSubview(control) }
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    @objc func echo() { output.stringValue = input.stringValue }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    let form = Form()
    app.setActivationPolicy(.regular)
    app.delegate = form
    withExtendedLifetime(form) { app.run() }
}
