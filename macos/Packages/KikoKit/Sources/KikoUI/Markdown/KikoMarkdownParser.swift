import Foundation

public enum KikoMarkdownTableAlignment: String, Equatable, Sendable {
    case leading
    case center
    case trailing
}

public struct KikoMarkdownListItem: Equatable, Sendable, Identifiable {
    public let id: Int
    public let ordinal: Int?
    public let checkboxState: Bool?
    public let text: String

    public init(id: Int, ordinal: Int? = nil, checkboxState: Bool? = nil, text: String) {
        self.id = id
        self.ordinal = ordinal
        self.checkboxState = checkboxState
        self.text = text
    }
}

public enum KikoMarkdownBlock: Equatable, Sendable, Identifiable {
    case heading(id: Int, level: Int, text: String)
    case paragraph(id: Int, text: String)
    case codeBlock(id: Int, language: String?, code: String, isClosed: Bool)
    case blockquote(id: Int, text: String)
    case list(id: Int, isOrdered: Bool, items: [KikoMarkdownListItem])
    case table(id: Int, headers: [String], alignments: [KikoMarkdownTableAlignment], rows: [[String]])
    case thematicBreak(id: Int)

    public var id: Int {
        switch self {
        case .heading(let id, _, _),
             .paragraph(let id, _),
             .codeBlock(let id, _, _, _),
             .blockquote(let id, _),
             .list(let id, _, _),
             .table(let id, _, _, _),
             .thematicBreak(let id):
            return id
        }
    }
}

