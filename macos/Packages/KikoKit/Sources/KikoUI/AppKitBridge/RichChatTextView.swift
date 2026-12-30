import AppKit
import SwiftUI

public struct RichChatTextView: NSViewRepresentable {
    @Environment(\.layoutDirection) private var layoutDirection
    @Binding private var text: String
    @Binding private var calculatedHeight: CGFloat
    private let placeholder: String
    private let minHeight: CGFloat
    private let maxHeight: CGFloat
    private let isEditable: Bool
    private let focusTick: UInt64
    private let onSubmit: () -> Void
    private let onFilesReceived: ([URL]) -> Void

    public init(
        text: Binding<String>,
        calculatedHeight: Binding<CGFloat>,
        placeholder: String,
        minHeight: CGFloat = KikoMetrics.Layout.composerMinHeight,
        maxHeight: CGFloat = KikoMetrics.Layout.composerMaxHeight,
        isEditable: Bool = true,
        focusTick: UInt64 = 0,
        onSubmit: @escaping () -> Void,
        onFilesReceived: @escaping ([URL]) -> Void
    ) {
        self._text = text
        self._calculatedHeight = calculatedHeight
        self.placeholder = placeholder
        self.minHeight = minHeight
        self.maxHeight = maxHeight
        self.isEditable = isEditable
        self.focusTick = focusTick
        self.onSubmit = onSubmit
        self.onFilesReceived = onFilesReceived
    }

    public func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    public func makeNSView(context: Context) -> ComposerScrollContainerView {
        let container = ComposerScrollContainerView(
            minHeight: minHeight,
            maxHeight: maxHeight
        )
        container.textView.delegate = context.coordinator
        container.setPlaceholder(placeholder)
        container.applyLayoutDirection(isRightToLeft: layoutDirection == .rightToLeft)
        container.textView.isEditable = isEditable

        let coordinator = context.coordinator
        container.textView.onSubmit = { [weak coordinator] in
            coordinator?.handleSubmit()
        }
        container.textView.onFilesReceived = { [weak coordinator] urls in
            coordinator?.handleFilesReceived(urls)
        }
        container.textView.onMarkedTextStateChanged = { [weak container] in
            container?.updatePlaceholderVisibility()
        }

        if !text.isEmpty {
            container.textView.string = text
        }
        container.updatePlaceholderVisibility()
        return container
    }

    public func updateNSView(_ nsView: ComposerScrollContainerView, context: Context) {
        context.coordinator.parent = self
        nsView.setPlaceholder(placeholder)
        nsView.applyLayoutDirection(isRightToLeft: layoutDirection == .rightToLeft)
        nsView.textView.isEditable = isEditable

        // Avoid overwriting NSTextView while IME marked text is active or when content matches.
        if nsView.textView.string != text && !nsView.textView.hasMarkedText() {
            nsView.textView.string = text
            nsView.updatePlaceholderVisibility()
            context.coordinator.recalculateHeight(for: nsView)
        }

        if context.coordinator.lastAppliedFocusTick != focusTick {
            context.coordinator.lastAppliedFocusTick = focusTick
            if isEditable {
                DispatchQueue.main.async { [weak nsView] in
                    nsView?.focusTextView()
                }
            }
        }
    }

    public static func dismantleNSView(_ nsView: ComposerScrollContainerView, coordinator: Coordinator) {
        nsView.textView.delegate = nil
        nsView.textView.onSubmit = nil
        nsView.textView.onFilesReceived = nil
        nsView.textView.onMarkedTextStateChanged = nil
    }

    @MainActor
    public final class Coordinator: NSObject, NSTextViewDelegate {
        var parent: RichChatTextView
        var lastAppliedFocusTick: UInt64 = 0

        init(parent: RichChatTextView) {
            self.parent = parent
        }

        public func textDidChange(_ notification: Notification) {
            guard let textView = notification.object as? ComposerNSTextView,
                  let container = textView.enclosingScrollContainer else { return }
            container.updatePlaceholderVisibility()

            if parent.text != textView.string {
                parent.text = textView.string
            }
            recalculateHeight(for: container)
        }

        func handleSubmit() {
            parent.onSubmit()
        }

        func handleFilesReceived(_ urls: [URL]) {
            guard !urls.isEmpty else { return }
            parent.onFilesReceived(urls)
        }

        func recalculateHeight(for container: ComposerScrollContainerView) {
            let targetHeight = container.measureClampedHeight(
                minHeight: parent.minHeight,
                maxHeight: parent.maxHeight
            )
            if abs(parent.calculatedHeight - targetHeight) > 0.5 {
                let binding = parent.$calculatedHeight
                DispatchQueue.main.async {
                    binding.wrappedValue = targetHeight
                }
            }
        }
    }
}

