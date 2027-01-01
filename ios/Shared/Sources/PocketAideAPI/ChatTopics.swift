import Foundation

// PRD-AI채팅 AC17~AC20: topics line up what to talk about next over the one
// conversation. They share its AI context; only what a message belongs to, and
// what is shown, is kept apart.

/// Where the topics stand, as every conversation read carries it. A moved `rev` means re-read the list.
public struct ChatTopicStatus: Codable, Hashable, Sendable {
    public var activeID: Int64
    public var activeTitle: String
    public var waiting: Int
    public var held: Int
    public var rev: Int64

    enum CodingKeys: String, CodingKey {
        case activeID = "active_id"
        case activeTitle = "active_title"
        case waiting, held, rev
    }

    public init(activeID: Int64 = 0, activeTitle: String = "", waiting: Int = 0, held: Int = 0, rev: Int64 = 0) {
        self.activeID = activeID
        self.activeTitle = activeTitle
        self.waiting = waiting
        self.held = held
        self.rev = rev
    }
}

public struct ChatTopicSummary: Codable, Hashable, Sendable {
    public let agreed: String
    public let result: String
    public let open: String
    public let next: String
    /// The topic went on after this was written.
    public let stale: Bool
}

public struct ChatTopicInvestigation: Codable, Hashable, Sendable {
    public let state: String
    public let question: String
    public let result: String
    public let at: Int64

    public var isOngoing: Bool { state == "queued" || state == "running" }

    public var label: String {
        switch state {
        case "queued": return "조사 대기 중"
        case "running": return "조사 중"
        case "failed": return "조사 실패"
        default: return "조사 완료"
        }
    }
}

public struct ChatTopicTask: Codable, Hashable, Identifiable, Sendable {
    public let taskID: String
    public let title: String
    public let source: String

    public var id: String { taskID }

    enum CodingKeys: String, CodingKey {
        case taskID = "task_id"
        case title, source
    }
}

/// A task of the session, as far as a topic shows it. It is only read: what the
/// person does about a task is done where it is now.
public struct ChatTask: Codable, Hashable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let status: String
    public let description: String?
    public let completionCriteria: String?

    enum CodingKeys: String, CodingKey {
        case id, title, status, description
        case completionCriteria = "completion_criteria"
    }

    public var awaitsReview: Bool { status == "review" }

    public var statusLabel: String {
        switch status {
        case "review": return "검토"
        case "running": return "진행"
        case "planned": return "예정"
        case "completed": return "완료"
        case "cancelled": return "취소"
        default: return "알 수 없음"
        }
    }
}

struct ChatTaskList: Decodable { let tasks: [ChatTask] }

public struct ChatTopicNote: Codable, Hashable, Identifiable, Sendable {
    public let id: Int64
    public let content: String
    public let delivered: Bool
    public let createdAt: Int64
    public let attachments: [SentAttachment]?

    enum CodingKeys: String, CodingKey {
        case id, content, delivered, attachments
        case createdAt = "created_at"
    }
}

public struct ChatTopic: Codable, Hashable, Identifiable, Sendable {
    public enum State: String, Codable, Sendable {
        case active, waiting, held, done

        public var label: String {
            switch self {
            case .active: return "진행 중"
            case .waiting: return "대기"
            case .held: return "보류"
            case .done: return "마무리"
            }
        }
    }

    public let id: Int64
    public let title: String
    public let state: State
    public let position: Int64
    public let summary: ChatTopicSummary?
    public let proposal: String?
    public let investigation: ChatTopicInvestigation?
    public let tasks: [ChatTopicTask]?
    public let noteCount: Int
    public let pendingNotes: Int
    public let lastMessageID: Int64
    public let notes: [ChatTopicNote]?

    enum CodingKeys: String, CodingKey {
        case id, title, state, position, summary, proposal, investigation, tasks, notes
        case noteCount = "note_count"
        case pendingNotes = "pending_notes"
        case lastMessageID = "last_message_id"
    }

    public var name: String { title.isEmpty ? "제목 만드는 중" : title }

    /// The AI thinks this one can be wrapped up. Only the person's tap does it.
    public var proposesWrapUp: Bool { state == .active && proposal == "wrap_up" }

    /// How many of the linked tasks are among `reviews`, the ones waiting for the person's review.
    public func reviewsWaiting(_ reviews: Set<String>) -> Int {
        (tasks ?? []).filter { reviews.contains($0.taskID) }.count
    }

