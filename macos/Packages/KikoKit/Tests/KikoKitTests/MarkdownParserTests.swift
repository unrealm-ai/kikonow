import Testing
@testable import KikoUI

@Suite("Block-Level & Streaming Markdown Parser")
struct MarkdownParserTests {
    @Test("Parses headings, checklists, blockquotes, GFM tables, and closed code blocks")
    func parsesRichGFMDocument() {
        let doc = """
        # Release Report

        > Ready for final sign-off.

        | Module | Coverage | Status |
        | :--- | :---: | ---: |
        | KikoDomain | 100% | Pass |
        | KikoUI | 95% | Pass |

        - [x] Build passes
        - [ ] Ship notarized DMG

        ```swift
        let ok = true
        print(ok)
        ```
        """

        let blocks = KikoMarkdownParser.parse(doc)
        #expect(blocks.count == 5)

        if case .heading(_, let level, let title) = blocks[0] {
            #expect(level == 1)
            #expect(title == "Release Report")
        } else {
            Issue.record("Expected H1 heading at index 0")
        }

        if case .blockquote(_, let quote) = blocks[1] {
            #expect(quote == "Ready for final sign-off.")
        } else {
            Issue.record("Expected blockquote at index 1")
        }

        if case .table(_, let headers, let alignments, let rows) = blocks[2] {
            #expect(headers == ["Module", "Coverage", "Status"])
            #expect(alignments == [.leading, .center, .trailing])
            #expect(rows.count == 2)
            #expect(rows[0] == ["KikoDomain", "100%", "Pass"])
        } else {
            Issue.record("Expected GFM table at index 2")
        }

        if case .list(_, let isOrdered, let items) = blocks[3] {
            #expect(!isOrdered)
            #expect(items.count == 2)
            #expect(items[0].checkboxState == true)
            #expect(items[0].text == "Build passes")
            #expect(items[1].checkboxState == false)
        } else {
            Issue.record("Expected checklist at index 3")
        }

        if case .codeBlock(_, let language, let code, let isClosed) = blocks[4] {
            #expect(language == "swift")
            #expect(code == "let ok = true\nprint(ok)")
            #expect(isClosed)
        } else {
            Issue.record("Expected closed fenced code block at index 4")
        }
    }

    @Test("Gracefully parses unclosed mid-stream fenced code block with isClosed == false")
    func parsesUnclosedStreamingCodeFence() {
        let partialStream = """
        正在生成配置示例：

        ```json
        {
          "minimumOS": "15.0"
        """

        let blocks = KikoMarkdownParser.parse(partialStream)
        #expect(blocks.count == 2)

        if case .codeBlock(_, let language, let code, let isClosed) = blocks[1] {
            #expect(language == "json")
            #expect(code.contains("\"minimumOS\": \"15.0\""))
            #expect(!isClosed)
        } else {
            Issue.record("Expected unclosed streaming code block at index 1")
        }
    }
}
