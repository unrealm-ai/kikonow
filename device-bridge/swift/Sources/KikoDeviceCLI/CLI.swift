import Foundation
import KikoDeviceCore
import KikoDeviceFiles

#if os(macOS)
import KikoDeviceMac
#if DEBUG
import AppKit
#endif
#endif

@main
struct CLI {
    static func main() async {
        #if os(macOS) && DEBUG
        if CommandLine.arguments.dropFirst().first == "demo-window" {
            runDemo()
        }
        #endif
        await execute()
    }

    #if os(macOS) && DEBUG
    @MainActor static func runDemo() -> Never {
        let app = NSApplication.shared
        app.setActivationPolicy(.accessory)
        Task { @MainActor in
            await execute()
            exit(0)
        }
        app.run()
        exit(0)
    }
    #endif

    @MainActor static func execute() async {
        let args = Array(CommandLine.arguments.dropFirst())
        let language = args.firstIndex(of: "--lang").flatMap { idx in
            args.indices.contains(idx + 1) ? args[idx + 1] : nil
        }
        let terminal = Terminal(english: language?.hasPrefix("en") ?? false)
        guard let command = args.first, !args.contains("--help") else {
            terminal.help()
            return
        }
        do {
            var options: [String: String] = [:]
            var rest = args.dropFirst()
            while let key = rest.popFirst() {
                if key == "--window-picker", options[key] == nil {
                    options[key] = "true"
                    continue
                }
                guard key.hasPrefix("--"), options[key] == nil, let value = rest.popFirst(),
                    !value.hasPrefix("--")
                else { throw DeviceFailure.invalidPolicy }
                options[key] = value
            }
            guard let raw = options.removeValue(forKey: "--server"), let server = URL(string: raw)
            else { throw DeviceFailure.invalidServer }
            options.removeValue(forKey: "--lang")
            if let id = options["--agent"], UUID(uuidString: id) == nil { throw DeviceFailure.invalidPolicy }
            switch command {
            case "serve":
                try await serve(server, options, terminal)
            #if os(macOS) && DEBUG
            case "demo-window":
                guard Set(options.keys).isSubset(of: ["--agent", "--name", "--state-dir"]) else {
                    throw DeviceFailure.invalidPolicy
                }
                try await serve(server, options, terminal, demo: true)
            #endif
            case "authorize", "revoke":
                try await authorize(command, server, options, terminal)
            default:
                throw DeviceFailure.invalidPolicy
            }
        } catch {
            terminal.report(error)
            exit(1)
        }
    }

    static func authorize(_ command: String, _ server: URL, _ options: [String: String], _ term: Terminal) async throws
    {
        let allowed = command == "authorize" ? ["--workspace", "--agent"] : ["--workspace", "--grant"]
        guard Set(options.keys).isSubset(of: allowed), let workspaceId = options["--workspace"] else {
            throw DeviceFailure.invalidPolicy
        }
        let email = try term.prompt(term.local("登录邮箱", "Email"))
        let password = try term.prompt(term.local("密码", "Password"), secret: true)
        let owner = try await DeviceOwner.login(
            server: server, workspaceId: workspaceId, email: email, password: password
        ) {
            try term.prompt(term.local("邮箱验证码", "Email verification code"), secret: true)
        }
        do {
            if command == "revoke" {
                guard let grant = options["--grant"] else { throw DeviceFailure.invalidPolicy }
                try await owner.revoke(grantId: grant)
                term.field("status", "revoked")
            } else {
                let code = try term.prompt(term.local("设备配对码", "Device code"))
                let preview = try await owner.inspect(userCode: code)
                let agentId = options["--agent"]?.lowercased() ?? preview.agentId
                guard preview.agentId == nil || preview.agentId == agentId else { throw DeviceFailure.denied }
                term.info(
                    term.local("确认设备", "Verify device") + " \(term.safe(preview.name)) \(preview.environment.os) "
                        + preview.capabilities.map(\.rawValue).joined(separator: ","))
                term.info(term.describe(agentId: agentId, name: preview.agentName))
                guard try term.confirm() else { throw DeviceFailure.denied }
                let grant = try await owner.authorize(userCode: code, agentId: agentId)
                term.field("grant_id", grant.grantId)
                term.field("status", "approved")
            }
        } catch {
            try? await owner.logoutTemporarySession()
            throw error
        }
        try await owner.logoutTemporarySession()
    }

