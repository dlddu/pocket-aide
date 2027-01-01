import Foundation

/// A send either went out at once or, with a reply already in progress, is
/// held to go right after (PRD-1 AC1, 2026-11-09 개정).
public enum ChatSendOutcome: Sendable {
    case sent(ChatMessage)
    case queued(ChatQueued)
    /// Handed over, but whether it was taken is not known. Only the same key may ask again.
    case unconfirmed
    /// This key's message was cancelled before it went out.
    case canceled
}

struct ChatSendPayload: Encodable {
    let content: String
    /// Photos already uploaded that this message carries. Omitted when there
    /// are none, so a send with no attachments is byte-identical to what the
    /// app sent before attachments existed.
    let attachmentIds: [String]?
    let topicID: Int64?
    let clientKey: String?

    enum CodingKeys: String, CodingKey {
        case content
        case attachmentIds = "attachment_ids"
        case topicID = "topic_id"
        case clientKey = "client_key"
    }

    init(content: String, attachmentIds: [String]? = nil, topicID: Int64? = nil, clientKey: String? = nil) {
        self.content = content
        self.attachmentIds = attachmentIds
        self.topicID = topicID
        self.clientKey = clientKey
    }
}

struct ChatSendResponse: Decodable {
    struct Receipt: Decodable { let state: String? }

    let message: ChatMessage?
    let queued: ChatQueued?
    let send: Receipt?
}

public extension APIClient {
    /// The page with a message in it, or the one right after it; in one topic, 0 for the whole conversation.
    func chatMessages(at messageID: Int64, after: Bool, topicID: Int64, limit: Int) async throws -> ChatMessagePage {
        let path = topicID == 0 ? "/api/chat/messages" : "/api/chat/topics/\(topicID)/messages"
        return try await get("\(path)?\(after ? "after" : "around")=\(messageID)&limit=\(limit)", authenticated: true)
    }

    /// Always safe to call whether or not a reply is in progress: the
    /// server sends at once when it can, and otherwise holds the message
    /// to send right after (PRD-1 AC1, 2026-11-09 개정).
    func sendChatMessage(_ content: String, attachmentIds: [String] = [], topicID: Int64 = 0, clientKey: String? = nil) async throws -> ChatSendOutcome {
        let payload = ChatSendPayload(
            content: content,
            attachmentIds: attachmentIds.isEmpty ? nil : attachmentIds,
            topicID: topicID == 0 ? nil : topicID,
            clientKey: clientKey
        )
        let response: ChatSendResponse = try await post("/api/chat/messages", body: payload, authenticated: true)
        if let message = response.message {
            return .sent(message)
        }
        guard let queued = response.queued else {
            switch response.send?.state {
            case "canceled": return .canceled
            case "unconfirmed", "refused": return .unconfirmed
            default: break
            }
            throw APIError.badStatus(200, "chat send answered with neither a message nor a queued one")
        }
        return .queued(queued)
    }
}

/// The files a refused request named that the server no longer has. Nothing of that request was taken.
public func goneChatAttachments(_ error: Error) -> Set<String> {
    struct Gone: Decodable {
        let code: String
        let attachment_ids: [String]
    }
    guard case let .badStatus(_, body)? = error as? APIError,
          let named = try? JSONDecoder().decode(Gone.self, from: Data(body.utf8)), named.code == "attachments_gone" else { return [] }
    return Set(named.attachment_ids)
}

public extension [ChatAttachment] {
    mutating func mark(gone: Set<String>) {
        for at in indices where gone.contains(self[at].id) { self[at].gone = true }
    }
}

public extension ChatAttachmentError {
    /// Why a file of `bytes` cannot join `held`, before uploading it; nil when it can.
    static func refusal(held: [ChatAttachment], adding bytes: Int) -> ChatAttachmentError? {
        if held.count >= maxAttachmentsPerMessage { return .tooMany }
        if bytes > maxAttachmentBytes { return .tooLarge }
        let total = held.reduce(0) { $0 + Int($1.bytes) }
        return total + bytes > maxMessageAttachmentBytes ? .tooLargeTogether : nil
    }
}
