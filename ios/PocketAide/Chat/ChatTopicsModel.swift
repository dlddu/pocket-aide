import Foundation
import PocketAideAPI

/// Another topic is active, so the person decides what becomes of it first.
struct ChatTopicSwitch: Hashable {
    let topicID: Int64
    let title: String
    let activeID: Int64
    let activeTitle: String
}

/// What the composer's button does where the person is standing.
enum ChatComposes { case message, note, nothing }

/// The topics over one conversation. It shares the composer with
/// `ChatViewModel`: the view model holds what is being written *here*, and the
/// book holds it for every other topic.
@MainActor
final class ChatTopicsModel: ObservableObject {
    /// Nil until a server that has topics answers; nothing about topics is drawn before that.
    @Published var status: ChatTopicStatus?
    @Published var topics: [ChatTopic] = []
    @Published private(set) var hasLoaded = false
    @Published private(set) var shelf = ChatShelf.none
    /// The topic on screen, 0 for the whole conversation. Looking at one never makes it the active one.
    @Published private(set) var topicID: Int64 = 0
    @Published var detail: ChatTopic?
    @Published var page = ChatTopicPage()
    @Published var past: ChatPast?
    @Published var register: ChatTopicRegister?
    @Published var isSaving = false
    @Published var registerError: String?
    @Published var switching: ChatTopicSwitch?
    @Published private(set) var isActing = false
    @Published private(set) var error: ChatTopicError?
    @Published var notice: String?
    /// Answers that came in for somewhere else while a topic was on screen.
    @Published private(set) var elsewhere = 0
    @Published private(set) var unread: Set<Int64> = []
    @Published private(set) var query = ""
    /// What the search found, nil while nothing is being searched for.
    @Published private(set) var found: [ChatTopic]?

    /// The session's tasks, nil until they are read. Kept apart from the links: a list that cannot be read unlinks nothing.
    @Published var tasks: [ChatTask]?
    @Published var tasksFailed = false

    weak var chat: ChatViewModel?
    var api: APIClient? { chat?.api }
    private let defaults: UserDefaults
    private var store: ChatTopicStore?
    private var owner: Int64?
    private(set) var book = ChatTopicBook()
    private var isStale = true
    private var isSwapping = false
    private var listSeq = 0
    var openSeq = 0
    var detailSeq = 0
    private var searchSeq = 0
    var tasksSeq = 0

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    var isOffered: Bool { status != nil }
    var topic: ChatTopic? {
        if let detail, detail.id == topicID { return detail }
        return topics.first { $0.id == topicID }
    }
    var waiting: [ChatTopic] { topics.filter { $0.state == .waiting } }
    var rows: [ChatTopic] {
        shelf == .archive ? (found ?? topics).filter { $0.state == .done } : topics.filter { $0.state != .done }
    }

    /// What to offer next once nothing is active. Held topics are never offered.
    var next: ChatTopic? { status?.activeID == 0 ? waiting.first : nil }

    var composes: ChatComposes {
        if topicID == 0 { return .message }
        switch topic?.state {
        case .active?: return .message
        case .waiting?, .held?: return .note
        case .done?, nil: return .nothing
        }
    }

    var held: ChatHeldSend? { book.held }
    var anchor: Int64? { book.anchors[topicID] }

    func write(_ change: (inout ChatTopicBook) -> Void) {
        change(&book)
        if let owner { store?.save(owner, book) }
    }

    /// Where the reading here stands; nil is the end.
    func keepReading(at messageID: Int64?) {
        guard book.anchors[topicID] != messageID else { return }
        write { $0.anchors[topicID] = messageID }
    }

    // MARK: what a conversation read brings

    func received(_ view: ChatThread, known: [ChatMessage], merging: Bool) {
        if owner != view.conversation.id { adopt(view.conversation.id) }
        guard let status = view.topics else { return }
        if status.rev != self.status?.rev { isStale = true }
        if view.queued == nil, chat?.isSending != true, book.held != nil { write { $0.held = nil } }
        self.status = status
        if topicID != 0 {
            let ids = Set(known.map(\.id))
            if merging {
                elsewhere += view.messages.filter { !ids.contains($0.id) && !$0.isMine && $0.topicID != topicID }.count
            }
            page.merge(view.messages, topicID: topicID)
        }
        markSeen()
    }

    /// Takes up that conversation's own book, leaving nothing of the one before on screen.
    private func adopt(_ conversationID: Int64) {
        guard let chat else { return }
        let moved = owner != nil
        let typed = ChatComposerSave(text: chat.draft.text, attachments: chat.attachments)
        owner = conversationID
        store = ChatTopicStore(defaults: defaults, server: chat.api?.baseURL.absoluteString ?? "")
        book = store?.load(conversationID) ?? ChatTopicBook()
        openSeq += 1
        listSeq += 1
        isStale = true
        status = nil
        topics = []
        hasLoaded = false
        detail = nil
        page = ChatTopicPage()
        switching = nil
        error = nil
        notice = nil
        elsewhere = 0
        unread = []
        found = nil
        tasksSeq += 1
        tasks = nil
        tasksFailed = false
        query = ""
        shelf = book.shelf
        topicID = book.topicID
        register = book.register
        var saved = book.composers[topicID] ?? ChatComposerSave()
        // Words typed before the first read arrived are newer than the saved ones.
        if !moved, !typed.text.isEmpty { saved.text = typed.text }
        if !moved, !typed.attachments.isEmpty { saved.attachments = typed.attachments }
        swapComposer(saved, conversationID: conversationID)
    }