    @MainActor
    static func selectExecutor(_ options: [String: String], _ term: Terminal) throws -> any DeviceExecutor {
        #if os(macOS)
        if options["--window-picker"] != nil {
            guard Set(options.keys).isSubset(of: ["--window-picker", "--agent", "--name", "--state-dir"]) else {
                throw DeviceFailure.invalidPolicy
            }
            let windows: [SharedWindow]
            do { windows = try SharedWindow.choices() } catch ActionFailure.permission {
                term.info(
                    term.local(
                        "请先在 macOS「系统设置」的「隐私与安全性」中核对终端的辅助功能权限。",
                        "Review your terminal's Accessibility permission under macOS System Settings, Privacy & Security."
                    ))
                throw ActionFailure.permission
            }
            guard !windows.isEmpty else { throw ActionFailure.unavailable }
            for (index, item) in windows.enumerated() { term.info("\(index + 1)  \(term.safe(item.title))") }
            let choice = try term.prompt(term.local("选择一个可信窗口的序号", "Enter the number of one trusted window"))
            guard let index = Int(choice), (1...windows.count).contains(index) else {
                throw DeviceFailure.invalidPolicy
            }
            let selected = windows[index - 1]
            term.info(
                term.local("允许读取控件、填写文本并点击按钮", "Allow inspecting controls, entering text and pressing buttons")
                    + " · \(term.safe(selected.title))")
            return selected
        }
        #endif
        guard Set(options.keys).isSubset(of: ["--root", "--allow", "--agent", "--name", "--state-dir"]),
            let path = options["--root"], !path.isEmpty
        else { throw DeviceFailure.invalidPolicy }
        let root = URL(fileURLWithPath: path, isDirectory: true)
        let allow = options["--allow"] ?? "read"
        let caps = try allow.components(separatedBy: ",").map { key in
            guard let capability = Capability(rawValue: key) else { throw DeviceFailure.invalidPolicy }
            return capability
        }
        term.info(term.local("共享目录", "Shared directory") + " \(term.safe(root.path)) [\(allow)]")
        return try SharedDirectory(root: root, capabilities: Set(caps))
    }

    @MainActor
    static func serve(_ server: URL, _ options: [String: String], _ term: Terminal, demo: Bool = false) async throws {
        let ledgerURL = options["--state-dir"].map { URL(fileURLWithPath: $0, isDirectory: true) }
        let bridge = try DeviceBridge(server: server, ledgerDirectory: ledgerURL)
        let executor: any DeviceExecutor
        #if os(macOS) && DEBUG
        if demo {
            executor = DemoWindow.make(english: term.english, bridge: bridge)
            term.info(
                term.local(
                    "仅共享本进程的回显表单。关闭表单可停止共享。",
                    "Sharing only this process's echo form. Close the form to stop sharing."))
        } else {
            executor = try selectExecutor(options, term)
        }
        #else
        executor = try selectExecutor(options, term)
        #endif
        let policy = try DevicePolicy(
            name: options["--name"] ?? "Kiko Device", agentId: options["--agent"], executor: executor)
        let events = try await bridge.start(policy: policy)
        let signals = [SIGINT, SIGTERM, SIGHUP].map { sig in
            signal(sig, SIG_IGN)
            let source = DispatchSource.makeSignalSource(signal: sig, queue: .global())
            source.setEventHandler { @Sendable in
                Task { await bridge.stop() }
            }
            source.resume()
            return source
        }
        defer { signals.forEach { $0.cancel() } }
        var failure: DeviceFailure?
        for await event in events {
            switch event {
            case .pairing(let code, _):
                term.field("user_code", code)
            case .confirm(let grant):
                term.info(
                    term.local("授权账号与工作区", "Account and workspace")
                        + " \(term.safe(grant.ownerName)) / \(term.safe(grant.workspaceName)) \(term.safe(grant.workspaceId))"
                )
                term.info(term.describe(agentId: grant.agentId, name: grant.agentName))
                term.info(
                    term.local("内容可能进入云模型与会话记录。到期时间", "Content can enter cloud model and session history. Expires")
                        + " \(grant.expiresAt.ISO8601Format())")
                Task.detached {
                    let allow = (try? term.confirm()) ?? false
                    try? await bridge.respond(to: grant.grantId, allow: allow)
                }
            case .online(let grant):
                term.field("grant_id", grant.grantId)
                term.field("status", "online")
                term.info(term.local("按 Ctrl+C 停止共享。", "Press Ctrl+C to stop sharing."))
                if grant.capabilities.contains(.window), !demo {
                    term.info(term.local("请将所选窗口切换到前台。", "Bring the selected window to the foreground."))
                }
            case .executing(let id, let tool):
                term.field("operation", "\(id) \(tool)")
            case .completed(let id, let status, let code):
                term.field("receipt", "\(id) \(status) \(code ?? "")")
            case .reconnecting(let attempt):
                term.field("reconnecting", String(attempt))
            case .failed(let error):
                failure = error
            case .stopped:
                term.field("status", "stopped")
            }
        }
        if let failure { throw failure }
    }
}
