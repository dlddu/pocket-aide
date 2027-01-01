import Foundation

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