    public func line(reviews: Set<String> = []) -> String {
        var parts = [state.label]
        if pendingNotes > 0 { parts.append("전달 전 메모 \(pendingNotes)") }
        if let investigation { parts.append(investigation.label) }
        if let tasks, !tasks.isEmpty { parts.append("작업 \(tasks.count)") }
        if reviewsWaiting(reviews) > 0 { parts.append("검토 기다림 \(reviewsWaiting(reviews))") }
        if proposesWrapUp { parts.append("마무리 제안") }
        return parts.joined(separator: " · ")
    }
}

/// Why a topic action did not happen. Each refusal has its own code because each is a different thing to do next.
public enum ChatTopicError: Hashable, Sendable {
    case empty, keyReused, tooLarge, tooManyFiles, attachmentGone, orderChanged, notFound, stateChanged
    case activeChanged, investigating, taskNotFound, taskMoved, tasksUnavailable, unreachable, failed

    public init(_ error: Error) {
        switch error as? APIError {
        case let .badStatus(status, body)?:
            let codes: [(String, ChatTopicError)] = [
                ("topic_empty", .empty), ("client_key_reused", .keyReused), ("topic_order_changed", .orderChanged),
                ("topic_not_found", .notFound), ("topic_state", .stateChanged),
                ("topic_active_changed", .activeChanged), ("topic_resolution_required", .activeChanged),
                ("topic_investigation_active", .investigating), ("task_not_found", .taskNotFound),
                ("attachments_gone", .attachmentGone), ("topic_task_moved", .taskMoved), ("tasks_unavailable", .tasksUnavailable),
            ]
            if let named = codes.first(where: { body.contains("\"\($0.0)\"") }) {
                self = named.1
                return
            }
            switch status {
            case 404: self = .attachmentGone
            case 413: self = .tooLarge
            case 422: self = .tooManyFiles
            case 502, 503, 504: self = .unreachable
            default: self = .failed
            }
        case .transport?, .missingBaseURL?: self = .unreachable
        default: self = .failed
        }
    }

    public var message: String {
        switch self {
        case .empty: return "제목이나 내용, 첨부 중 하나는 있어야 해요."
        case .keyReused: return "저장하던 내용이 바뀌어 저장하지 않았어요. 다시 저장해 주세요."
        case .tooLarge: return "내용이 너무 길어요. 16 KB 이하로 줄여 주세요."
        case .tooManyFiles: return "첨부가 너무 많아요. 개수나 용량을 줄여 주세요."
        case .attachmentGone: return "보관 기한이 지난 첨부가 있어 저장하지 않았어요. 표시된 첨부를 빼거나 다시 골라 주세요. 글과 다른 첨부는 그대로예요."
        case .orderChanged: return "그 사이 대기 순서가 바뀌었어요. 새 순서를 불러왔으니 다시 옮겨 주세요."
        case .notFound: return "이 주제를 찾지 못했어요."
        case .stateChanged: return "그 사이 주제 상태가 바뀌었어요. 지금 상태를 다시 불러왔어요."
        case .activeChanged: return "그 사이 진행 중인 주제가 바뀌었어요. 확인하고 다시 골라 주세요."
        case .investigating: return "이미 사전 조사를 하고 있어요."
        case .taskNotFound: return "이 작업을 찾지 못했어요."
        case .taskMoved: return "그 사이 이 작업의 연결이 바뀌었어요. 지금 연결을 다시 불러왔어요."
        case .tasksUnavailable: return "지금은 작업 목록을 읽지 못해 연결할 수 없어요."
        case .unreachable: return "서버에 연결하지 못했어요. 쓴 내용은 그대로 두었으니 다시 시도해 주세요."
        case .failed: return "요청을 처리하지 못했어요."
        }
    }
}

struct ChatTopicList: Decodable { let topics: [ChatTopic] }

struct ChatTopicCreatePayload: Encodable {
    let title: String
    let note: String
    let attachmentIds: [String]
    let front: Bool
    let investigate: Bool
    let clientKey: String

    enum CodingKeys: String, CodingKey {
        case title, note, front, investigate
        case attachmentIds = "attachment_ids"
        case clientKey = "client_key"
    }
}

struct ChatTopicPatchPayload: Encodable {
    var title: String?
    var state: String?
    var dismissProposal: Bool?

    enum CodingKeys: String, CodingKey {
        case title, state
        case dismissProposal = "dismiss_proposal"
    }
}

struct ChatTopicNotePayload: Encodable {
    let content: String
    let attachmentIds: [String]
    let clientKey: String

