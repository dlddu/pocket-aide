import Foundation
import PocketAideStorage

public struct AuthConfig: Codable, Equatable, Sendable {
    public let issuer: String
    public let clientId: String
    public let redirectUri: String
    public let audience: String

    enum CodingKeys: String, CodingKey {
        case issuer
        case clientId = "client_id"
        case redirectUri = "redirect_uri"
        case audience
    }
}

public struct MeResponse: Codable, Equatable, Sendable {
    public let id: Int
    public let sub: String
}

public struct DeviceTokenRegistration: Encodable, Sendable {
    public let token: String
    public let name: String?
    public init(token: String, name: String? = nil) {
        self.token = token
        self.name = name
    }
}

/// The answer to a conditional GET.
public enum ConditionalResponse<T> {
    case notModified
    case fresh(T, etag: String?)
}

extension ConditionalResponse: Sendable where T: Sendable {}

public enum APIError: Error, CustomStringConvertible {
    case badStatus(Int, String)
    case decoding(Error)
    case transport(Error)
    case missingBaseURL

    /// The backend's code for a 503 whose cause is exhausted session login
    /// slots, not a disabled platform.
    public static let authPoolExhaustedCode = "auth_pool_exhausted"

    public var isAuthPoolExhausted: Bool {
        if case .badStatus(503, let body) = self { return body.contains(Self.authPoolExhaustedCode) }
        return false
    }

    public var description: String {
        switch self {
        case .badStatus(let s, let body): return "HTTP \(s): \(body)"
        case .decoding(let e): return "decode: \(e)"
        case .transport(let e): return "transport: \(e)"
        case .missingBaseURL: return "BackendBaseURL is not configured"
        }
    }
}

public extension APIClient {
    /// PUT states what the caller wants, so repeating it is safe.
    func put<Input: Encodable, Output: Decodable>(
        _ path: String,
        body: Input,
        authenticated: Bool = true,
        decodeAs: Output.Type = Output.self
    ) async throws -> Output {
        let data = try await send(method: "PUT", path: path, body: body, authenticated: authenticated)
        return try decodeResponse(Output.self, from: data)
    }
}

public final class APIClient: @unchecked Sendable {
    public let baseURL: URL
    private let session: URLSession
    private let tokenStore: TokenStoring
    private let refresherLock = NSLock()
    private var _refresher: (any TokenRefreshing)?

    public init(baseURL: URL, tokenStore: TokenStoring, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.session = session
        self.tokenStore = tokenStore
    }

    public func setTokenRefresher(_ refresher: any TokenRefreshing) {
        refresherLock.lock()
        _refresher = refresher
        refresherLock.unlock()
    }

    private var refresher: (any TokenRefreshing)? {
        refresherLock.lock()
        defer { refresherLock.unlock() }
        return _refresher
    }

    public static func fromBundle(_ bundle: Bundle = .main, tokenStore: TokenStoring) throws -> APIClient {
        guard let raw = bundle.object(forInfoDictionaryKey: "BackendBaseURL") as? String,
              !raw.isEmpty,
              let url = URL(string: raw) else {
            throw APIError.missingBaseURL
        }
        return APIClient(baseURL: url, tokenStore: tokenStore)
    }

    public func health() async throws {
        _ = try await get("/healthz", authenticated: false, decodeAs: HealthResponse.self)
    }

    public func authConfig() async throws -> AuthConfig {
        try await get("/api/auth/config", authenticated: false, decodeAs: AuthConfig.self)
    }

    public func me() async throws -> MeResponse {
        try await get("/api/me", authenticated: true, decodeAs: MeResponse.self)
    }

    public func registerDeviceToken(_ token: String, name: String? = nil) async throws {
        _ = try await post(
            "/api/device-tokens",
            body: DeviceTokenRegistration(token: token, name: name),
            authenticated: true,
            decodeAs: EmptyResponse.self
        )
    }

    private struct HealthResponse: Codable { let status: String }

