import XCTest
@testable import PocketAideAPI

/// What a sent message says it carried, as the app reads it back (PRD-AI채팅
/// AC1).
///
/// The question is the one a person asks days later — "what did I send here?"
/// — so these are about decoding the history, not about sending. Synthetic
/// filenames only; no user file and no attachment content appears here.
final class ChatSentAttachmentTests: XCTestCase {
    private func decode(_ json: String) throws -> ChatMessage {
        try JSONDecoder().decode(ChatMessage.self, from: Data(json.utf8))
    }

    func testAReopenedMessageNamesTheFilesItCarried() throws {
        let message = try decode(#"""
        {"id":7,"role":"user","content":"이거 봐줘","created_at":17,
         "attachments":[
           {"filename":"receipt.jpg","kind":"jpeg","bytes":2048,"sha256":"abc"},
           {"filename":"budget.pdf","kind":"pdf","bytes":4096,"sha256":"def"}
         ]}
        """#)
        XCTAssertEqual(message.attachments.count, 2)
        // In the order they were attached, because that is the message.
        XCTAssertEqual(message.attachments[0].filename, "receipt.jpg")
        XCTAssertEqual(message.attachments[0].kind, "jpeg")
        XCTAssertEqual(message.attachments[0].bytes, 2048)
        XCTAssertEqual(message.attachments[0].sha256, "abc")
        XCTAssertEqual(message.attachments[1].filename, "budget.pdf")
    }

    // A message of files with no words is still a message, and still says what
    // it carried — that is the case an empty bubble used to swallow.
    func testAFileOnlyMessageStillNamesItsFile() throws {
        let message = try decode(#"""
        {"id":8,"role":"user","content":"","created_at":18,
         "attachments":[{"filename":"holiday.png","kind":"png","bytes":512,"sha256":"a"}]}
        """#)
        XCTAssertTrue(message.content.isEmpty)
        XCTAssertEqual(message.attachments.first?.filename, "holiday.png")
    }

    // An older backend does not send the field at all. That has to read as "it
    // carried nothing", not as a malformed message — one missing key must not
    // fail the whole conversation.
    func testAMessageWithoutTheFieldCarriesNothing() throws {
        let message = try decode(#"{"id":9,"role":"user","content":"그냥 텍스트","created_at":19}"#)
        XCTAssertTrue(message.attachments.isEmpty)
        XCTAssertEqual(message.content, "그냥 텍스트")
    }

    func testAWholeConversationDecodesWithAndWithoutAttachments() throws {
        let json = #"""
        {"conversation":{"id":1,"title":"receipt.jpg","session_id":"s1"},
         "messages":[
           {"id":1,"role":"user","content":"","created_at":1,
            "attachments":[{"filename":"receipt.jpg","kind":"jpeg","bytes":10,"sha256":"a"}]},
           {"id":2,"role":"assistant","content":"영수증이네요","created_at":2}
         ],
         "pending":null,"queued":null}
        """#
        let thread = try JSONDecoder().decode(ChatThread.self, from: Data(json.utf8))
        XCTAssertEqual(thread.messages.count, 2)
        XCTAssertEqual(thread.messages[0].attachments.count, 1)
        XCTAssertTrue(thread.messages[1].attachments.isEmpty)
        // A conversation opened with a file and no words takes the file's name
        // as its title, so it can be picked out of the list.
        XCTAssertEqual(thread.conversation.title, "receipt.jpg")
    }

    // The chip's words are the same ones the composer uses, so a file reads
    // the same before and after it is sent.
    func testTheChipSaysNameFormatAndSize() {
        let attachment = SentAttachment(filename: "note.txt", kind: "text", bytes: 2048, sha256: "a")
        let label = "\(attachment.filename) · \(attachment.kind.uppercased()) · \(formatAttachmentSize(attachment.bytes))"
        XCTAssertEqual(label, "note.txt · TEXT · 2 KB")
    }
}