/// Lightweight, streaming-safe block-level Markdown parser supporting GFM fenced code blocks
/// (including unclosed mid-stream fences), tables, headings, blockquotes, checklists, and lists.
public enum KikoMarkdownParser {
    public static func parse(_ raw: String) -> [KikoMarkdownBlock] {
        guard !raw.isEmpty else { return [] }
        let normalized = raw.replacingOccurrences(of: "\r\n", with: "\n")
        let lines = normalized.components(separatedBy: "\n")

        var blocks: [KikoMarkdownBlock] = []
        var nextID = 0
        var index = 0

        func allocateID() -> Int {
            defer { nextID += 1 }
            return nextID
        }

        while index < lines.count {
            let line = lines[index]
            let trimmed = line.trimmingCharacters(in: .whitespaces)

            // 1. Blank lines
            if trimmed.isEmpty {
                index += 1
                continue
            }

            // 2. Fenced code block (``` or ~~~), gracefully handling unclosed mid-stream fences
            if let fence = parseFenceOpening(trimmed) {
                var codeLines: [String] = []
                var isClosed = false
                index += 1

                while index < lines.count {
                    let candidate = lines[index]
                    let candidateTrimmed = candidate.trimmingCharacters(in: .whitespaces)
                    if candidateTrimmed.hasPrefix(fence.marker) &&
                        candidateTrimmed.drop(while: { $0 == fence.character }).trimmingCharacters(in: .whitespaces).isEmpty {
                        isClosed = true
                        index += 1
                        break
                    }
                    codeLines.append(candidate)
                    index += 1
                }

                blocks.append(
                    .codeBlock(
                        id: allocateID(),
                        language: fence.language,
                        code: codeLines.joined(separator: "\n"),
                        isClosed: isClosed
                    )
                )
                continue
            }

            // 3. Thematic break (---, ***, ___)
            if isThematicBreak(trimmed) {
                blocks.append(.thematicBreak(id: allocateID()))
                index += 1
                continue
            }

            // 4. ATX Heading (# ... ######)
            if let heading = parseHeading(trimmed) {
                blocks.append(.heading(id: allocateID(), level: heading.level, text: heading.text))
                index += 1
                continue
            }

            // 5. GFM Table (header row + delimiter row `| --- |`)
            if index + 1 < lines.count,
               trimmed.contains("|"),
               let alignments = parseTableDelimiterRow(lines[index + 1]) {
                let headers = splitTableCells(line, columnCount: alignments.count)
                if headers.count == alignments.count {
                    index += 2
                    var rows: [[String]] = []
                    while index < lines.count {
                        let rowLine = lines[index]
                        let rowTrimmed = rowLine.trimmingCharacters(in: .whitespaces)
                        if rowTrimmed.isEmpty || !rowTrimmed.contains("|") || parseFenceOpening(rowTrimmed) != nil {
                            break
                        }
                        let cells = splitTableCells(rowLine, columnCount: alignments.count)
                        rows.append(cells)
                        index += 1
                    }
                    blocks.append(
                        .table(
                            id: allocateID(),
                            headers: headers,
                            alignments: alignments,
                            rows: rows
                        )
                    )
                    continue
                }
            }

            // 6. Blockquote (> ...)
            if trimmed.hasPrefix(">") {
                var quoteLines: [String] = []
                while index < lines.count {
                    let qTrimmed = lines[index].trimmingCharacters(in: .whitespaces)
                    guard qTrimmed.hasPrefix(">") else { break }
                    var content = String(qTrimmed.dropFirst())
                    if content.hasPrefix(" ") {
                        content.removeFirst()
                    }
                    quoteLines.append(content)
                    index += 1
                }
                blocks.append(.blockquote(id: allocateID(), text: quoteLines.joined(separator: "\n")))
                continue
            }

            // 7. Ordered or Unordered List (including - [ ] / - [x] task items)
            if let firstItem = parseListItem(trimmed, id: 0) {
                let isOrdered = (firstItem.ordinal != nil)
                var items: [KikoMarkdownListItem] = []
                var itemID = 0

                while index < lines.count {
                    let candidateTrimmed = lines[index].trimmingCharacters(in: .whitespaces)
                    guard let parsed = parseListItem(candidateTrimmed, id: itemID),
                          (parsed.ordinal != nil) == isOrdered else {
                        break
                    }
                    items.append(parsed)
                    itemID += 1
                    index += 1
                }

                blocks.append(.list(id: allocateID(), isOrdered: isOrdered, items: items))
                continue
            }

            // 8. Paragraph (collect consecutive plain lines until next structural block)
            var paragraphLines: [String] = [line]
            index += 1
            while index < lines.count {
                let nextLine = lines[index]
                let nextTrimmed = nextLine.trimmingCharacters(in: .whitespaces)
                if nextTrimmed.isEmpty
                    || parseFenceOpening(nextTrimmed) != nil
                    || isThematicBreak(nextTrimmed)
                    || parseHeading(nextTrimmed) != nil
                    || nextTrimmed.hasPrefix(">")
                    || parseListItem(nextTrimmed, id: 0) != nil
                    || (index + 1 < lines.count && nextTrimmed.contains("|") && parseTableDelimiterRow(lines[index + 1]) != nil) {
                    break
                }
                paragraphLines.append(nextLine)
                index += 1
            }
            blocks.append(.paragraph(id: allocateID(), text: paragraphLines.joined(separator: "\n")))
        }

        return blocks
    }

    // MARK: - Block Matchers

    private static func parseFenceOpening(_ trimmed: String) -> (marker: String, character: Character, language: String?)? {
        guard let first = trimmed.first, first == "`" || first == "~" else { return nil }
        let fencePrefix = trimmed.prefix(while: { $0 == first })
        guard fencePrefix.count >= 3 else { return nil }
        let remainder = trimmed.dropFirst(fencePrefix.count).trimmingCharacters(in: .whitespaces)
        if first == "`" && remainder.contains("`") {
            return nil // inline code span on a single line, not a fenced block
        }
        let lang = remainder.split(whereSeparator: \.isWhitespace).first.map(String.init)
        return (String(fencePrefix), first, (lang?.isEmpty == false) ? lang : nil)
    }

    private static func isThematicBreak(_ trimmed: String) -> Bool {
        guard let first = trimmed.first, first == "-" || first == "*" || first == "_" else {
            return false
        }
        let nonSpace = trimmed.filter { !$0.isWhitespace }
        return nonSpace.count >= 3 && nonSpace.allSatisfy { $0 == first }
    }

