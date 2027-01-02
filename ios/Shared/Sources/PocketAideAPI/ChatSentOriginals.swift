import CryptoKit
import Foundation

/// One file of one sent message. The position tells two files of one name apart.
public struct SentOriginalKey: Hashable, Sendable {
    public let messageID: Int64
    public let position: Int

    public init(messageID: Int64, position: Int) {
        self.messageID = messageID
        self.position = position
    }
}

/// Why a sent file cannot be shown or saved, in the words the chat shows.
public enum SentOriginalError: Error, Hashable, Sendable, CaseIterable {
    case expired
    case gone
    case unknown
    case notFound
    case network
    case failed
    case damaged
    case unreadable
    case notSaved

    public var message: String {
        switch self {
        case .expired: return "보관 기간이 지나 원본이 삭제됐어요. 파일 정보만 남아 있어요."
        case .gone: return "서버에 원본이 남아 있지 않아요. 파일 정보만 남아 있어요."
        case .unknown: return "원본에 연결된 정보가 없어 열 수 없어요."
        case .notFound: return "이 첨부를 열 수 없어요."
        case .network: return "연결이 끊겨 파일을 받지 못했어요."
        case .failed: return "파일을 받지 못했어요. 잠시 뒤 다시 시도해 주세요."
        case .damaged: return "받은 파일이 보낸 파일과 달라 쓰지 않았어요."
        case .unreadable: return "사진을 화면에 표시할 수 없어요. 저장은 할 수 있어요."
        case .notSaved: return "기기에 저장하지 못했어요. 저장 위치와 남은 공간을 확인해 주세요."
        }
    }

    /// The file is not coming back, so neither showing nor saving it is offered again.
    public var isFinal: Bool {
        switch self {
        case .expired, .gone, .unknown, .notFound: return true
        case .network, .failed, .damaged, .unreadable, .notSaved: return false
        }
    }

    public var canRetry: Bool { !isFinal && self != .unreadable }

    public init(_ error: Error) {
        switch error {
        case let known as SentOriginalError:
            self = known
        case APIError.transport:
            self = .network
        case APIError.badStatus(410, let body):
            self = body.contains("\"attachment_expired\"") ? .expired : .gone
        case APIError.badStatus(404, _):
            self = .notFound
        default:
            self = .failed
        }
    }
}

public extension SentAttachment {
    var isPhoto: Bool { kind == "jpeg" || kind == "png" }

    /// What the history already says about the original, or nil when it can be read.
    var unavailable: SentOriginalError? {
        switch original {
        case "available": return nil
        case "expired": return .expired
        case "gone": return .gone
        default: return .unknown
        }
    }
}

public extension APIClient {
    /// Reads one sent file and hands it over only if it is byte for byte the one that was sent.
    func chatSentOriginal(_ key: SentOriginalKey, attachment: SentAttachment) async throws -> Data {
        let data: Data
        do {
            data = try await getBytes("/api/chat/messages/\(key.messageID)/attachments/\(key.position)/content")
        } catch {
            try Task.checkCancellation()
            throw SentOriginalError(error)
        }
        let digest = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
        guard digest == attachment.sha256 else { throw SentOriginalError.damaged }
        return data
    }
}

/// The photos already read, in memory only. A copy on disk would outlive the
/// server's twenty-four hours, which is the retention this must not extend.
public actor SentPhotoCache {
    private var held: [SentOriginalKey: Data] = [:]
    private var order: [SentOriginalKey] = []
    private let limit: Int
    private let now: @Sendable () -> Date

    public init(limit: Int = 24 * 1024 * 1024, now: @escaping @Sendable () -> Date = { Date() }) {
        self.limit = limit
        self.now = now
    }

    public func read(
        _ key: SentOriginalKey,
        attachment: SentAttachment,
        fetch: @Sendable () async throws -> Data
    ) async throws -> Data {
        if let until = attachment.originalUntil, until <= Int64(now().timeIntervalSince1970) {
            drop(key)
        }
        if let data = held[key] {
            return data
        }
        let data = try await fetch()
        drop(key)
        held[key] = data
        order.append(key)
        while held.values.reduce(0, { $0 + $1.count }) > limit, let oldest = order.first {
            drop(oldest)
        }
        return data
    }

    private func drop(_ key: SentOriginalKey) {
        held[key] = nil
        order.removeAll { $0 == key }
    }
}
