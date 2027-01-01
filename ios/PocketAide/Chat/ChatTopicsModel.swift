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
    @Published private(set) var status: ChatTopicStatus?
    @Published private(set) var topics: [ChatTopic] = []
    @Published private(set) var hasLoaded = false
    @Published private(set) var shelf = ChatShelf.none
    /// The topic on screen, 0 for the whole conversation. Looking at one never makes it the active one.
    @Published private(set) var topicID: Int64 = 0
    @Published private(set) var detail: ChatTopic?
    @Published private(set) var page = ChatTopicPage()
    @Published private(set) var past: ChatPast?
    @Published private(set) var register: ChatTopicRegister?
    @Published private(set) var isSaving = false
    @Published private(set) var registerError: String?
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

    /// The session's tasks, nil until they are read. Kept apart from the links: a list that cannot be read unlinks nothing.
    @Published private(set) var tasks: [ChatTask]?
    @Published private(set) var tasksFailed = false

    weak var chat: ChatViewModel?
    private var api: APIClient? { chat?.api }
    private let defaults: UserDefaults
    private var store: ChatTopicStore?
    private var owner: Int64?
    private var book = ChatTopicBook()
    private var isStale = true
    private var isSwapping = false
    private var listSeq = 0
    private var openSeq = 0
    private var detailSeq = 0
    private var searchSeq = 0
    private var tasksSeq = 0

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

    private func write(_ change: (inout ChatTopicBook) -> Void) {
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

    private func markSeen() {
        let newest = max(page.messages.last?.id ?? 0, topic?.lastMessageID ?? 0)
        if topicID != 0, newest > book.seen[topicID] ?? 0 { write { $0.seen[topicID] = newest } }
        unread = Set(topics.filter { $0.id != topicID && $0.lastMessageID > book.seen[$0.id] ?? $0.lastMessageID }.map(\.id))
    }

    private func put(_ topic: ChatTopic) {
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

    /// Reads the topic again, and its newest messages too when `whole`. Only a
    /// whole read takes the place of a read of its messages in flight: a poll
    /// that only wants the topic must not leave one unanswered.
    private func readTopic(_ id: Int64, whole: Bool) async {
        guard let api else { return }
        if whole {
            openSeq += 1
            page.isLoading = true
            page.error = nil
        }
        let mine = openSeq
        detailSeq += 1
        let asked = detailSeq
        do {
            let topic = try await api.chatTopic(id)
            if asked == detailSeq, topicID == id { detail = topic }
            if whole {
                guard mine == openSeq else { return }
                let read = try await api.chatTopicMessages(id, before: 0, limit: ChatViewModel.pageSize)
                guard mine == openSeq else { return }
                // What is held and does not join up with this page would be shown over a hole.
                if read.hasMore == true, let from = read.messages.first?.id, let held = page.messages.last?.id, held < from {
                    page.messages = []
                }
                take(read)
                page.isRead = true
                page.merge(chat?.messages ?? [], topicID: id)
            }
            markSeen()
        } catch {
            guard whole else {
                if asked == detailSeq { isStale = true }
                return
            }
            guard mine == openSeq else { return }
            isStale = true
            page.isLoading = false
            if !(error is CancellationError) { page.error = ChatError(error) }
        }
    }

    private func take(_ read: ChatMessagePage) {
        page.messages = page.messages.merging(read.messages)
        page.hasOlder = read.hasMore ?? false
        page.olderCursor = page.hasOlder ? read.prevCursor ?? 0 : 0
        page.isLoading = false
    }

    @discardableResult
    func loadOlder(limit: Int = ChatViewModel.pageSize) async -> Bool {
        guard let api, topicID != 0, !page.isLoading else { return false }
        guard page.hasOlder else {
            await readTopic(topicID, whole: true)
            return page.error == nil
        }
        openSeq += 1
        let mine = openSeq
        page.isLoading = true
        page.error = nil
        do {
            let read = try await api.chatTopicMessages(topicID, before: page.olderCursor, limit: limit)
            guard mine == openSeq else { return false }
            take(read)
            return true
        } catch {
            guard mine == openSeq else { return false }
            page.isLoading = false
            page.error = ChatError(error)
            return false
        }
    }

    /// Shows the messages around one in place of the newest ones, which stay held.
    func openPast(_ messageID: Int64) async -> ChatReach {
        guard let api else { return .missed }
        let place = topicID
        do {
            let read = try await api.chatMessages(at: messageID, after: false, topicID: place, limit: ChatViewModel.reachPage)
            guard place == topicID else { return .missed }
            guard read.messages.contains(where: { $0.id == messageID }) else { return .gone }
            past = ChatPast(messages: read.messages, hasOlder: read.hasMore ?? false)
            joinPast()
            return .found
        } catch APIError.badStatus(let status, _) where status == 404 || status == 400 {
            // 400 is a server that does not know the question yet.
            return .gone
        } catch {
            return .missed
        }
    }

    @discardableResult
    func readPast(after: Bool) async -> Bool {
        guard let api, let from = past, let first = from.messages.first?.id, let last = from.messages.last?.id,
              !from.isLoadingOlder, !from.isLoadingNewer, after || from.hasOlder else { return false }
        let place = topicID
        // Left, or another stretch by now: what was read is not for it.
        func settle(_ change: (inout ChatPast) -> Void) {
            guard place == topicID, var now = past, now.messages.first?.id == first, now.messages.last?.id == last else { return }
            change(&now)
            past = now
        }
        settle {
            if after {
                $0.isLoadingNewer = true
                $0.newerError = nil
            } else {
                $0.isLoadingOlder = true
                $0.olderError = nil
            }
        }
        do {
            let read: ChatMessagePage
            if after {
                read = try await api.chatMessages(at: last, after: true, topicID: place, limit: ChatViewModel.pageSize)
            } else if place == 0 {
                read = try await api.chatMessages(before: first, limit: ChatViewModel.pageSize)
            } else {
                read = try await api.chatTopicMessages(place, before: first, limit: ChatViewModel.pageSize)
            }
            settle {
                $0.messages = $0.messages.merging(read.messages)
                if !after { $0.hasOlder = read.hasMore ?? false }
                $0.isLoadingOlder = false
                $0.isLoadingNewer = false
            }
            joinPast()
            return true
        } catch {
            settle {
                $0.isLoadingOlder = false
                $0.isLoadingNewer = false
                if after { $0.newerError = ChatError(error) } else { $0.olderError = ChatError(error) }
            }
            return false
        }
    }

    /// Once the stretch reaches what is held of the newest messages, the two are one list again.
    private func joinPast() {
        guard let met = past, let last = met.messages.last?.id, let chat,
              let from = chat.newestMessages.first?.id, last >= from else { return }
        openSeq += 1
        if topicID == 0 {
            chat.join(met)
        } else {
            page.messages = met.messages.merging(page.messages)
            page.hasOlder = met.hasOlder
            page.olderCursor = met.hasOlder ? met.messages.first?.id ?? 0 : 0
            page.isLoading = false
            page.error = nil
        }
        past = nil
    }

    /// Back to the newest messages.
    func leavePast() {
        if past != nil { past = nil }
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

    private func key(_ slot: String, _ said: [String]) -> String {
        var key = ""
        write { key = $0.key(slot, said: said.joined(separator: "\u{0}")) }
        return key
    }

    /// The key this send goes out under, written down before it does. Nil from a server without topics.
    func sendKey(from place: Int64, topicID: Int64, text: String, attachmentIds: [String]) -> String? {
        guard status != nil else { return nil }
        return key("send:\(place)", [String(topicID), text, attachmentIds.joined(separator: ",")])
    }

    func sendSettled(from place: Int64) { write { $0.keys["send:\(place)"] = nil } }

    func hold(_ held: ChatHeldSend?) { write { $0.held = held } }

    func merge(_ message: ChatMessage) {
        if topicID != 0 { page.merge([message], topicID: topicID) }
    }

    func topicsMoved() { isStale = true }

    // MARK: registering

    /// Opens the register sheet, with what the composer holds when `lifts`; the composer keeps it until it is saved.
    func openRegister(lifts: Bool = false, front: Bool = false) {
        var form = book.register ?? ChatTopicRegister()
        if lifts, let chat {
            let text = chat.draft.text
            form.note = form.note.isEmpty || form.note == text ? text : text.isEmpty ? form.note : form.note + "\n" + text
            form.attachments += chat.attachments.filter { file in !form.attachments.contains { $0.id == file.id } }
            form.from = topicID
            form.fromText = text
        }
        form.front = form.front || front
        registerError = nil
        setRegister(form)
    }

    func editRegister(_ change: (inout ChatTopicRegister) -> Void) {
        guard var form = register, !isSaving else { return }
        change(&form)
        setRegister(form)
    }

    private func setRegister(_ form: ChatTopicRegister?) {
        write { $0.register = form }
        register = form
    }

    /// Puts the sheet away without saving. The composer was never touched.
    func cancelRegister() {
        guard !isSaving, register != nil else { return }
        write { $0.keys["topic"] = nil }
        setRegister(nil)
        registerError = nil
    }

    @discardableResult
    func saveRegister() async -> Bool {
        guard let api, let form = register, !isSaving, !form.attachments.contains(where: \.isGone) else { return false }
        guard !form.isEmpty else {
            registerError = ChatTopicError.empty.message
            return false
        }
        let ids = form.attachments.map(\.id)
        let key = key("topic", [form.title, form.note, ids.joined(separator: ","), "\(form.front)", "\(form.investigate)"])
        isSaving = true
        registerError = nil
        defer { isSaving = false }
        do {
            let topic = try await api.createChatTopic(
                title: form.title.trimmingCharacters(in: .whitespacesAndNewlines), note: form.note,
                attachmentIds: ids, front: form.front, investigate: form.investigate, clientKey: key
            )
            write { $0.keys["topic"] = nil }
            setRegister(nil)
            if let from = form.from {
                editComposer(from) { now in
                    if now.text == form.fromText { now.text = "" }
                    now.attachments.removeAll { ids.contains($0.id) }
                }
            }
            put(topic)
            notice = form.front ? "다음 순서로 등록했어요." : "주제를 등록했어요."
            return true
        } catch {
            let why = ChatTopicError(error)
            if why == .keyReused { write { $0.keys["topic"] = nil } }
            registerError = why.message
            let gone = goneChatAttachments(error)
            if !gone.isEmpty, var now = register {
                now.attachments.mark(gone: gone)
                setRegister(now)
            }
            if let from = form.from { markGone(from, gone) }
            return false
        }
    }

    func attachToRegister(filename: String, bytes: Data?) async {
        guard let api, let form = register, !isSaving else { return }
        guard let bytes else {
            registerError = ChatAttachmentError.unreadable.message
            return
        }
        if let refusal = ChatAttachmentError.refusal(held: form.attachments, adding: bytes.count) {
            registerError = refusal.message
            return
        }
        isSaving = true
        registerError = nil
        defer { isSaving = false }
        do {
            let saved = try await api.uploadChatAttachment(filename: filename, bytes: bytes)
            guard var now = register else { return }
            now.attachments.append(saved)
            setRegister(now)
        } catch {
            registerError = ChatAttachmentError(error).message
        }
    }

    func refuseRegisterAttachment(_ reason: ChatAttachmentError) { registerError = reason.message }

    // MARK: what a topic can be told

    /// Leaves what the composer holds on a topic that has not started. It is not sent to the conversation.
    @discardableResult
    func addNote() async -> Bool {
        guard let chat, composes == .note, !isActing, !chat.isAttaching, !chat.hasGoneAttachments, chat.hasSomethingToSend(chat.draft.text) else { return false }
        let place = topicID
        let text = chat.draft.text
        let ids = chat.attachments.map(\.id)
        let slot = "note:\(place)"
        let key = key(slot, [text, ids.joined(separator: ",")])
        let done = await act(holding: place) { api in
            let topic = try await api.addChatTopicNote(
                place, content: text.trimmingCharacters(in: .whitespacesAndNewlines), attachmentIds: ids, clientKey: key
            )
            self.write { $0.keys[slot] = nil }
            self.editComposer(place) { now in
                if now.text == text { now.text = "" }
                now.attachments.removeAll { ids.contains($0.id) }
            }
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

    /// The tasks waiting for the person's review.
    var reviews: Set<String> { Set((tasks ?? []).filter(\.awaitsReview).map(\.id)) }

    /// The topics a task is linked with.
    func topics(of taskID: String) -> [ChatTopic] { topics.filter { ($0.tasks ?? []).contains { $0.taskID == taskID } } }

    /// Whether something on screen shows what the linked tasks wait for.
    var showsTasks: Bool { (topicID != 0 || shelf != .none) && topics.contains { !($0.tasks ?? []).isEmpty } }

    func loadTasks() async {
        guard let api else { return }
        tasksSeq += 1
        let mine = tasksSeq
        do {
            let read = try await api.chatTasks()
            guard mine == tasksSeq else { return }
            tasks = read
            tasksFailed = false
        } catch {
            guard mine == tasksSeq, !(error is CancellationError), !Task.isCancelled else { return }
            tasks = nil
            tasksFailed = true
        }
    }

    func pollTasks() async {
        while !Task.isCancelled {
            await loadTasks()
            try? await Task.sleep(nanoseconds: Self.tasksPollNanos)
        }
    }

    private static let tasksPollNanos: UInt64 = 15_000_000_000

    /// The topic bar's most, so the messages keep the larger part of the room
    /// the two share.
    nonisolated static func barHeight(in room: CGFloat) -> CGFloat { max(0, room) * 0.4 }

    private func changing(_ call: @escaping (APIClient) async throws -> ChatTopic) async {
        await act { self.put(try await call($0)) }
        await catchUp()
    }

    /// Moves a waiting topic `by` places. The server takes the whole order, so a stale one is refused.
    @discardableResult
    func move(_ id: Int64, by: Int) async -> Bool {
        var order = waiting
        guard let from = order.firstIndex(where: { $0.id == id }) else { return false }
        let to = min(max(from + by, 0), order.count - 1)
        guard to != from else { return false }
        order.insert(order.remove(at: from), at: to)
        let before = topics
        var moved = order.makeIterator()
        topics = before.map { $0.state == .waiting ? moved.next() ?? $0 : $0 }
        let done = await act { try await $0.orderChatTopics(order.map(\.id)) }
        if !done { topics = before }
        isStale = true
        await catchUp()
        return done
    }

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
}