// MARK: - AppKit Container & NSTextView Subclass

public final class ComposerScrollContainerView: NSView {
    public let scrollView = NSScrollView()
    public let textView: ComposerNSTextView
    private let placeholderLabel = NSTextField(labelWithString: "")
    private let minHeight: CGFloat
    private let maxHeight: CGFloat

    init(minHeight: CGFloat, maxHeight: CGFloat) {
        self.minHeight = minHeight
        self.maxHeight = maxHeight

        let textStorage = NSTextStorage()
        let layoutManager = NSLayoutManager()
        textStorage.addLayoutManager(layoutManager)
        let textContainer = NSTextContainer(size: NSSize(width: 320, height: CGFloat.greatestFiniteMagnitude))
        textContainer.widthTracksTextView = true
        textContainer.lineFragmentPadding = 0
        layoutManager.addTextContainer(textContainer)

        self.textView = ComposerNSTextView(frame: .zero, textContainer: textContainer)
        super.init(frame: .zero)
        setupHierarchy()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    private func setupHierarchy() {
        textView.enclosingScrollContainer = self
        textView.drawsBackground = false
        textView.isRichText = false
        textView.importsGraphics = false
        textView.allowsUndo = true
        textView.isAutomaticQuoteSubstitutionEnabled = false
        textView.isAutomaticDashSubstitutionEnabled = false
        textView.font = KikoTypography.AppKitTokens.composerFont
        textView.textColor = KikoColors.AppKitTokens.composerText
        textView.insertionPointColor = KikoColors.AppKitTokens.composerInsertionPoint
        textView.textContainerInset = NSSize(
            width: KikoMetrics.Spacing.xs,
            height: KikoMetrics.Spacing.md
        )
        textView.isVerticallyResizable = true
        textView.isHorizontallyResizable = false
        textView.autoresizingMask = [.width]

        scrollView.drawsBackground = false
        scrollView.borderType = .noBorder
        scrollView.hasVerticalScroller = true
        scrollView.autohidesScrollers = true
        scrollView.hasHorizontalScroller = false
        scrollView.documentView = textView
        scrollView.translatesAutoresizingMaskIntoConstraints = false

        placeholderLabel.font = KikoTypography.AppKitTokens.composerFont
        placeholderLabel.textColor = KikoColors.AppKitTokens.composerPlaceholder
        placeholderLabel.lineBreakMode = .byTruncatingTail
        placeholderLabel.maximumNumberOfLines = 1
        placeholderLabel.translatesAutoresizingMaskIntoConstraints = false

        addSubview(scrollView)
        addSubview(placeholderLabel)

        NSLayoutConstraint.activate([
            scrollView.leadingAnchor.constraint(equalTo: leadingAnchor),
            scrollView.trailingAnchor.constraint(equalTo: trailingAnchor),
            scrollView.topAnchor.constraint(equalTo: topAnchor),
            scrollView.bottomAnchor.constraint(equalTo: bottomAnchor),

            placeholderLabel.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 4),
            placeholderLabel.trailingAnchor.constraint(lessThanOrEqualTo: trailingAnchor, constant: -8),
            placeholderLabel.topAnchor.constraint(equalTo: topAnchor, constant: 8)
        ])
    }

    public override func layout() {
        super.layout()
        if let container = textView.textContainer {
            let contentWidth = max(scrollView.contentSize.width - 8, 60)
            if abs(container.containerSize.width - contentWidth) > 0.5 {
                container.containerSize = NSSize(width: contentWidth, height: .greatestFiniteMagnitude)
            }
        }
    }

    func setPlaceholder(_ value: String) {
        if placeholderLabel.stringValue != value {
            placeholderLabel.stringValue = value
        }
    }

    func applyLayoutDirection(isRightToLeft: Bool) {
        let targetDirection: NSUserInterfaceLayoutDirection = isRightToLeft ? .rightToLeft : .leftToRight
        let writingDirection: NSWritingDirection = isRightToLeft ? .rightToLeft : .leftToRight
        if userInterfaceLayoutDirection != targetDirection {
            userInterfaceLayoutDirection = targetDirection
            scrollView.userInterfaceLayoutDirection = targetDirection
            placeholderLabel.userInterfaceLayoutDirection = targetDirection
            placeholderLabel.alignment = .natural
            needsLayout = true
        }
        if textView.baseWritingDirection != writingDirection {
            textView.baseWritingDirection = writingDirection
            textView.alignment = .natural
        }
    }

    func updatePlaceholderVisibility() {
        placeholderLabel.isHidden = !textView.string.isEmpty || textView.hasMarkedText()
    }

