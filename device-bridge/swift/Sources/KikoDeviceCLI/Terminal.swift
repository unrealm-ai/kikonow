import Foundation
import KikoDeviceCore

#if os(macOS)
import Darwin
#else
import Glibc
#endif

struct Terminal: Sendable {
    let english: Bool

    func local(_ zh: String, _ en: String) -> String { english ? en : zh }

    func help() {
        print(local("用法", "Usage"))
        print(
            """
            kiko-device serve --server URL --root DIR [--allow read,create,count-lines] [--agent UUID] [--name LABEL] [--state-dir DIR]
            kiko-device authorize --server URL --workspace UUID [--agent UUID]
            kiko-device revoke --server URL --workspace UUID --grant UUID
            """)
        #if os(macOS)
        print("kiko-device serve --server URL --window-picker [--agent UUID] [--name LABEL] [--state-dir DIR]")
        #if DEBUG
        print("kiko-device demo-window --server URL [--agent UUID] [--name LABEL] [--state-dir DIR]")
        #endif
        #endif
        print(
            local(
                "默认只读。未指定员工时，授权本人可访问的所有员工。按 Ctrl+C 停止共享。使用 --lang en 切换为英文。",
                "Read-only by default. Without a selected employee, all employees you can use are eligible. Press Ctrl+C to stop. Use --lang zh for Chinese."
            ))
    }

    func info(_ text: String) {
        try? FileHandle.standardError.write(contentsOf: Data((text + "\n").utf8))
    }

    func field(_ name: String, _ value: String) {
        try? FileHandle.standardOutput.write(contentsOf: Data("\(name)=\(safe(value))\n".utf8))
    }

    func safe(_ value: String) -> String {
        value.components(separatedBy: .controlCharacters).joined(separator: " ")
    }

    func prompt(_ message: String, secret: Bool = false) throws -> String {
        info(message)
        let hide = secret && isatty(STDIN_FILENO) == 1
        var original = termios()
        if hide {
            guard tcgetattr(STDIN_FILENO, &original) == 0 else { throw DeviceFailure.denied }
            var modified = original
            modified.c_lflag &= ~tcflag_t(ECHO)
            guard tcsetattr(STDIN_FILENO, TCSANOW, &modified) == 0 else { throw DeviceFailure.denied }
        }
        defer {
            if hide {
                _ = tcsetattr(STDIN_FILENO, TCSANOW, &original)
                info("")
            }
        }
        guard let value = readLine(), !value.isEmpty else { throw DeviceFailure.denied }
        return value
    }

    func confirm() throws -> Bool {
        let line = try prompt(
            local(
                "仅向可信账号开放。输入 yes 确认，其他输入拒绝。",
                "Share only with a trusted account. Type yes to confirm or anything else to deny."))
        return line == "yes"
    }

    func describe(agentId: String?, name: String?) -> String {
        guard let id = agentId else {
            return local("我在此工作区有权访问的所有员工", "All employees I can use in this workspace")
        }
        return safe([name, id].compactMap { $0 }.joined(separator: " "))
    }

    func report(_ error: Error) {
        let message: String
        switch error {
        case DeviceFailure.invalidServer:
            message = local(
                "请使用 HTTPS 服务域名。HTTP 仅供本机联调。", "Use an HTTPS origin. HTTP is only permitted for loopback tests.")
        case DeviceFailure.invalidPolicy:
            message = local("参数或共享范围无效，请检查 --help。", "Invalid arguments or scope. See --help.")
        case DeviceFailure.denied:
            message = local("未获授权。", "Authorization denied.")
        case DeviceFailure.expired:
            message = local("授权已过期。", "Authorization expired.")
        case DeviceFailure.ledgerUnavailable:
            message = local("无法写入私有操作账本，已停止。", "Stopped because the private receipt ledger is unavailable.")
        case DeviceFailure.server(let status, let code, let requestID):
            message =
                local("服务请求失败", "Server request failed") + " HTTP \(status) \(safe(code)) \(safe(requestID ?? ""))"
        case let failure as ActionFailure:
            message = local("设备不可用", "Device unavailable") + " \(failure.rawValue)"
        default:
            message = local("连接或协议错误，请检查服务端状态。", "Connection or protocol error. Check server status.")
        }
        info(message)
    }
}
