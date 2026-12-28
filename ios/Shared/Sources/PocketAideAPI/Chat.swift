import Foundation

// PRD-1: the chat tab is one long conversation with the user's codex session
// on session-platform. A send is answered at once (202) and the reply arrives
// through GET /api/chat, so the screen polls while one is pending.

public struct ChatConversation: Codable, Hashable, Sendable {
    public let id: Int64
    public let title: String
    /// The codex session answering this conversation, empty until the first
    /// message opens one. The screen names it when it archives (PRD-1 AC15),
    /// so the archive cannot land on a session that took over since.
    public let sessionID: String

    enum CodingKeys: String, CodingKey {
        case id, title
        case sessionID = "session_id"
    }

    public init(id: Int64, title: String, sessionID: String = "") {
        self.id = id
        self.title = title
        self.sessionID = sessionID
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        sessionID = try container.decodeIfPresent(String.self, forKey: .sessionID) ?? ""
    }
}

public struct ChatMessage: Codable, Hashable, Identifiable, Sendable {
    public let id: Int64
    public let role: String
    public let content: String
    public let createdAt: Int64

    enum CodingKeys: String, CodingKey {
        case id, role, content
        case createdAt = "created_at"
    }

    public var isMine: Bool { role == "user" }
}

public extension Array where Element == ChatMessage {
    /// These messages and `newer` together, each id once, oldest first.
    ///
    /// Merging by id is what makes a page read safe to apply twice: a previous
    /// page is bounded by a cursor, so the retry of a read whose answer never
    /// arrived is the same page, and applying it again changes nothing. It is
    /// also what keeps the order right whichever direction a page came from —
    /// older in front, newer at the end.
    func merging(_ newer: [ChatMessage]) -> [ChatMessage] {
        var byID: [Int64: ChatMessage] = [:]
        for message in self + newer {
            byID[message.id] = message
        }
        return byID.values.sorted { $0.id < $1.id }
    }
}

public struct ChatPending: Codable, Hashable, Sendable {
    public let content: String
    public let startedAt: Int64

    enum CodingKeys: String, CodingKey {
        case content
        case startedAt = "started_at"
    }

    public init(content: String = "", startedAt: Int64 = 0) {
        self.content = content
        self.startedAt = startedAt
    }
}

public struct ChatQueued: Codable, Hashable, Sendable {
    public let id: String
    public let content: String
    public let queuedAt: Int64

    enum CodingKeys: String, CodingKey {
        case id
        case content
        case queuedAt = "queued_at"
    }

    public init(id: String = "", content: String = "", queuedAt: Int64 = 0) {
        self.id = id
        self.content = content
        self.queuedAt = queuedAt
    }
}

/// The conversation as the server answers it — one page of it, never all of it.
///
/// `hasMore` and `prevCursor` belong to the newest page only: they say that the
/// conversation goes on before this page and what to ask for it by. An
/// incremental read (`?after=`) leaves them out, because what came after the
/// last read says nothing about the far past — so they are read on a first page
/// and ignored on a merge.
public struct ChatThread: Codable, Sendable {
    public let conversation: ChatConversation
    public let messages: [ChatMessage]
    public let pending: ChatPending?
    public let queued: ChatQueued?
    public let hasMore: Bool?
    public let prevCursor: Int64?

    enum CodingKeys: String, CodingKey {
        case conversation, messages, pending, queued
        case hasMore = "has_more"
        case prevCursor = "prev_cursor"
    }
}

/// One page of the conversation's past, oldest first.
public struct ChatMessagePage: Codable, Sendable {
    public let messages: [ChatMessage]
    public let hasMore: Bool?
    public let prevCursor: Int64?

    enum CodingKeys: String, CodingKey {
        case messages
        case hasMore = "has_more"
        case prevCursor = "prev_cursor"
    }
}

/// The message being written but not sent, and the conversation it was written
/// in.
///
/// It is held beside the conversation rather than by the chat tab's view so
/// that leaving the tab does not take the words with it. Nothing of this
/// reaches disk: coming back within the app is what it is for, and a restart
/// starts empty.
public struct ChatDraft: Hashable, Sendable {
    /// What keeps two conversations' drafts apart. `nil` is a draft written
    /// before any conversation was known, which the first one read adopts; any
    /// *other* conversation arriving means these words were written somewhere
    /// else, and they are dropped rather than shown under it.
    public let conversationID: Int64?
    public var text: String

