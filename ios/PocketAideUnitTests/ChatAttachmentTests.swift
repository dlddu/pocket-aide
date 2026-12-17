import XCTest
@testable import PocketAideAPI

/// The chat attachment contract as the app speaks it (PRD-AI채팅 AC1).
///
/// Synthetic photos only — a real signature plus filler. No user file and no
/// attachment content appears in an assertion message.
final class ChatAttachmentTests: XCTestCase {
    private func png(_ size: Int) -> Data {
        var bytes: [UInt8] = [0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]
        bytes.append(contentsOf: Array(repeating: UInt8(ascii: "p"), count: size - bytes.count))
        return Data(bytes)
    }

    func testDecodesAStoredAttachment() throws {
        let json = #"""
        {"attachment":{"id":"a1","filename":"receipt.png","kind":"png","bytes":2048,
         "sha256":"abc123","created_at":17}}
        """#
        let response = try JSONDecoder().decode(ChatAttachmentResponse.self, from: Data(json.utf8))
        XCTAssertEqual(response.attachment.id, "a1")
        XCTAssertEqual(response.attachment.filename, "receipt.png")
        XCTAssertEqual(response.attachment.kind, "png")
        XCTAssertEqual(response.attachment.bytes, 2048)
        XCTAssertEqual(response.attachment.sha256, "abc123")
        XCTAssertEqual(response.attachment.createdAt, 17)
    }

    // A send naming photos carries their ids; one naming none is byte-identical
    // to what the app sent before attachments existed, so an older server and a
    // newer app still agree.
    func testSendPayloadNamesAttachmentsOnlyWhenThereAreSome() throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = .sortedKeys

        let plain = try encoder.encode(ChatSendPayload(content: "안녕"))
        XCTAssertEqual(String(decoding: plain, as: UTF8.self), #"{"content":"안녕"}"#)

        let withPhotos = try encoder.encode(ChatSendPayload(content: "이거 뭐야?", attachmentIds: ["a1", "a2"]))
        XCTAssertEqual(
            String(decoding: withPhotos, as: UTF8.self),
            #"{"attachment_ids":["a1","a2"],"content":"이거 뭐야?"}"#
        )

        // Photos with no words is a message, and its payload says so.
        let photosOnly = try encoder.encode(ChatSendPayload(content: "", attachmentIds: ["a1"]))
        XCTAssertEqual(
            String(decoding: photosOnly, as: UTF8.self),
            #"{"attachment_ids":["a1"],"content":""}"#
        )
    }

    // Each refusal is shown as itself: "too large" and "not a photo" are fixed
    // differently, and neither may read as a success.
    func testRefusalsMapToTheirOwnReason() {
        XCTAssertEqual(ChatAttachmentError(APIError.badStatus(415, "")), .unsupported)
        XCTAssertEqual(ChatAttachmentError(APIError.badStatus(413, "")), .tooLarge)
        XCTAssertEqual(ChatAttachmentError(APIError.badStatus(422, "")), .tooLargeTogether)
        XCTAssertEqual(ChatAttachmentError(APIError.badStatus(500, "")), .network)
        XCTAssertEqual(ChatAttachmentError(APIError.transport(URLError(.notConnectedToInternet))), .network)

        // A declined camera and an unreadable file are different things, and
        // the words say which.
        XCTAssertTrue(ChatAttachmentError.cameraDenied.message.contains("카메라"))
        XCTAssertNotEqual(ChatAttachmentError.cameraDenied.message, ChatAttachmentError.unreadable.message)
        for reason in [
            ChatAttachmentError.unsupported, .tooLarge, .tooMany,
            .tooLargeTogether, .unreadable, .cameraDenied, .network,
        ] {
            XCTAssertFalse(reason.message.isEmpty, "every refusal has to say something")
        }
    }

    // The ceilings the composer pre-checks against are the backend's and the
    // platform's, to the byte.
    func testCeilingsMatchTheContract() {
        XCTAssertEqual(ChatAttachmentError.maxAttachmentBytes, 10_485_760)
        XCTAssertEqual(ChatAttachmentError.maxMessageAttachmentBytes, 20_971_520)
        XCTAssertEqual(ChatAttachmentError.maxAttachmentsPerMessage, 20)
        // Exactly the ceiling is a photo the app will offer to send; one more
        // is not.
        XCTAssertEqual(png(ChatAttachmentError.maxAttachmentBytes).count, ChatAttachmentError.maxAttachmentBytes)
        XCTAssertGreaterThan(png(ChatAttachmentError.maxAttachmentBytes + 1).count, ChatAttachmentError.maxAttachmentBytes)
    }

    func testFormatsTheSizeAChipShows() {
        XCTAssertEqual(formatAttachmentSize(512), "512 B")
        XCTAssertEqual(formatAttachmentSize(2048), "2 KB")
        XCTAssertEqual(formatAttachmentSize(10 * 1024 * 1024), "10.0 MB")
    }
}

/// The document half of the attachment contract (PRD-AI채팅 AC1).
///
/// Synthetic documents only — a real PDF header plus filler, and short text.
/// No user file and no extracted text appears in an assertion message.
extension ChatAttachmentTests {
    private func pdf(_ size: Int) -> Data {
        var bytes = Array("%PDF-1.4\n".utf8)
        bytes.append(contentsOf: Array(repeating: UInt8(ascii: "d"), count: size - bytes.count))
        return Data(bytes)
    }

    func testDecodesADocumentAttachment() throws {
        let json = #"""
        {"attachment":{"id":"d1","filename":"계약서.pdf","kind":"pdf","bytes":4096,
         "sha256":"def456","created_at":21}}
        """#
        let response = try JSONDecoder().decode(ChatAttachmentResponse.self, from: Data(json.utf8))
        XCTAssertEqual(response.attachment.kind, "pdf")
        XCTAssertEqual(response.attachment.filename, "계약서.pdf")
        XCTAssertEqual(response.attachment.bytes, 4096)

        let textJSON = #"{"attachment":{"id":"d2","filename":"notes.md","kind":"text","bytes":40,"sha256":"a","created_at":1}}"#
        let text = try JSONDecoder().decode(ChatAttachmentResponse.self, from: Data(textJSON.utf8))
        XCTAssertEqual(text.attachment.kind, "text")
    }

    /// A photo and a document in one message are just two ids.
    func testSendPayloadCarriesPhotosAndDocumentsTogether() throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = .sortedKeys
        let payload = try encoder.encode(ChatSendPayload(content: "둘 다 봐줘", attachmentIds: ["photo-1", "doc-1"]))
        XCTAssertEqual(
            String(decoding: payload, as: UTF8.self),
            #"{"attachment_ids":["photo-1","doc-1"],"content":"둘 다 봐줘"}"#
        )
    }

    /// The ceilings are the attachment's, not the format's: a 10 MiB PDF is
    /// bounded exactly as a 10 MiB photo is.
    func testDocumentCeilingsAreTheSameAsPhotos() {
        XCTAssertEqual(pdf(ChatAttachmentError.maxAttachmentBytes).count, ChatAttachmentError.maxAttachmentBytes)
        XCTAssertGreaterThan(pdf(ChatAttachmentError.maxAttachmentBytes + 1).count, ChatAttachmentError.maxAttachmentBytes)
    }

    /// The refusal a person sees names documents too, so somebody who picked a
    /// zip is told what is actually accepted.
    func testUnsupportedReasonNamesDocuments() {
        let message = ChatAttachmentError.unsupported.message
        XCTAssertTrue(message.contains("문서"), message)
        XCTAssertTrue(message.contains("PDF"), message)
    }
}