    public func get<T: Decodable>(
        _ path: String,
        authenticated: Bool = true,
        decodeAs: T.Type = T.self
    ) async throws -> T {
        let data = try await send(method: "GET", path: path, body: Optional<Empty>.none, authenticated: authenticated)
        return try decodeResponse(T.self, from: data)
    }

    /// A GET that answers `.notModified` when the server's copy still matches `etag`.
    public func getConditional<T: Decodable>(
        _ path: String,
        ifNoneMatch etag: String?,
        authenticated: Bool = true,
        decodeAs: T.Type = T.self
    ) async throws -> ConditionalResponse<T> {
        if authenticated {
            await refreshIfExpired()
        }
        let (data, http) = try await performSend(
            method: "GET",
            path: path,
            body: Optional<Empty>.none,
            authenticated: authenticated,
            ifNoneMatch: etag,
            didRetryAfterRefresh: false
        )
        if http.statusCode == 304 {
            return .notModified
        }
        return .fresh(try decodeResponse(T.self, from: data), etag: http.value(forHTTPHeaderField: "ETag"))
    }

    public func post<Input: Encodable, Output: Decodable>(
        _ path: String,
        body: Input,
        authenticated: Bool = true,
        decodeAs: Output.Type = Output.self
    ) async throws -> Output {
        let data = try await send(method: "POST", path: path, body: body, authenticated: authenticated)
        return try decodeResponse(Output.self, from: data)
    }

    public func patch<Input: Encodable, Output: Decodable>(
        _ path: String,
        body: Input,
        authenticated: Bool = true,
        decodeAs: Output.Type = Output.self
    ) async throws -> Output {
        let data = try await send(method: "PATCH", path: path, body: body, authenticated: authenticated)
        return try decodeResponse(Output.self, from: data)
    }

    /// POSTs raw bytes — one chat photo — and decodes the answer.
    ///
    /// Separate from `post` because that one encodes a body as JSON. The bytes
    /// ride as an octet-stream, which is what the backend's attachment route
    /// reads, and the answer is metadata rather than the file. The body stays a
    /// `Data` so the 401 refresh retry can send it again; a stream could not be.
    public func postBytes<Output: Decodable>(
        _ path: String,
        bytes: Data,
        authenticated: Bool = true,
        decodeAs: Output.Type = Output.self
    ) async throws -> Output {
        let data = try await sendRaw(method: "POST", path: path, bytes: bytes, authenticated: authenticated)
        return try decodeResponse(Output.self, from: data)
    }

    public func delete(_ path: String, authenticated: Bool = true) async throws {
        _ = try await send(method: "DELETE", path: path, body: Optional<Empty>.none, authenticated: authenticated)
    }

    private struct Empty: Encodable {}

