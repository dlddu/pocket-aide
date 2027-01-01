import Foundation
import PocketAideAPI

/// The topics over one conversation. It shares the composer with
/// `ChatViewModel`: the view model holds what is being written *here*, and the
/// book holds it for every other topic.
@MainActor
final class ChatTopicsModel: ObservableObject {
    /// Nil until a server that has topics answers; nothing about topics is drawn before that.
    @Published private(set) var status: ChatTopicStatus?
    @Published private(set) var topics: [ChatTopic] = []
    @Published private(set) var hasLoaded = false
    @Published private(set) var shelf = ChatShelf.none
    @Published private(set) var switching: ChatTopicSwitch?
    @Published private(set) var isActing = false
    @Published private(set) var error: ChatTopicError?
    @Published private(set) var notice: String?
    /// Answers that came in for somewhere else while a topic was on screen.
    @Published private(set) var elsewhere = 0
    @Published private(set) var unread: Set<Int64> = []
    @Published private(set) var query = ""
    /// What the search found, nil while nothing is being searched for.
    @Published private(set) var found: [ChatTopic]?

    /// The topic on screen, 0 for the whole conversation. Looking at one never makes it the active one.
    var topicID: Int64 { reading.topicID }
    var detail: ChatTopic? { reading.detail }
    var page: ChatTopicPage { reading.page }
    var past: ChatPast? { reading.past }
    var register: ChatTopicRegister? { form.register }
    var isSaving: Bool { form.isSaving }
    var registerError: String? { form.error }
    /// The session's tasks, nil until they are read. Kept apart from the links: a list that cannot be read unlinks nothing.
    var tasks: [ChatTask]? { work.tasks }
    var tasksFailed: Bool { work.failed }

    weak var chat: ChatViewModel? { didSet { reading.chat = chat } }
    private var api: APIClient? { chat?.api }
    private let memory: ChatTopicMemory
    private let reading = ChatTopicReading()
    private let form: ChatTopicForm
    private let work = ChatTopicTasks()
    private var book: ChatTopicBook { memory.book }
    private var isStale = true
    private var isSwapping = false
    private var listSeq = 0
    private var searchSeq = 0

    init(defaults: UserDefaults = .standard) {
        memory = ChatTopicMemory(defaults: defaults)
        form = ChatTopicForm(memory: memory)
        // What these three hold is part of what this model shows.
        let changes: () -> Void = { [weak self] in self?.objectWillChange.send() }
        reading.onChange = changes
        form.onChange = changes
        work.onChange = changes
        reading.onRead = { [weak self] in self?.markSeen() }
        reading.onStale = { [weak self] in self?.topicsMoved() }
    }

    var held: ChatHeldSend? { book.held }
    var anchor: Int64? { book.anchors[topicID] }

    private func write(_ change: (inout ChatTopicBook) -> Void) { memory.write(change) }

    /// Where the reading here stands; nil is the end.
    func keepReading(at messageID: Int64?) {
        guard book.anchors[topicID] != messageID else { return }
        write { $0.anchors[topicID] = messageID }
    }

    // MARK: what a conversation read brings

    func received(_ view: ChatThread, known: [ChatMessage], merging: Bool) {
        if memory.owner != view.conversation.id { adopt(view.conversation.id) }
        guard let status = view.topics else { return }
        if status.rev != self.status?.rev { isStale = true }
        if view.queued == nil, chat?.isSending != true, book.held != nil { write { $0.held = nil } }
        self.status = status
        if topicID != 0 {
            let ids = Set(known.map(\.id))
            if merging {
                elsewhere += view.messages.filter { !ids.contains($0.id) && !$0.isMine && $0.topicID != topicID }.count
            }
            reading.merge(view.messages)
        }
        markSeen()
    }