    enum CodingKeys: String, CodingKey {
        case content
        case attachmentIds = "attachment_ids"
        case clientKey = "client_key"
    }
}

struct ChatTopicActivatePayload: Encodable {
    let expectedActiveID: Int64
    let resolution: String?

    enum CodingKeys: String, CodingKey {
        case expectedActiveID = "expected_active_id"
        case resolution
    }
}

struct ChatTopicInvestigatePayload: Encodable { let question: String? }
struct ChatTopicOrderPayload: Encodable { let ids: [Int64] }

struct ChatTopicTaskPayload: Encodable {
    let fromTopicID: Int64?

    enum CodingKeys: String, CodingKey { case fromTopicID = "from_topic_id" }
}

private let topicsPath = "/api/chat/topics"

public extension APIClient {
    func chatTopics(query: String = "") async throws -> [ChatTopic] {
        let asked = query.trimmingCharacters(in: .whitespacesAndNewlines)
            .addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? ""
        let list: ChatTopicList = try await get(asked.isEmpty ? topicsPath : "\(topicsPath)?q=\(asked)", authenticated: true)
        return list.topics
    }

    func chatTopic(_ id: Int64) async throws -> ChatTopic {
        try await get("\(topicsPath)/\(id)", authenticated: true)
    }

    /// The topic's own messages; `before` 0 asks for the newest page.
    func chatTopicMessages(_ id: Int64, before: Int64, limit: Int) async throws -> ChatMessagePage {
        try await get("\(topicsPath)/\(id)/messages?limit=\(limit)" + (before > 0 ? "&before=\(before)" : ""), authenticated: true)
    }

    func createChatTopic(
        title: String, note: String, attachmentIds: [String], front: Bool, investigate: Bool, clientKey: String
    ) async throws -> ChatTopic {
        try await post(topicsPath, body: ChatTopicCreatePayload(
            title: title, note: note, attachmentIds: attachmentIds,
            front: front, investigate: investigate, clientKey: clientKey
        ))
    }

    func renameChatTopic(_ id: Int64, title: String) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(title: title))
    }

    func setChatTopicState(_ id: Int64, _ state: ChatTopic.State) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(state: state.rawValue))
    }

    func dismissChatTopicProposal(_ id: Int64) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(dismissProposal: true))
    }

    /// Makes `id` the active topic. `expectedActiveID` is the one the person was
    /// shown, so a choice made about one topic is never applied to another.
    func activateChatTopic(_ id: Int64, expectedActiveID: Int64, resolution: ChatTopic.State?) async throws -> ChatTopic {
        try await post("\(topicsPath)/\(id)/activate", body: ChatTopicActivatePayload(
            expectedActiveID: expectedActiveID, resolution: resolution?.rawValue
        ))
    }

    func addChatTopicNote(_ id: Int64, content: String, attachmentIds: [String], clientKey: String) async throws -> ChatTopic {
        try await post("\(topicsPath)/\(id)/notes", body: ChatTopicNotePayload(
            content: content, attachmentIds: attachmentIds, clientKey: clientKey
        ))
    }

    func investigateChatTopic(_ id: Int64, question: String) async throws -> ChatTopic {
        let asked = question.trimmingCharacters(in: .whitespacesAndNewlines)
        return try await post("\(topicsPath)/\(id)/investigate", body: ChatTopicInvestigatePayload(question: asked.isEmpty ? nil : asked))
    }

    func orderChatTopics(_ ids: [Int64]) async throws {
        let _: EmptyResponse = try await put("\(topicsPath)/order", body: ChatTopicOrderPayload(ids: ids))
    }

    /// The tasks of the session answering the chat.
    func chatTasks() async throws -> [ChatTask] {
        let list: ChatTaskList = try await get("/api/chat/tasks", authenticated: true)
        return list.tasks
    }

    /// Links a task, or with `from` takes the link over from that topic in one step.
    func linkChatTopicTask(_ id: Int64, taskID: String, from: Int64? = nil) async throws -> ChatTopic {
        try await put(taskPath(id, taskID), body: ChatTopicTaskPayload(fromTopicID: from))
    }

    func unlinkChatTopicTask(_ id: Int64, taskID: String) async throws {
        try await delete(taskPath(id, taskID), authenticated: true)
    }
}

private func taskPath(_ id: Int64, _ taskID: String) -> String {
    "\(topicsPath)/\(id)/tasks/\(taskID.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? taskID)"
}

