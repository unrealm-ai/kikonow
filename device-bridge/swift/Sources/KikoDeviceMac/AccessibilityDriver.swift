#if os(macOS)
import AppKit
import ApplicationServices
import KikoDeviceCore

@MainActor
extension AXUIElement {
    fileprivate func value(_ key: String) -> CFTypeRef? {
        var result: CFTypeRef?
        guard AXUIElementCopyAttributeValue(self, key as CFString, &result) == .success else { return nil }
        return result
    }

    fileprivate func isSame(_ other: CFTypeRef?) -> Bool {
        guard let other, CFGetTypeID(other) == AXUIElementGetTypeID() else { return false }
        return CFEqual(self, other)
    }

    fileprivate var plainControl: Bool {
        // Reject secure/system subroles and communication errors alike.
        var result: CFTypeRef?
        let status = AXUIElementCopyAttributeValue(self, kAXSubroleAttribute as CFString, &result)
        return status == .attributeUnsupported || status == .noValue
    }

    fileprivate var standardWindow: Bool {
        (value(kAXRoleAttribute) as? String) == kAXWindowRole
            && (value(kAXSubroleAttribute) as? String) == kAXStandardWindowSubrole
            && (value(kAXModalAttribute) as? Bool) != true
            && (value(kAXMinimizedAttribute) as? Bool) != true
            && (value("AXSheets") as? [AXUIElement] ?? []).isEmpty
    }
}

@MainActor
final class AccessibilityDriver: WindowDriver {
    private let application: NSRunningApplication
    private let app: AXUIElement
    private let window: AXUIElement
    private let title: String
    private var targets: [String: AXUIElement] = [:]

    private init(_ running: NSRunningApplication, _ app: AXUIElement, _ window: AXUIElement, _ title: String) {
        application = running
        self.app = app
        self.window = window
        self.title = title
    }

    /// Never prompt for or modify system permissions. The caller decides how to guide the user.
    static func windows() throws -> [SharedWindow] {
        guard AXIsProcessTrusted() else { throw ActionFailure.permission }
        var result: [SharedWindow] = []
        for running in NSWorkspace.shared.runningApplications {
            guard running.activationPolicy == .regular, !running.isTerminated,
                running.processIdentifier != getpid(), !running.isHidden,
                let appName = running.localizedName
            else { continue }
            let app = AXUIElementCreateApplication(running.processIdentifier)
            AXUIElementSetMessagingTimeout(app, 0.25)
            for window in (app.value(kAXWindowsAttribute) as? [AXUIElement] ?? []).prefix(20) {
                AXUIElementSetMessagingTimeout(window, 0.25)
                guard window.standardWindow, let title = window.value(kAXTitleAttribute) as? String, !title.isEmpty
                else { continue }
                let driver = AccessibilityDriver(running, app, window, title)
                result.append(SharedWindow(title: "\(appName) · \(title)", driver: driver))
            }
        }
        return result
    }

    func verify() throws {
        guard AXIsProcessTrusted() else { throw ActionFailure.permission }
        guard let session = CGSessionCopyCurrentDictionary() as? [String: Any],
            (session["CGSSessionScreenIsLocked"] as? Bool) != true,
            (session[kCGSessionOnConsoleKey as String] as? Bool) == true,
            (session[kCGSessionLoginDoneKey as String] as? Bool) == true,
            !application.isTerminated, !application.isHidden, application.isActive,
            NSWorkspace.shared.frontmostApplication?.processIdentifier == application.processIdentifier,
            window.isSame(app.value(kAXFocusedWindowAttribute)), window.standardWindow,
            (window.value(kAXTitleAttribute) as? String) == title
        else {
            throw ActionFailure.wrongWindow
        }
    }

    func observe(_ operation: DeviceOperation) async throws -> [WindowElement] {
        targets.removeAll()
        var pending = [window]
        var elements: [WindowElement] = []
        var visited = 0
        while let node = pending.popLast(), visited < 128, elements.count < 32 {
            try operation.checkDeadline()
            visited += 1
            if visited.isMultiple(of: 8) {
                await Task.yield()
                try verify()
            }
            AXUIElementSetMessagingTimeout(node, 0.2)
            guard let role = node.value(kAXRoleAttribute) as? String else { continue }
            if [kAXSheetRole, kAXDrawerRole].contains(role) { throw ActionFailure.wrongWindow }
            if [kAXWindowRole, kAXGroupRole, kAXScrollAreaRole, "AXWebArea"].contains(role) {
                pending.append(
                    contentsOf: (node.value(kAXChildrenAttribute) as? [AXUIElement] ?? []).prefix(128).reversed())
                continue
            }
            let id = UUID().uuidString
            guard let element = inspect(node, id: id) else { continue }
            elements.append(element)
            if !element.actions.isEmpty { targets[id] = node }
        }
        return elements
    }

    private func inspect(_ node: AXUIElement, id: String) -> WindowElement? {
        var pid: pid_t = -1
        guard AXUIElementGetPid(node, &pid) == .success, pid == application.processIdentifier,
            window.isSame(node.value(kAXWindowAttribute)),
            let role = node.value(kAXRoleAttribute) as? String,
            [kAXTextFieldRole, kAXButtonRole, kAXStaticTextRole].contains(role),
            node.plainControl,
            (node.value("AXProtectedContent") as? Bool) != true,
            (node.value("AXHidden") as? Bool) != true
        else { return nil }
        let title = node.value(kAXTitleAttribute) as? String ?? node.value(kAXDescriptionAttribute) as? String ?? ""
        var writable: DarwinBoolean = false
        var actions: [String] = []
        if node.value(kAXEnabledAttribute) as? Bool == true {
            if role == kAXTextFieldRole,
                AXUIElementIsAttributeSettable(node, kAXValueAttribute as CFString, &writable) == .success,
                writable.boolValue
            {
                actions = ["set_text"]
            } else if role == kAXButtonRole && !title.isEmpty {
                actions = ["press"]
            }
        }
        let text = node.value(kAXValueAttribute) as? String
        guard title.utf8.count <= 4096, (text?.utf8.count ?? 0) <= 4096 else { return nil }
        return WindowElement(id: id, role: role, label: title, value: text, actions: actions)
    }

    func perform(_ element: WindowElement, operation: DeviceOperation) throws {
        guard let target = targets.removeValue(forKey: element.elementId),
            inspect(target, id: element.elementId) == element
        else { throw ActionFailure.stale }
        try verify()
        // AX inspection may block briefly in another process. Recheck immediately before the mutation.
        try operation.checkDeadline()
        let result: AXError
        if let text = operation.arguments["text"] {
            result = AXUIElementSetAttributeValue(target, kAXValueAttribute as CFString, text as CFString)
        } else {
            result = AXUIElementPerformAction(target, kAXPressAction as CFString)
        }
        guard result == .success else { throw ActionFailure.unknown }
    }
}
#endif
