import Foundation
import PocketAideAPI
import PocketAideStorage
import XCTest

@testable import PocketAide

/// Answers each session route with whatever status the test set for it.
private final class SessionRoutes: URLProtocol {
    static var statuses: [String: Int] = [:]

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url else { return }
        let session = #"{"id":"s1","name":"n","workloadType":"claude-code","state":"active","createdAt":"","lastAccess":""}"#
        let read = #"{"payload":"","nextOffset":0}"#
        let status = Self.statuses[url.lastPathComponent] ?? 200
        guard let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: nil) else { return }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data((url.lastPathComponent == "read" ? read : session).utf8))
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

/// PRD-11 AC8 · AC11.
@MainActor
final class SessionDetailErrorTests: XCTestCase {
    private func makeViewModel() throws -> SessionDetailViewModel {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [SessionRoutes.self]
        let url = try XCTUnwrap(URL(string: "http://stub.local"))
        let api = APIClient(baseURL: url, tokenStore: SignedIn(), session: URLSession(configuration: config))
        let session = AgentSession(id: "s1", name: "n", state: .active, createdAt: "", lastAccess: "")
        return SessionDetailViewModel(session: session, type: nil, api: api)
    }

    override func tearDown() {
        SessionRoutes.statuses = [:]
        super.tearDown()
    }

    func testAnArchiveRefusalOutlivesTheNextPoll() async throws {
        let viewModel = try makeViewModel()
        SessionRoutes.statuses = ["snapshot": 503]
        await viewModel.archive()
        XCTAssertEqual(viewModel.error, .disabled)
        await viewModel.readOutput()
        XCTAssertTrue(viewModel.hasLoadedOutput)
        XCTAssertEqual(viewModel.error, .disabled)
    }

    func testAPollFailureClearsOnceAPollSucceeds() async throws {
        let viewModel = try makeViewModel()
        for status in [409, 502] {
            SessionRoutes.statuses = ["read": status]
            await viewModel.readOutput()
            XCTAssertNotNil(viewModel.error)
            SessionRoutes.statuses = [:]
            await viewModel.readOutput()
            XCTAssertNil(viewModel.error, "\(status)")
        }
    }

    func testTheNextSuccessfulActionReplacesARefusal() async throws {
        let viewModel = try makeViewModel()
        SessionRoutes.statuses = ["snapshot": 503]
        await viewModel.archive()
        SessionRoutes.statuses = [:]
        await viewModel.archive()
        XCTAssertNil(viewModel.error)
    }
}
