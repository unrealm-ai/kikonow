import AppKit
import Testing
@testable import KikoUI

@Suite("AppKit ComposerNSTextView IME, Keyboard & RTL")
@MainActor
struct RichComposerAppKitTests {
    @Test("Active CJK IME marked text prevents Return key from prematurely submitting")
    func markedTextBlocksReturnSubmit() throws {
        let container = ComposerScrollContainerView(minHeight: 42, maxHeight: 156)
        container.frame = NSRect(x: 0, y: 0, width: 360, height: 60)
        container.setPlaceholder("发送消息…")

        var submitCount = 0
        container.textView.onSubmit = { submitCount += 1 }
        container.textView.onMarkedTextStateChanged = { [weak container] in
            container?.updatePlaceholderVisibility()
        }

        // Simulate active Pinyin composition ("nihao")
        container.textView.setMarkedText(
            "nihao",
            selectedRange: NSRange(location: 5, length: 0),
            replacementRange: NSRange(location: NSNotFound, length: 0)
        )
        #expect(container.textView.hasMarkedText())

        let returnEvent = try #require(
            NSEvent.keyEvent(
                with: .keyDown,
                location: .zero,
                modifierFlags: [],
                timestamp: 0,
                windowNumber: 0,
                context: nil,
                characters: "\r",
                charactersIgnoringModifiers: "\r",
                isARepeat: false,
                keyCode: 36
            )
        )
        container.textView.keyDown(with: returnEvent)
        #expect(submitCount == 0, "Return while IME marked text is active must never submit")

        // Commit IME composition and press Return again -> should submit once
        container.textView.unmarkText()
        container.textView.string = "你好"
        #expect(!container.textView.hasMarkedText())

        container.textView.keyDown(with: returnEvent)
        #expect(submitCount == 1)
    }

    @Test("Shift + Return inserts newline without submitting and grows clamped height")
    func shiftReturnInsertsNewlineAndGrowsHeight() throws {
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 400, height: 200),
            styleMask: [.titled],
            backing: .buffered,
            defer: true
        )
        let container = ComposerScrollContainerView(minHeight: 42, maxHeight: 156)
        container.frame = NSRect(x: 0, y: 0, width: 360, height: 60)
        window.contentView?.addSubview(container)
        container.layoutSubtreeIfNeeded()

        var submitCount = 0
        container.textView.onSubmit = { submitCount += 1 }
        container.textView.string = "第一行指令"

        let singleLineHeight = container.measureClampedHeight(minHeight: 42, maxHeight: 156)

        let shiftReturn = try #require(
            NSEvent.keyEvent(
                with: .keyDown,
                location: .zero,
                modifierFlags: [.shift],
                timestamp: 0,
                windowNumber: window.windowNumber,
                context: nil,
                characters: "\r",
                charactersIgnoringModifiers: "\r",
                isARepeat: false,
                keyCode: 36
            )
        )

        container.textView.setSelectedRange(NSRange(location: container.textView.string.count, length: 0))
        container.textView.keyDown(with: shiftReturn)
        container.textView.insertText("第二行补充\n第三行补充", replacementRange: NSRange(location: NSNotFound, length: 0))

        #expect(submitCount == 0)
        #expect(container.textView.string.contains("\n"))

        let multiLineHeight = container.measureClampedHeight(minHeight: 42, maxHeight: 156)
        #expect(multiLineHeight > singleLineHeight)
        #expect(multiLineHeight <= 156)
    }

    @Test("RTL layout direction mirrors container and base writing direction")
    func rtlLayoutDirectionMirrorsTextView() {
        let container = ComposerScrollContainerView(minHeight: 42, maxHeight: 156)
        container.applyLayoutDirection(isRightToLeft: true)

        #expect(container.userInterfaceLayoutDirection == .rightToLeft)
        #expect(container.textView.baseWritingDirection == .rightToLeft)

        container.applyLayoutDirection(isRightToLeft: false)
        #expect(container.userInterfaceLayoutDirection == .leftToRight)
        #expect(container.textView.baseWritingDirection == .leftToRight)
    }
}
