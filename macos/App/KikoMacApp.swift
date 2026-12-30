import AppKit
import KikoMock
import KikoUI
import SwiftUI

@main
struct KikoMacApp: App {
    @NSApplicationDelegateAdaptor(KikoAppDelegate.self) private var appDelegate
    @State private var store = WorkbenchStore(repository: MockWorkbenchRepository())
    @State private var localizer = KikoLocalizer()
    @State private var themeManager = KikoThemeManager()

    var body: some Scene {
        WindowGroup(localizer.t(.appTitle)) {
            WorkbenchRootView(
                store: store,
                localizer: localizer,
                themeManager: themeManager
            )
        }
        .defaultSize(
            width: KikoMetrics.Layout.windowDefaultWidth,
            height: KikoMetrics.Layout.windowDefaultHeight
        )
        .windowResizability(.contentMinSize)
        .windowToolbarStyle(.unified)
        .commands {
            KikoWorkbenchCommands(
                store: store,
                localizer: localizer,
                themeManager: themeManager
            )
        }
        .defaultWindowPlacement { content, context in
            let visibleFrame = context.defaultDisplay.visibleRect
            let size = content.sizeThatFits(.init(visibleFrame.size))
            let width = min(max(size.width, 1240), visibleFrame.width * 0.9)
            let height = min(max(size.height, 800), visibleFrame.height * 0.88)
            return WindowPlacement(size: CGSize(width: width, height: height))
        }
    }
}

@MainActor
final class KikoAppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSWindow.allowsAutomaticWindowTabbing = false
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        false
    }
}
