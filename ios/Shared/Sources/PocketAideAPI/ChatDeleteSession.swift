import Foundation

// Deleting the codex session answering the chat tab's one conversation (PRD-1
// AC17). Only the session goes: the history and a waiting message stay.

public struct ChatDeleteSessionResult: Codable, Hashable, Sendable {
    public let sessionID: String
    public let alreadyGone: Bool

    enum CodingKeys: String, CodingKey {
        case sessionID = "session_id"
        case alreadyGone = "already_gone"
    }

    public var notice: String {
        alreadyGone
            ? "세션이 이미 없어서 연결만 끊었어요. 저장된 대화는 그대로이고, 다음 메시지는 새 세션이 받아요."
            : "세션을 삭제했어요. 저장된 대화는 그대로이고, 다음 메시지는 새 세션이 받아요."
    }
}

/// Why the session was not deleted. None of them costs the conversation.
public enum ChatDeleteSessionError: Hashable, Sendable {
    case noSession
    case sessionChanged
    case busy
    case unreachable
    case failed

    public init(_ error: Error) {
        switch error as? APIError {
        case let .badStatus(status, body)?:
            if body.contains("\"chat_delete_session_none\"") {
                self = .noSession
            } else if body.contains("\"chat_delete_session_changed\"") {
                self = .sessionChanged
            } else if body.contains("\"chat_delete_session_busy\"") {
                self = .busy
            } else {
                self = [502, 503, 504].contains(status) ? .unreachable : .failed
            }
        case .transport?, .missingBaseURL?:
            self = .unreachable
        default:
            self = .failed
        }
    }

    /// The screen's idea of the session is stale, so it reads the conversation again.
    public var rereadsConversation: Bool { self == .sessionChanged || self == .noSession }

    public var message: String {
        switch self {
        case .noSession: return "이 대화를 맡은 세션이 없어요. 저장된 대화는 그대로예요."
        case .sessionChanged: return "그 사이 다른 세션이 이 대화를 맡아 삭제하지 않았어요. 지금 담당 세션을 다시 읽었으니 확인하고 다시 해 주세요."
        case .busy: return "세션이 답을 쓰는 중이라 삭제하지 않았어요. 답이 끝난 뒤에 다시 해 주세요."
        case .unreachable: return "세션 플랫폼에 연결하지 못해 삭제를 확인하지 못했어요. 대화는 그대로예요. 잠시 뒤 다시 시도해 주세요."
        case .failed: return "세션을 삭제하지 못했어요. 대화는 그대로예요."
        }
    }
}

public extension APIClient {
    /// Deletes `sessionID`, the session the person confirmed. Refused if
    /// another session answers this conversation by now.
    func deleteChatSession(sessionID: String) async throws -> ChatDeleteSessionResult {
        try await post("/api/chat/delete-session", body: ChatArchivePayload(sessionID: sessionID), authenticated: true)
    }
}