    /// Takes up that conversation's own book, leaving nothing of the one before on screen.
    private func adopt(_ conversationID: Int64) {
        guard let chat else { return }
        let moved = memory.owner != nil
        let typed = ChatComposerSave(text: chat.draft.text, attachments: chat.attachments)
        memory.adopt(conversationID, server: chat.api?.baseURL.absoluteString ?? "")
        listSeq += 1
        isStale = true
        status = nil
        topics = []
        hasLoaded = false
        switching = nil
        error = nil
        notice = nil
        elsewhere = 0
        unread = []
        found = nil
        work.clear()
        query = ""
        shelf = book.shelf
        reading.move(to: book.topicID)
        form.takeUp()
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
            await reading.readTopic(topicID, whole: detail == nil)
        } else {
            show(0)
        }
    }

    private func markSeen() {
        let newest = max(page.messages.last?.id ?? 0, topic?.lastMessageID ?? 0)
        if topicID != 0, newest > book.seen[topicID] ?? 0 { write { $0.seen[topicID] = newest } }
        unread = Set(topics.filter { $0.id != topicID && $0.lastMessageID > book.seen[$0.id] ?? $0.lastMessageID }.map(\.id))
    }

    private func put(_ topic: ChatTopic) {
        isStale = true
        if let at = topics.firstIndex(where: { $0.id == topic.id }) { topics[at] = topic } else { topics.append(topic) }
        reading.put(topic)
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
        if id != 0 { await reading.readTopic(id, whole: true) }
    }

    /// Puts a topic on screen with its own unsent words. This is looking, not switching.
    private func show(_ id: Int64) {
        guard id != topicID else { return }
        keepComposer()
        write { $0.topicID = id }
        reading.move(to: id)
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
        guard memory.owner != nil, !isSwapping, let chat else { return }
        let here = ChatComposerSave(text: chat.draft.text, attachments: chat.attachments)
        write { $0.keep(here, at: topicID) }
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
    private func act(holding place: Int64? = nil, _ call: @escaping (APIClient) async throws -> Void) async -> Bool {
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

    // MARK: what its parts do

    @discardableResult
    func loadOlder(limit: Int = ChatViewModel.pageSize) async -> Bool { await reading.loadOlder(limit: limit) }
    func openPast(_ messageID: Int64) async -> ChatReach { await reading.openPast(messageID) }
    @discardableResult
    func readPast(after: Bool) async -> Bool { await reading.readPast(after: after) }
    func leavePast() { reading.leavePast() }

    func openRegister(lifts: Bool = false, front: Bool = false) { form.open(lifting: lifts ? chat : nil, from: topicID, front: front) }
    func editRegister(_ change: (inout ChatTopicRegister) -> Void) { form.edit(change) }
    func cancelRegister() { form.cancel() }
    func refuseRegisterAttachment(_ reason: ChatAttachmentError) { form.refuse(reason) }
    func attachToRegister(filename: String, bytes: Data?) async {
        if let api { await form.attach(filename: filename, bytes: bytes, api: api) }
    }

    @discardableResult
    func saveRegister() async -> Bool {
        guard let api else { return false }
        return await form.save(api: api, saved: { topic, form in
            if let from = form.from { editComposer(from) { $0.letGo(form.fromText, form.attachments.map(\.id)) } }
            put(topic)
            notice = form.front ? "다음 순서로 등록했어요." : "주제를 등록했어요."
        }, gone: { markGone($0, $1) })
    }

    func loadTasks() async {
        if let api { await work.load(api) }
    }
}

// What a topic can be told.
extension ChatTopicsModel {
    /// The key this send goes out under, written down before it does. Nil from a server without topics.
    func sendKey(from place: Int64, topicID: Int64, text: String, attachmentIds: [String]) -> String? {
        guard status != nil else { return nil }
        return memory.key("send:\(place)", [String(topicID), text, attachmentIds.joined(separator: ",")])
    }

    func sendSettled(from place: Int64) { write { $0.keys["send:\(place)"] = nil } }

    func hold(_ held: ChatHeldSend?) { write { $0.held = held } }

    func merge(_ message: ChatMessage) { reading.merge([message]) }

    /// Leaves what the composer holds on a topic that has not started. It is not sent to the conversation.
    @discardableResult
    func addNote() async -> Bool {
        guard let chat, composes == .note, !isActing, !chat.isAttaching, !chat.hasGoneAttachments, chat.hasSomethingToSend(chat.draft.text) else { return false }
        let place = topicID
        let text = chat.draft.text
        let ids = chat.attachments.map(\.id)
        let slot = "note:\(place)"
        let key = memory.key(slot, [text, ids.joined(separator: ",")])
        let done = await act(holding: place) { api in
            let topic = try await api.addChatTopicNote(
                place, content: text.trimmingCharacters(in: .whitespacesAndNewlines), attachmentIds: ids, clientKey: key
            )
            self.write { $0.keys[slot] = nil }
            self.editComposer(place) { $0.letGo(text, ids) }
            self.put(topic)
        }
        if error == .keyReused { write { $0.keys[slot] = nil } }
        return done
    }

    /// Starts a topic, asking first what becomes of the one that is active now.
    func requestActivate(_ id: Int64) async {
        let active = status?.activeID ?? 0
        if active == id { return await open(id) }
        if active == 0 {
            await activate(id, expectedActiveID: 0, resolution: nil)
            return
        }
        switching = ChatTopicSwitch(
            topicID: id, title: topics.first { $0.id == id }?.name ?? "", activeID: active, activeTitle: status?.activeTitle ?? ""
        )
    }

    func cancelSwitch() { switching = nil }

    @discardableResult
    func activate(_ id: Int64, expectedActiveID: Int64, resolution: ChatTopic.State?) async -> Bool {
        switching = nil
        let done = await act { api in
            let topic = try await api.activateChatTopic(id, expectedActiveID: expectedActiveID, resolution: resolution)
            self.put(topic)
            self.status?.activeID = topic.id
            self.status?.activeTitle = topic.title
        }
        if done { await open(id) }
        await catchUp()
        return done
    }

    func setState(_ id: Int64, _ state: ChatTopic.State) async { await changing { try await $0.setChatTopicState(id, state) } }
    func rename(_ id: Int64, _ title: String) async { await changing { try await $0.renameChatTopic(id, title: title) } }
    func dismissProposal(_ id: Int64) async { await changing { try await $0.dismissChatTopicProposal(id) } }
    func investigate(_ id: Int64, _ question: String) async {
        await changing { try await $0.investigateChatTopic(id, question: question) }
    }
    func unlinkTask(_ id: Int64, _ taskID: String) async {
        await changing {
            try await $0.unlinkChatTopicTask(id, taskID: taskID)
            return try await $0.chatTopic(id)
        }
    }

    func linkTask(_ id: Int64, _ taskID: String) async { await changing { try await $0.linkChatTopicTask(id, taskID: taskID) } }

    /// One request, so the link is in one topic or the other whatever fails.
    @discardableResult
    func moveTask(_ taskID: String, from: Int64, to: Int64) async -> Bool {
        let done = await act { self.put(try await $0.linkChatTopicTask(to, taskID: taskID, from: from)) }
        await catchUp()
        return done
    }

    private func changing(_ call: @escaping (APIClient) async throws -> ChatTopic) async {
        await act { self.put(try await call($0)) }
        await catchUp()
    }

    /// Moves a waiting topic `by` places. The server takes the whole order, so a stale one is refused.
    @discardableResult
    func move(_ id: Int64, by: Int) async -> Bool {
        guard let moved = reordered(id, by: by) else { return false }
        let before = topics
        topics = moved
        let done = await act { try await $0.orderChatTopics(moved.filter { $0.state == .waiting }.map(\.id)) }
        if !done { topics = before }
        topicsMoved()
        await catchUp()
        return done
    }
}