    static func url(_ base: URL, _ path: String) -> URL {
        let parts = path.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false)
        let url = base.appendingPathComponent(String(parts[0]))
        guard parts.count == 2, var components = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return url }
        components.percentEncodedQuery = String(parts[1])
        return components.url ?? url
    }

    private func send<Input: Encodable>(
        method: String,
        path: String,
        body: Input?,
        authenticated: Bool
    ) async throws -> Data {
        if authenticated {
            await refreshIfExpired()
        }
        return try await performSend(
            method: method,
            path: path,
            body: body,
            authenticated: authenticated,
            ifNoneMatch: nil,
            didRetryAfterRefresh: false
        ).0
    }

    private func performSend<Input: Encodable>(
        method: String,
        path: String,
        body: Input?,
        authenticated: Bool,
        ifNoneMatch: String?,
        didRetryAfterRefresh: Bool
    ) async throws -> (Data, HTTPURLResponse) {
        var req = URLRequest(url: APIClient.url(baseURL, path))
        req.httpMethod = method
        if let ifNoneMatch {
            // URLSession answers a conditional request from its own cache and
            // hides the 304 unless the cache is bypassed.
            req.cachePolicy = .reloadIgnoringLocalCacheData
            req.setValue(ifNoneMatch, forHTTPHeaderField: "If-None-Match")
        }
        if authenticated, let token = try tokenStore.load()?.accessToken {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try APIClient.encoder.encode(body)
        }
        let (data, response): (Data, URLResponse)
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            throw APIError.transport(error)
        }
        guard let http = response as? HTTPURLResponse else {
            throw APIError.transport(URLError(.badServerResponse))
        }
        if authenticated,
           http.statusCode == 401,
           !didRetryAfterRefresh,
           let refresher,
           (try? tokenStore.load()?.refreshToken) != nil {
            do {
                _ = try await refresher.refresh()
            } catch {
                throw APIError.badStatus(http.statusCode, String(data: data, encoding: .utf8) ?? "")
            }
            return try await performSend(
                method: method,
                path: path,
                body: body,
                authenticated: authenticated,
                ifNoneMatch: ifNoneMatch,
                didRetryAfterRefresh: true
            )
        }
        if ifNoneMatch != nil, http.statusCode == 304 {
            return (data, http)
        }
        guard (200..<300).contains(http.statusCode) else {
            throw APIError.badStatus(http.statusCode, String(data: data, encoding: .utf8) ?? "")
        }
        return (data, http)
    }

    /// `performSend` for a raw body, with the same 401-refresh retry.
    ///
    /// Written out rather than folded into `performSend` because that one is
    /// generic over an `Encodable` body it serializes; the photo is already
    /// bytes, and re-encoding it as JSON would be both wrong and a copy. The
    /// body is a `Data`, so the retry after a refresh sends the same bytes
    /// again — a stream would be spent by the first attempt.
    private func sendRaw(
        method: String,
        path: String,
        bytes: Data,
        authenticated: Bool,
        didRetryAfterRefresh: Bool = false
    ) async throws -> Data {
        if authenticated, !didRetryAfterRefresh {
            await refreshIfExpired()
        }
        var req = URLRequest(url: APIClient.url(baseURL, path))
        req.httpMethod = method
        if authenticated, let token = try tokenStore.load()?.accessToken {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        req.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
        req.httpBody = bytes
        let (data, response): (Data, URLResponse)
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            throw APIError.transport(error)
        }
        guard let http = response as? HTTPURLResponse else {
            throw APIError.transport(URLError(.badServerResponse))
        }
        if authenticated,
           http.statusCode == 401,
           !didRetryAfterRefresh,
           let refresher,
           (try? tokenStore.load()?.refreshToken) != nil {
            do {
                _ = try await refresher.refresh()
            } catch {
                throw APIError.badStatus(http.statusCode, String(data: data, encoding: .utf8) ?? "")
            }
            return try await sendRaw(
                method: method,
                path: path,
                bytes: bytes,
                authenticated: authenticated,
                didRetryAfterRefresh: true
            )
        }
        guard (200..<300).contains(http.statusCode) else {
            throw APIError.badStatus(http.statusCode, String(data: data, encoding: .utf8) ?? "")
        }
        return data
    }

    private func refreshIfExpired() async {
        guard let refresher,
              let bundle = try? tokenStore.load(),
              bundle.refreshToken != nil else { return }
        let leeway: TimeInterval = 30
        if bundle.expiresAt.timeIntervalSinceNow < leeway {
            _ = try? await refresher.refresh()
        }
    }

    private func decodeResponse<T: Decodable>(_ type: T.Type, from data: Data) throws -> T {
        if data.isEmpty, let empty = EmptyResponse() as? T {
            return empty
        }
        do {
            return try APIClient.decoder.decode(T.self, from: data)
        } catch {
            throw APIError.decoding(error)
        }
    }

    public struct EmptyResponse: Decodable, Sendable { public init() {} }

    public static let encoder: JSONEncoder = JSONEncoder()

    public static let decoder: JSONDecoder = JSONDecoder()
}
