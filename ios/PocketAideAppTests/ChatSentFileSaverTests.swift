import PocketAideAPI
import UIKit
import XCTest

@testable import PocketAide

/// Saving a sent file to the device (PRD-AI채팅 AC1). Synthetic files only.
@MainActor
final class ChatSentFileSaverTests: XCTestCase {
    private let key = SentOriginalKey(messageID: 1, position: 0)

    private func settle(_ saver: ChatSentFileSaver) async {
        for _ in 0..<200 where saver.phase == .reading {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
    }

    func testTheSaveScreenIsGivenTheFileUnderItsOwnName() async throws {
        let saver = ChatSentFileSaver()
        let body = Data("# 합성 메모\r\n".utf8)
        saver.start(key, filename: "메모 1.md") { body }
        await settle(saver)

        let url = try XCTUnwrap(saver.export?.url)
        XCTAssertEqual(saver.phase, .choosing)
        XCTAssertEqual(url.lastPathComponent, "메모 1.md")
        XCTAssertEqual(try Data(contentsOf: url), body)

        saver.finish(saved: true)
        XCTAssertEqual(saver.phase, .saved)
        XCTAssertFalse(FileManager.default.fileExists(atPath: url.path))
        saver.finish(saved: false)
        XCTAssertEqual(saver.phase, .saved)
    }

    func testLeavingTheSaveScreenKeepsNothing() async throws {
        let saver = ChatSentFileSaver()
        saver.start(key, filename: "a.txt") { Data("a".utf8) }
        await settle(saver)
        let url = try XCTUnwrap(saver.export?.url)
        saver.finish(saved: false)
        XCTAssertNil(saver.phase)
        XCTAssertFalse(FileManager.default.fileExists(atPath: url.path))
    }

    func testAFailedReadOpensNoSaveScreen() async {
        let saver = ChatSentFileSaver()
        saver.start(key, filename: "a.txt") { throw SentOriginalError.network }
        await settle(saver)
        XCTAssertEqual(saver.phase, .failed(.network))
        XCTAssertNil(saver.export)
    }

    func testAPhotoIsDecodedToItsOwnColour() throws {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let png = UIGraphicsImageRenderer(size: CGSize(width: 64, height: 48), format: format).pngData {
            UIColor.red.setFill()
            $0.fill(CGRect(x: 0, y: 0, width: 64, height: 48))
        }
        let image = try XCTUnwrap(decodeSentPhoto(png, maxPixel: 32))
        XCTAssertEqual(image.size, CGSize(width: 32, height: 24))
        XCTAssertNil(decodeSentPhoto(Data("not a photo".utf8), maxPixel: 32))
    }
}
