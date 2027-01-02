import CryptoKit
import PocketAideStorage
import XCTest
@testable import PocketAideAPI

private final class OriginalStub: URLProtocol {
    nonisolated(unsafe) static var answer: (status: Int, body: Data) = (200, Data())
    nonisolated(unsafe) static var failure: URLError?
    nonisolated(unsafe) static var paths: [String] = []

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url else { return }
        Self.paths.append(url.path)
        if let failure = Self.failure {
            client?.urlProtocol(self, didFailWithError: failure)
            return
        }
        let response = HTTPURLResponse(url: url, statusCode: Self.answer.status, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Self.answer.body)
        client?.urlProtocolDidFinishLoading(self)
    }
}

private struct SignedIn: TokenStoring {
    func load() throws -> TokenBundle? {
        TokenBundle(accessToken: "access", refreshToken: nil, expiresAt: Date(timeIntervalSinceNow: 3600))
    }

    func save(_ bundle: TokenBundle) throws {}
    func clear() throws {}
}

/// Reading a sent file back (PRD-AI채팅 AC1). Synthetic bytes only.
final class ChatSentOriginalTests: XCTestCase {
    private let key = SentOriginalKey(messageID: 7, position: 2)
    private let body = Data((0..<4096).map { UInt8(truncatingIfNeeded: $0 * 31) })

    private var api: APIClient {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [OriginalStub.self]
        return APIClient(
            baseURL: URL(string: "http://localhost")!,
            tokenStore: SignedIn(),
            session: URLSession(configuration: config)
        )
    }

    private func sent(kind: String = "pdf", until: Int64? = nil) -> SentAttachment {
        SentAttachment(
            filename: "report.pdf",
            kind: kind,
            bytes: Int64(body.count),
            sha256: SHA256.hash(data: body).map { String(format: "%02x", $0) }.joined(),
            original: "available",
            originalUntil: until
        )
    }

    override func setUp() {
        OriginalStub.answer = (200, body)
        OriginalStub.failure = nil
        OriginalStub.paths = []
    }

    private func refusal() async -> SentOriginalError? {
        do {
            _ = try await api.chatSentOriginal(key, attachment: sent())
            return nil
        } catch {
            return error as? SentOriginalError
        }
    }

    func testTheFileArrivesByteForByte() async throws {
        let read = try await api.chatSentOriginal(key, attachment: sent())
        XCTAssertEqual(read, body)
        XCTAssertEqual(OriginalStub.paths, ["/api/chat/messages/7/attachments/2/content"])
    }

    func testAFileThatIsNotTheOneSentIsNotHandedOver() async {
        OriginalStub.answer = (200, Data(body.reversed()))
        let error = await refusal()
        XCTAssertEqual(error, .damaged)
    }

    func testGoneForGoodAndFailedForNowAreToldApart() async {
        let cases: [(Int, String, SentOriginalError)] = [
            (410, #"{"code":"attachment_expired"}"#, .expired),
            (410, #"{"code":"attachment_gone"}"#, .gone),
            (404, #"{"code":"attachment_not_found"}"#, .notFound),
            (500, #"{"code":"attachment_failed"}"#, .failed),
        ]
        for (status, answer, want) in cases {
            OriginalStub.answer = (status, Data(answer.utf8))
            let error = await refusal()
            XCTAssertEqual(error, want)
        }
        OriginalStub.failure = URLError(.networkConnectionLost)
        let error = await refusal()
        XCTAssertEqual(error, .network)
        XCTAssertTrue(SentOriginalError.allCases.filter(\.isFinal).allSatisfy { !$0.canRetry })
        XCTAssertTrue(SentOriginalError.network.canRetry)
    }

    func testTheHistorySaysWhichOriginalsCanBeRead() throws {
        let message = try JSONDecoder().decode(ChatMessage.self, from: Data(#"""
        {"id":1,"role":"user","content":"","created_at":1,"attachments":[
          {"filename":"a.png","kind":"png","bytes":1,"sha256":"a","original":"available","original_until":99},
          {"filename":"b.pdf","kind":"pdf","bytes":1,"sha256":"b","original":"expired"},
          {"filename":"c.txt","kind":"text","bytes":1,"sha256":"c","original":"gone"},
          {"filename":"d.jpg","kind":"jpeg","bytes":1,"sha256":"d"}]}
        """#.utf8))
        XCTAssertEqual(message.attachments.map(\.unavailable), [nil, .expired, .gone, .unknown])
        XCTAssertEqual(message.attachments.map(\.isPhoto), [true, false, false, true])
        XCTAssertEqual(message.attachments[0].originalUntil, 99)
    }

    func testAPhotoIsNotShownFromMemoryAfterItExpired() async throws {
        let photo = sent(kind: "png", until: 100)
        let api = api
        let key = key
        let fetch: @Sendable () async throws -> Data = { try await api.chatSentOriginal(key, attachment: photo) }

        let fresh = SentPhotoCache(now: { Date(timeIntervalSince1970: 10) })
        _ = try await fresh.read(key, attachment: photo, fetch: fetch)
        _ = try await fresh.read(key, attachment: photo, fetch: fetch)
        XCTAssertEqual(OriginalStub.paths.count, 1)

        let expired = SentPhotoCache(now: { Date(timeIntervalSince1970: 100) })
        _ = try await expired.read(key, attachment: photo, fetch: fetch)
        _ = try await expired.read(key, attachment: photo, fetch: fetch)
        XCTAssertEqual(OriginalStub.paths.count, 3)
    }
}
