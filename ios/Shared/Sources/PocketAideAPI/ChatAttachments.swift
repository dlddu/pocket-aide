import Foundation

/// One photo the composer is holding for the next message (PRD-AI채팅 AC1).
///
/// The bytes are on the server once this exists; the app keeps only what a chip
/// shows — a name, a format and a size — plus the id a send names and the hash,
/// which makes "the photo that arrived is the photo I picked" checkable without
/// reading the file back.
public struct ChatAttachment: Codable, Hashable, Identifiable, Sendable {
    public let id: String
    public let filename: String
    public let kind: String
    public let bytes: Int64
    public let sha256: String
    public let createdAt: Int64

    enum CodingKeys: String, CodingKey {
        case id, filename, kind, bytes, sha256
        case createdAt = "created_at"
    }

    public init(id: String, filename: String, kind: String, bytes: Int64, sha256: String, createdAt: Int64 = 0) {
        self.id = id
        self.filename = filename
        self.kind = kind
        self.bytes = bytes
        self.sha256 = sha256
        self.createdAt = createdAt
    }
}

struct ChatAttachmentResponse: Decodable {
    let attachment: ChatAttachment
}

/// Why one photo could not be attached, in the words the composer shows.
public enum ChatAttachmentError: Hashable, Sendable {
    case unsupported
    case tooLarge
    case tooMany
    case tooLargeTogether
    case unreadable
    case cameraDenied
    case network

    public var message: String {
        switch self {
        case .unsupported: return "보낼 수 없는 형식이에요. 사진(JPEG·PNG)과 문서(PDF·텍스트)만 보낼 수 있어요."
        case .tooLarge: return "파일이 너무 커요. 10 MiB 이하만 보낼 수 있어요."
        case .tooMany: return "한 메시지에 넣을 수 있는 첨부 수를 넘었어요."
        case .tooLargeTogether: return "첨부 용량 합계가 너무 커요. 20 MiB 이하로 줄여 주세요."
        case .unreadable: return "파일을 읽지 못했어요."
        case .cameraDenied: return "카메라 권한이 없어 촬영할 수 없어요. 설정에서 허용하면 촬영할 수 있어요."
        case .network: return "첨부를 보내지 못했어요. 잠시 뒤 다시 시도해 주세요."
        }
    }

    public init(_ error: Error) {
        if case .badStatus(let status, _) = error as? APIError ?? .transport(error) {
            switch status {
            case 415: self = .unsupported
            case 413: self = .tooLarge
            case 422: self = .tooLargeTogether
            default: self = .network
            }
            return
        }
        self = .network
    }

    /// Per-file and per-message ceilings, matching the backend and the platform.
    public static let maxAttachmentBytes = 10 * 1024 * 1024
    public static let maxMessageAttachmentBytes = 20 * 1024 * 1024
    public static let maxAttachmentsPerMessage = 20
}

extension APIClient {
    /// Uploads one photo for the next message and returns what the server stored.
    public func uploadChatAttachment(filename: String, bytes: Data) async throws -> ChatAttachment {
        let escaped = filename.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "photo"
        let response: ChatAttachmentResponse = try await postBytes(
            "/api/chat/attachments?filename=\(escaped)",
            bytes: bytes
        )
        return response.attachment
    }

    /// Removes a photo the person took off the message before sending it.
    public func deleteChatAttachment(id: String) async throws {
        try await delete("/api/chat/attachments/\(id)")
    }
}

/// Formats a size the way the composer's chip shows it.
public func formatAttachmentSize(_ bytes: Int64) -> String {
    if bytes >= 1024 * 1024 {
        return String(format: "%.1f MB", Double(bytes) / (1024.0 * 1024.0))
    }
    if bytes >= 1024 {
        return "\(bytes / 1024) KB"
    }
    return "\(bytes) B"
}
