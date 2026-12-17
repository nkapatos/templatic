import XCTest
import SwiftTreeSitter
import TreeSitterTemplc

final class TreeSitterTemplcTests: XCTestCase {
    func testCanLoadGrammar() throws {
        let parser = Parser()
        let language = Language(language: tree_sitter_templc())
        XCTAssertNoThrow(try parser.setLanguage(language),
                         "Error loading Templc grammar")
    }
}