    public init(conversationID: Int64? = nil, text: String = "") {
        self.conversationID = conversationID
        self.text = text
    }

    public func belonging(to conversationID: Int64) -> ChatDraft {
        guard let owner = self.conversationID else {
            return ChatDraft(conversationID: conversationID, text: text)
        }
        if owner == conversationID { return self }
        return ChatDraft(conversationID: conversationID)
    }
}

/// A send either went out at once or, with a reply already in progress, is
/// held to go right after (PRD-1 AC1, 2026-11-09 개정).
public enum ChatSendOutcome: Sendable {
    case sent(ChatMessage)
    case queued(ChatQueued)
}

public struct ChatPluginRefresh: Codable, Hashable, Sendable {
    public let state: String
    public let revision: String?
    public let added: [String]
    public let updated: [String]
    public let removed: [String]

    public var changedCount: Int { added.count + updated.count + removed.count }

    public var notice: String {
        if state == "unconfigured" { return "이 대화에는 새로 받을 스킬이 없어요." }
        if changedCount == 0 { return "스킬이 이미 최신이에요." }
        return "스킬을 새로 받았어요 — 추가 \(added.count) · 수정 \(updated.count) · 삭제 \(removed.count). 다음 답부터 반영돼요."
    }
}

public enum ChatError: Hashable, Sendable {
    case busy
    case noConversation
    case tooLarge
    case unreachable
    case slotsBusy
    case failed

    public static let maxMessageBytes = 16 * 1024

    public init(_ error: Error, refreshing: Bool = false) {
        switch error as? APIError {
        case let .badStatus(status, body)?:
            switch status {
            case 409: self = refreshing && body.contains("send a message first") ? .noConversation : .busy
            case 413: self = .tooLarge
            case 503: self = body.contains(APIError.authPoolExhaustedCode) ? .slotsBusy : .unreachable
            case 502, 504: self = .unreachable
            default: self = .failed
            }
        case .transport?, .missingBaseURL?:
            self = .unreachable
        default:
            self = .failed
        }
    }

    public var message: String {
        switch self {
        case .busy: return "이전 답이 끝난 뒤에 다시 해 주세요."
        case .noConversation: return "먼저 메시지를 한 번 보내 주세요."
        case .tooLarge: return "메시지가 너무 깁니다."
        case .unreachable: return "세션 플랫폼에 연결하지 못했어요. 잠시 뒤 다시 시도해 주세요."
        case .slotsBusy: return "로그인 슬롯이 모두 사용 중이에요. 다른 세션이 끝난 뒤 다시 시도해 주세요."
        case .failed: return "요청을 처리하지 못했어요."
        }
    }
}

/// Where the web addresses in a message are, so the screen can make them
/// tappable — the ChatGPT sign-in a codex session asks for arrives as one.
/// Punctuation that ends a sentence is not part of the address, and neither is
/// a closing bracket the address never opened — so `(https://x.io/a)를` and
/// `[PR](https://x.io/pull/1)을` stop before the `)`, while
/// `https://x.io/wiki/A_(b)` keeps its own pair.
public func chatLinkRanges(in text: String) -> [Range<String.Index>] {
    let trailing: Set<Character> = [".", ",", ";", ":", "!", "?", "'", "\""]
    let closers: [Character: Character] = [")": "(", "]": "[", "}": "{"]
    var ranges: [Range<String.Index>] = []
    var searchStart = text.startIndex
    while let match = text.range(of: #"https?://[^\s<>"'`]+"#, options: .regularExpression, range: searchStart..<text.endIndex) {
        var end = match.upperBound
        var open: [Character: Int] = [:]
        var index = match.lowerBound
        while index < match.upperBound {
            let c = text[index]
            if closers.values.contains(c) {
                open[c, default: 0] += 1
            } else if let opener = closers[c] {
                if open[opener, default: 0] == 0 {
                    end = index
                    break
                }
                open[opener, default: 0] -= 1
            }
            index = text.index(after: index)
        }
        while end > match.lowerBound, trailing.contains(text[text.index(before: end)]) {
            end = text.index(before: end)
        }
        if text.distance(from: match.lowerBound, to: end) > "https://".count {
            ranges.append(match.lowerBound..<end)
        }
        searchStart = match.upperBound
    }
    return ranges
}