    private func swapComposer(_ save: ChatComposerSave, conversationID: Int64? = nil) {
        guard let chat else { return }
        isSwapping = true
        chat.draft = ChatDraft(conversationID: conversationID ?? chat.draft.conversationID, text: save.text)
        chat.holdAttachments(save.attachments)
        isSwapping = false
    }

    /// Reads what a conversation read said has moved. A failure stays stale, so the next poll tries again.
    func catchUp() async {
        guard let api, status != nil, isStale else { return }
        listSeq += 1
        let mine = listSeq
        guard let read = try? await api.chatTopics(), mine == listSeq else { return }
        isStale = false
        topics = read
        hasLoaded = true
        write { book in
            let before = book.seen
            book.seen = Dictionary(read.map { ($0.id, before[$0.id] ?? $0.lastMessageID) }, uniquingKeysWith: { $1 })
        }
        markSeen()
        guard topicID != 0 else { return }
        if read.contains(where: { $0.id == topicID }) {
            await readTopic(topicID, whole: detail == nil)
        } else {
            show(0)
        }
    }

    func markSeen() {
        let newest = max(page.messages.last?.id ?? 0, topic?.lastMessageID ?? 0)
        if topicID != 0, newest > book.seen[topicID] ?? 0 { write { $0.seen[topicID] = newest } }
        unread = Set(topics.filter { $0.id != topicID && $0.lastMessageID > book.seen[$0.id] ?? $0.lastMessageID }.map(\.id))
    }

    func put(_ topic: ChatTopic) {
        isStale = true
        if let at = topics.firstIndex(where: { $0.id == topic.id }) { topics[at] = topic } else { topics.append(topic) }
        if topicID == topic.id { detail = topic }
    }

    // MARK: moving around

    func openShelf(_ shelf: ChatShelf) {
        write { $0.shelf = shelf }
        self.shelf = shelf
        query = ""
        found = nil
    }

    func open(_ id: Int64, closesShelf: Bool = true) async {
        if closesShelf { openShelf(.none) }
        show(id)
        if id != 0 { await readTopic(id, whole: true) }
    }

    /// Puts a topic on screen with its own unsent words. This is looking, not switching.
    private func show(_ id: Int64) {
        guard id != topicID else { return }
        openSeq += 1
        keepComposer()
        write { $0.topicID = id }
        topicID = id
        detail = nil
        page = ChatTopicPage()
        past = nil
        elsewhere = 0
        error = nil
        swapComposer(book.composers[id] ?? ChatComposerSave())
        markSeen()
    }

    func search(_ text: String) async {
        query = text
        searchSeq += 1
        let mine = searchSeq
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            found = nil
            return
        }
        try? await Task.sleep(nanoseconds: 300_000_000)
        guard mine == searchSeq else { return }
        await act { api in
            let found = try await api.chatTopics(query: text)
            if mine == self.searchSeq { self.found = found }
        }
    }

    // MARK: the composer, kept per topic

    /// Writes down what is being written here.
    func keepComposer() {
        guard owner != nil, !isSwapping, let chat else { return }
        let here = ChatComposerSave(text: chat.draft.text, attachments: chat.attachments)
        let place = topicID
        write { book in
            book.composers[place] = here.isEmpty ? nil : here
            // Emptying the composer ends that message: the same words later are a new one.
            if here.isEmpty {
                book.keys["send:\(place)"] = nil
                book.keys["note:\(place)"] = nil
            }
        }
    }

    /// Changes what is being written in `place`, on screen or not.
    func editComposer(_ place: Int64, _ change: (inout ChatComposerSave) -> Void) {
        guard let chat else { return }
        if place == topicID {
            var here = ChatComposerSave(text: chat.draft.text, attachments: chat.attachments)
            change(&here)
            swapComposer(here)
            keepComposer()
        } else {
            var there = book.composers[place] ?? ChatComposerSave()
            change(&there)
            write { $0.composers[place] = there.isEmpty ? nil : there }
        }
    }

    func key(_ slot: String, _ said: [String]) -> String {
        var key = ""
        write { key = $0.key(slot, said: said.joined(separator: "\u{0}")) }
        return key
    }

    func topicsMoved() { isStale = true }

    func dismissNotice() {
        notice = nil
        error = nil
    }

    /// Marks what the server no longer has among the files held in `place`. Everything else there stays.
    func markGone(_ place: Int64, _ gone: Set<String>) {
        if !gone.isEmpty { editComposer(place) { $0.attachments.mark(gone: gone) } }
    }

    /// One topic action at a time. Any refusal reads the topics again, since it may mean they moved.
    @discardableResult
    func act(holding place: Int64? = nil, _ call: @escaping (APIClient) async throws -> Void) async -> Bool {
        guard let api else { return false }
        isActing = true
        error = nil
        notice = nil
        defer { isActing = false }
        do {
            try await call(api)
            return true
        } catch {
            isStale = true
            if let place { markGone(place, goneChatAttachments(error)) }
            if !(error is CancellationError) { self.error = ChatTopicError(error) }
            return false
        }
    }
}