    private static func parseHeading(_ trimmed: String) -> (level: Int, text: String)? {
        let hashes = trimmed.prefix(while: { $0 == "#" })
        guard (1...6).contains(hashes.count) else { return nil }
        let rest = trimmed.dropFirst(hashes.count)
        guard rest.first?.isWhitespace == true else { return nil }
        let title = rest.trimmingCharacters(in: .whitespaces)
        guard !title.isEmpty else { return nil }
        return (hashes.count, title)
    }

    private static func parseListItem(_ trimmed: String, id: Int) -> KikoMarkdownListItem? {
        // Unordered: -, *, +
        if trimmed.count >= 2,
           let bullet = trimmed.first,
           (bullet == "-" || bullet == "*" || bullet == "+"),
           trimmed[trimmed.index(after: trimmed.startIndex)].isWhitespace {
            let body = String(trimmed.dropFirst(2)).trimmingCharacters(in: .whitespaces)
            let (checkbox, cleanText) = extractCheckbox(from: body)
            return KikoMarkdownListItem(id: id, ordinal: nil, checkboxState: checkbox, text: cleanText)
        }

        // Ordered: 1. or 1)
        let digits = trimmed.prefix(while: \.isNumber)
        if !digits.isEmpty, digits.count <= 6, let ordinal = Int(digits) {
            let afterDigits = trimmed.dropFirst(digits.count)
            if afterDigits.count >= 2,
               let punct = afterDigits.first,
               (punct == "." || punct == ")"),
               afterDigits[afterDigits.index(after: afterDigits.startIndex)].isWhitespace {
                let body = String(afterDigits.dropFirst(2)).trimmingCharacters(in: .whitespaces)
                let (checkbox, cleanText) = extractCheckbox(from: body)
                return KikoMarkdownListItem(id: id, ordinal: ordinal, checkboxState: checkbox, text: cleanText)
            }
        }
        return nil
    }

    private static func extractCheckbox(from text: String) -> (Bool?, String) {
        if text.hasPrefix("[x] ") || text.hasPrefix("[X] ") {
            return (true, String(text.dropFirst(4)))
        }
        if text.hasPrefix("[ ] ") {
            return (false, String(text.dropFirst(4)))
        }
        return (nil, text)
    }

    private static func parseTableDelimiterRow(_ rawLine: String) -> [KikoMarkdownTableAlignment]? {
        let trimmed = rawLine.trimmingCharacters(in: .whitespaces)
        guard trimmed.contains("|"), trimmed.contains("-") else { return nil }
        let rawCells = splitRawPipeSegments(trimmed)
        guard !rawCells.isEmpty else { return nil }

        var alignments: [KikoMarkdownTableAlignment] = []
        for cell in rawCells {
            let token = cell.trimmingCharacters(in: .whitespaces)
            guard !token.isEmpty else { return nil }
            let hasLeadingColon = token.hasPrefix(":")
            let hasTrailingColon = token.hasSuffix(":")
            var core = token
            if hasLeadingColon { core.removeFirst() }
            if hasTrailingColon && !core.isEmpty { core.removeLast() }
            guard core.count >= 3, core.allSatisfy({ $0 == "-" }) else {
                return nil
            }
            if hasLeadingColon && hasTrailingColon {
                alignments.append(.center)
            } else if hasTrailingColon {
                alignments.append(.trailing)
            } else {
                alignments.append(.leading)
            }
        }
        return alignments
    }

    private static func splitTableCells(_ rawLine: String, columnCount: Int) -> [String] {
        var segments = splitRawPipeSegments(rawLine.trimmingCharacters(in: .whitespaces))
            .map { $0.trimmingCharacters(in: .whitespaces) }
        if segments.count < columnCount {
            segments.append(contentsOf: Array(repeating: "", count: columnCount - segments.count))
        } else if segments.count > columnCount {
            segments = Array(segments.prefix(columnCount))
        }
        return segments
    }

    private static func splitRawPipeSegments(_ trimmedLine: String) -> [String] {
        var work = trimmedLine
        if work.hasPrefix("|") { work.removeFirst() }
        if work.hasSuffix("|") { work.removeLast() }
        return work.components(separatedBy: "|")
    }
}