struct ChatSendPayload: Encodable {
    let content: String
    /// Photos already uploaded that this message carries. Omitted when there
    /// are none, so a send with no attachments is byte-identical to what the
    /// app sent before attachments existed.
    let attachmentIds: [String]?

    enum CodingKeys: String, CodingKey {
        case content
        case attachmentIds = "attachment_ids"
    }

    init(content: String, attachmentIds: [String]? = nil) {
        self.content = content
        self.attachmentIds = attachmentIds
    }
}

struct ChatSendResponse: Decodable {
    let message: ChatMessage?
    let queued: ChatQueued?
}

struct ChatEmptyPayload: Encodable {}

public extension APIClient {
    /// The newest `limit` messages of the conversation, with what is in
    /// progress on it. This is what opening the screen reads — one page, not
    /// the conversation, which on a long one was megabytes
    /// (PRD-AI채팅.AC1, 2026-11-28 개정).
    func chatLatest(limit: Int) async throws -> ChatThread {
        try await get("/api/chat?limit=\(limit)", authenticated: true)
    }

    /// Only the messages after `afterID`, or `.notModified` when nothing changed since `etag`.
    func chat(after afterID: Int64, ifNoneMatch etag: String?) async throws -> ConditionalResponse<ChatThread> {
        try await getConditional("/api/chat?after=\(afterID)", ifNoneMatch: etag, authenticated: true)
    }

    /// The page of the conversation right before `beforeID`, oldest first —
    /// what 「이전 대화 더 보기」 reads.
    ///
    /// Its own route, so a page of the past carries no reply in progress and no
    /// waiting message: prepending history must not touch what the screen is
    /// showing of either.
    func chatMessages(before beforeID: Int64, limit: Int) async throws -> ChatMessagePage {
        try await get("/api/chat/messages?before=\(beforeID)&limit=\(limit)", authenticated: true)
    }

    /// Always safe to call whether or not a reply is in progress: the
    /// server sends at once when it can, and otherwise holds the message
    /// to send right after (PRD-1 AC1, 2026-11-09 개정).
    func sendChatMessage(_ content: String, attachmentIds: [String] = []) async throws -> ChatSendOutcome {
        let payload = ChatSendPayload(content: content, attachmentIds: attachmentIds.isEmpty ? nil : attachmentIds)
        let response: ChatSendResponse = try await post("/api/chat/messages", body: payload, authenticated: true)
        if let message = response.message {
            return .sent(message)
        }
        guard let queued = response.queued else {
            throw APIError.badStatus(200, "chat send answered with neither a message nor a queued one")
        }
        return .queued(queued)
    }

    /// Drops the message held for after the reply in progress, if it has
    /// not already been sent.
    func cancelQueuedChatMessage(id: String) async throws {
        let escaped = id.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? id
        try await delete("/api/chat/queue?id=\(escaped)", authenticated: true)
    }

    func refreshChatPlugins() async throws -> ChatPluginRefresh {
        try await post("/api/chat/refresh-plugins", body: ChatEmptyPayload(), authenticated: true)
    }

}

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
        case .unsupported: return "JPEG·PNG 사진만 보낼 수 있어요."
        case .tooLarge: return "사진이 너무 커요. 10 MiB 이하만 보낼 수 있어요."
        case .tooMany: return "한 메시지에 넣을 수 있는 사진 수를 넘었어요."
        case .tooLargeTogether: return "사진 용량 합계가 너무 커요. 20 MiB 이하로 줄여 주세요."
        case .unreadable: return "사진을 읽지 못했어요."
        case .cameraDenied: return "카메라 권한이 없어 촬영할 수 없어요. 설정에서 허용하면 촬영할 수 있어요."
        case .network: return "사진을 보내지 못했어요. 잠시 뒤 다시 시도해 주세요."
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