// MARK: - what only this device knows

/// What was being written for one topic, or for the general conversation.
public struct ChatComposerSave: Codable, Hashable, Sendable {
    public var text: String
    public var attachments: [ChatAttachment]

    public init(text: String = "", attachments: [ChatAttachment] = []) {
        self.text = text
        self.attachments = attachments
    }

    public var isEmpty: Bool {
        text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && attachments.isEmpty
    }
}

/// The key one request went out under, with what it said.
public struct ChatKeyed: Codable, Hashable, Sendable {
    public let key: String
    public let said: String
}

/// A message the server is holding, kept so it can be asked about again as the same message.
public struct ChatHeldSend: Codable, Hashable, Sendable {
    public let queuedID: String
    public let key: String
    public let content: String
    public let attachmentIds: [String]
    public let topicID: Int64

    public init(queuedID: String, key: String, content: String, attachmentIds: [String], topicID: Int64) {
        self.queuedID = queuedID
        self.key = key
        self.content = content
        self.attachmentIds = attachmentIds
        self.topicID = topicID
    }
}

/// A topic being registered.
public struct ChatTopicRegister: Codable, Hashable, Sendable {
    public var title = ""
    public var note = ""
    public var attachments: [ChatAttachment] = []
    public var front = false
    public var investigate = false
    /// The composer this was lifted from, which registering empties and cancelling does not.
    public var from: Int64?
    public var fromText = ""

    public init() {}

    public var isEmpty: Bool {
        (title + note).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && attachments.isEmpty
    }
}

public enum ChatShelf: String, Codable, Sendable { case none, topics, archive }

/// Everything about topics that only this device knows, for one conversation.
/// A conversation belongs to one person, so keeping a book per conversation is
/// also what keeps two people on one device apart.
public struct ChatTopicBook: Codable, Hashable, Sendable {
    /// The topic that was on screen, 0 for the whole conversation.
    public var topicID: Int64 = 0
    public var shelf: ChatShelf = .none
    public var composers: [Int64: ChatComposerSave] = [:]
    public var keys: [String: ChatKeyed] = [:]
    public var held: ChatHeldSend?
    public var register: ChatTopicRegister?
    /// The message each reading stood on; absent means the end.
    public var anchors: [Int64: Int64] = [:]
    /// The newest message of each topic that was on screen, which is what makes a later one new.
    public var seen: [Int64: Int64] = [:]

    public init() {}

    /// The key for `said` in `slot`: the one already there when it said the
    /// same, so the same request tried again, after a restart too, keeps it.
    public mutating func key(_ slot: String, said: String) -> String {
        if let kept = keys[slot], kept.said == said { return kept.key }
        let key = "app-" + UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
        keys[slot] = ChatKeyed(key: key, said: said)
        return key
    }
}

/// One row per server and conversation.
public struct ChatTopicStore {
    private let defaults: UserDefaults
    private let server: String

    public init(defaults: UserDefaults = .standard, server: String) {
        self.defaults = defaults
        self.server = server
    }

    private func name(_ conversationID: Int64) -> String { "chat.topics.\(server)#\(conversationID)" }

    /// An unreadable book reads as an empty one: losing a draft is better than a chat that cannot open.
    public func load(_ conversationID: Int64) -> ChatTopicBook {
        defaults.data(forKey: name(conversationID))
            .flatMap { try? JSONDecoder().decode(ChatTopicBook.self, from: $0) } ?? ChatTopicBook()
    }

    public func save(_ conversationID: Int64, _ book: ChatTopicBook) {
        guard let data = try? JSONEncoder().encode(book) else { return }
        defaults.set(data, forKey: name(conversationID))
    }
}

/// One topic's own messages, paged apart from the whole conversation's.
public struct ChatTopicPage: Sendable {
    public var messages: [ChatMessage] = []
    public var hasOlder = false
    public var olderCursor: Int64 = 0
    public var isLoading = false
    public var isRead = false
    public var error: ChatError?

    public init() {}

    /// Takes in what the conversation's reads brought for the same topic.
    /// Older messages than the page reaches are left for it to page back to:
    /// taking them would leave a hole nobody could see.
    public mutating func merge(_ newer: [ChatMessage], topicID: Int64) {
        guard isRead else { return }
        let from = hasOlder || isLoading ? messages.first?.id ?? .max : 0
        let mine = newer.filter { $0.topicID == topicID && $0.id >= from }
        if !mine.isEmpty { messages = messages.merging(mine) }
    }
}