    func focusTextView() {
        guard let window, textView.isEditable else { return }
        if window.firstResponder !== textView {
            window.makeFirstResponder(textView)
        }
    }

    func measureClampedHeight(minHeight: CGFloat, maxHeight: CGFloat) -> CGFloat {
        guard let layoutManager = textView.layoutManager,
              let textContainer = textView.textContainer else {
            return minHeight
        }
        layoutManager.ensureLayout(for: textContainer)
        let usedHeight = layoutManager.usedRect(for: textContainer).height
        let paddedHeight = ceil(usedHeight + textView.textContainerInset.height * 2 + 2)
        return min(max(paddedHeight, minHeight), maxHeight)
    }
}

public final class ComposerNSTextView: NSTextView {
    weak var enclosingScrollContainer: ComposerScrollContainerView?
    var onSubmit: (() -> Void)?
    var onFilesReceived: (([URL]) -> Void)?
    var onMarkedTextStateChanged: (() -> Void)?

    public override init(frame frameRect: NSRect, textContainer container: NSTextContainer?) {
        super.init(frame: frameRect, textContainer: container)
        registerForDraggedTypes([.fileURL])
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    public override func setMarkedText(_ string: Any, selectedRange: NSRange, replacementRange: NSRange) {
        super.setMarkedText(string, selectedRange: selectedRange, replacementRange: replacementRange)
        onMarkedTextStateChanged?()
    }

    public override func unmarkText() {
        super.unmarkText()
        onMarkedTextStateChanged?()
    }

    public override func keyDown(with event: NSEvent) {
        // 1. Respect active CJK IME candidate composition (hasMarkedText) so Return commits candidates.
        if hasMarkedText() {
            super.keyDown(with: event)
            onMarkedTextStateChanged?()
            return
        }

        let isReturnKey = (event.keyCode == 36 || event.keyCode == 76)
        if isReturnKey {
            let newlineModifiers: NSEvent.ModifierFlags = [.shift, .control, .option]
            if !event.modifierFlags.intersection(newlineModifiers).isEmpty {
                insertNewlineIgnoringFieldEditor(nil)
            } else {
                onSubmit?()
            }
            return
        }

        super.keyDown(with: event)
    }

    public override func paste(_ sender: Any?) {
        let pasteboard = NSPasteboard.general

        // 1. Paste copied Finder files directly as attachments.
        if let fileURLs = pasteboard.readObjects(
            forClasses: [NSURL.self],
            options: [.urlReadingFileURLsOnly: true]
        ) as? [URL], !fileURLs.isEmpty {
            onFilesReceived?(fileURLs)
            return
        }

        // 2. Paste raw clipboard screenshot images when no plain text is present.
        let hasPlainString = (pasteboard.string(forType: .string)?.isEmpty == false)
        if !hasPlainString, let imageURL = Self.persistPasteboardImageIfAvailable(from: pasteboard) {
            onFilesReceived?([imageURL])
            return
        }

        super.paste(sender)
    }

    public override func draggingEntered(_ sender: any NSDraggingInfo) -> NSDragOperation {
        if extractDraggedFileURLs(from: sender).isEmpty {
            return super.draggingEntered(sender)
        }
        return .copy
    }

    public override func performDragOperation(_ sender: any NSDraggingInfo) -> Bool {
        let urls = extractDraggedFileURLs(from: sender)
        guard !urls.isEmpty else {
            return super.performDragOperation(sender)
        }
        onFilesReceived?(urls)
        return true
    }

    private func extractDraggedFileURLs(from draggingInfo: any NSDraggingInfo) -> [URL] {
        let pasteboard = draggingInfo.draggingPasteboard
        return (pasteboard.readObjects(
            forClasses: [NSURL.self],
            options: [.urlReadingFileURLsOnly: true]
        ) as? [URL]) ?? []
    }

    private static func persistPasteboardImageIfAvailable(from pasteboard: NSPasteboard) -> URL? {
        let pngData: Data?
        if let directPNG = pasteboard.data(forType: .png) {
            pngData = directPNG
        } else if let tiffData = pasteboard.data(forType: .tiff),
                  let bitmap = NSBitmapImageRep(data: tiffData) {
            pngData = bitmap.representation(using: .png, properties: [:])
        } else {
            pngData = nil
        }

        guard let pngData else { return nil }
        let stamp = Int(Date().timeIntervalSince1970)
        let destination = FileManager.default.temporaryDirectory
            .appendingPathComponent("kiko-screenshot-\(stamp)-\(UUID().uuidString.prefix(6)).png")
        do {
            try pngData.write(to: destination, options: .atomic)
            return destination
        } catch {
            return nil
        }
    }
}
