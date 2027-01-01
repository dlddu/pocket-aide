// PocketAideAppTests — topics over one conversation (PRD-AI채팅 AC17~AC20),
// driven through the real ChatViewModel against the backend's own answers.

import Combine
import Foundation
import PocketAideAPI
import PocketAideStorage
import XCTest

@testable import PocketAide

/// Answers by "METHOD path", the last answer of a line repeating, and keeps what was asked.
private final class TopicWire: URLProtocol {
    static let lock = NSLock()
    nonisolated(unsafe) static var answers: [String: [(Int, String)]] = [:]
    nonisolated(unsafe) static var asked: [(line: String, body: String)] = []

    static func on(_ line: String, _ bodies: String..., code: Int = 200) {
        lock.lock()
        defer { lock.unlock() }
        answers[line] = bodies.map { (code, $0) }
    }

    static func reset() {
        lock.lock()
        defer { lock.unlock() }
        answers = [:]
        asked = []
    }

    static func bodies(_ line: String) -> [[String: Any]] {
        lock.lock()
        defer { lock.unlock() }
        return asked.filter { $0.line == line }.compactMap {
            try? JSONSerialization.jsonObject(with: Data($0.body.utf8)) as? [String: Any]
        }
    }

    static func count(_ line: String) -> Int {
        lock.lock()
        defer { lock.unlock() }
        return asked.filter { $0.line == line }.count
    }

    /// What was asked for that is not a read.
    static func writes() -> [String] {
        lock.lock()
        defer { lock.unlock() }
        return asked.map(\.line).filter { !$0.hasPrefix("GET ") }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url else { return }
        let line = "\(request.httpMethod ?? "GET") \(url.path)" + (url.query.map { "?\($0)" } ?? "")
        Self.lock.lock()
        Self.asked.append((line, Self.body(of: request)))
        var queue = Self.answers[line] ?? []
        let (code, body) = queue.first ?? (599, "unexpected \(line)")
        if queue.count > 1 {
            queue.removeFirst()
            Self.answers[line] = queue
        }
        Self.lock.unlock()
        let response = HTTPURLResponse(url: url, statusCode: code, httpVersion: "HTTP/1.1", headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    /// URLSession hands a protocol its body as a stream.
    private static func body(of request: URLRequest) -> String {
        if let body = request.httpBody { return String(decoding: body, as: UTF8.self) }
        guard let stream = request.httpBodyStream else { return "" }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while true {
            let read = stream.read(&buffer, maxLength: buffer.count)
            guard read > 0 else { break }
            data.append(buffer, count: read)
        }
        return String(decoding: data, as: UTF8.self)
    }
}

private struct TopicTokenStore: TokenStoring {
    func load() throws -> TokenBundle? {
        TokenBundle(accessToken: "access", refreshToken: nil, expiresAt: Date(timeIntervalSinceNow: 3600))
    }

    func save(_ bundle: TokenBundle) throws {}
    func clear() throws {}
}

@MainActor
final class ChatTopicsModelTests: XCTestCase {
    private let suite = "chat.topics.tests"
    private let latest = "GET /api/chat?limit=30"
    private let list = "GET /api/chat/topics"
    private let create = "POST /api/chat/topics"
    private let send = "POST /api/chat/messages"

    /// Each test starts from a device that remembers nothing; the same test's second view model is a restart.
    private func begin() {
        TopicWire.reset()
        UserDefaults(suiteName: suite)?.removePersistentDomain(forName: suite)
    }

    private func viewModel() -> ChatViewModel {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [TopicWire.self]
        let api = APIClient(
            baseURL: URL(string: "https://pocket-aide.test")!,
            tokenStore: TopicTokenStore(),
            session: URLSession(configuration: config)
        )
        return ChatViewModel(api: api, defaults: UserDefaults(suiteName: suite)!)
    }

    private func message(_ id: Int64, _ role: String, _ content: String, _ topic: Int64 = 0) -> String {
        #"{"id":\#(id),"role":"\#(role)","content":"\#(content)","created_at":1"# + (topic > 0 ? #","topic_id":\#(topic)}"# : "}")
    }

    private func chat(
        _ messages: [String] = [], active: Int64 = 0, rev: Int64 = 1, conversation: Int64 = 7, pending: String = "null"
    ) -> String {
        #"{"conversation":{"id":\#(conversation),"title":"대화","session_id":"cx1"},"messages":[\#(messages.joined(separator: ","))],"# +
            #""pending":\#(pending),"queued":null,"#
            + #""topics":{"active_id":\#(active),"active_title":"진행","waiting":1,"held":0,"rev":\#(rev)}}"#
    }

    private func topic(_ id: Int64, _ state: String, last: Int64 = 0) -> String {
        #"{"id":\#(id),"title":"주제\#(id)","title_source":"auto","state":"\#(state)","position":\#(id),"tasks":[],"# +
            #""note_count":0,"pending_notes":0,"last_message_id":\#(last),"created_at":1,"updated_at":1}"#
    }

    private func topics(_ rows: String...) -> String { #"{"topics":[\#(rows.joined(separator: ","))]}"# }
    private func page(_ rows: String..., more: String = "") -> String { #"{"messages":[\#(rows.joined(separator: ","))]\#(more)}"# }
    private func pageOf(_ id: Int64) -> String { "GET /api/chat/topics/\(id)/messages?limit=30" }

    /// Topic 1 active, 2 and 3 waiting; one message in each of the general conversation, 1 and 2.
    private func serveTopics() {
        begin()
        TopicWire.on(latest, chat([message(1, "user", "일반"), message(2, "user", "하나", 1), message(3, "user", "둘", 2)], active: 1))
        TopicWire.on(list, topics(topic(1, "active", last: 2), topic(2, "waiting", last: 3), topic(3, "waiting")))
        TopicWire.on("GET /api/chat/topics/1", topic(1, "active", last: 2))
        TopicWire.on("GET /api/chat/topics/2", topic(2, "waiting", last: 3))
        TopicWire.on(pageOf(1), page(message(2, "user", "하나", 1)))
        TopicWire.on(pageOf(2), page(message(3, "user", "둘", 2)))
    }

    private func keys(_ line: String) -> [String] {
        TopicWire.bodies(line).compactMap { $0["client_key"] as? String }
    }

    func testAServerWithoutTopicsIsAskedNothingAboutThem() async {
        begin()
        TopicWire.on(latest, #"{"conversation":{"id":7,"title":"","session_id":"cx1"},"messages":[]}"#)
        TopicWire.on(send, #"{"message":\#(message(1, "user", "안녕"))}"#)
        let vm = viewModel()
        await vm.load()
        _ = await vm.send("안녕")

        XCTAssertFalse(vm.topics.isOffered)
        XCTAssertEqual(TopicWire.count(list), 0)
        XCTAssertEqual(TopicWire.bodies(send).first?.keys.sorted(), ["content"])
    }

    func testATopicShowsOnlyItsOwnAndLookingDoesNotSwitch() async {
        serveTopics()
        let vm = viewModel()
        await vm.load()
        XCTAssertEqual(vm.shownMessages.map(\.id), [1, 2, 3])
        await vm.topics.open(2)
        XCTAssertEqual(vm.shownMessages.map(\.id), [3])
        XCTAssertEqual(vm.topics.status?.activeID, 1)
        XCTAssertEqual(vm.topics.composes, .note)
        XCTAssertEqual(TopicWire.count("POST /api/chat/topics/2/activate"), 0)
    }

    func testAnAnswerForSomewhereElseIsCountedNotShown() async {
        serveTopics()
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        TopicWire.on("GET /api/chat?after=3", chat(
            [message(4, "assistant", "일반 답"), message(5, "assistant", "하나 답", 1)],
            active: 1, pending: #"{"content":"쓰는 중","started_at":1,"topic_id":2}"#
        ))
        await vm.load()
        XCTAssertEqual(vm.shownMessages.map(\.id), [2, 5])
        XCTAssertNil(vm.shownPending)
        XCTAssertEqual(vm.topics.elsewhere, 1)
        await vm.topics.open(0)
        XCTAssertEqual(vm.shownMessages.map(\.id), [1, 2, 3, 4, 5])
    }

    private func linked(_ id: Int64, _ state: String, _ tasks: String...) -> String {
        let links = tasks.map { #"{"task_id":"\#($0)","title":"일 \#($0)","source":"user"}"# }.joined(separator: ",")
        return topic(id, state).replacingOccurrences(of: #""tasks":[]"#, with: #""tasks":[\#(links)]"#)
    }

    private func links(_ vm: ChatViewModel) -> [[String]] { vm.topics.topics.map { ($0.tasks ?? []).map(\.taskID) } }

    func testATaskIsLinkedToSeveralTopicsAndMovingOneKeepsTheOthers() async {
        serveTopics()
        TopicWire.on(list, topics(linked(1, "active", "t1"), linked(2, "waiting", "t1"), linked(3, "waiting")))
        TopicWire.on("GET /api/chat/topics/1", linked(1, "active", "t1"))
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        let move = "PUT /api/chat/topics/3/tasks/t1"
        TopicWire.on(move, linked(3, "waiting", "t1"))
        TopicWire.on(list, topics(linked(1, "active"), linked(2, "waiting", "t1"), linked(3, "waiting", "t1")))
        TopicWire.on("GET /api/chat/topics/1", linked(1, "active"))

        let moved = await vm.topics.moveTask("t1", from: 1, to: 3)

        XCTAssertTrue(moved)
        XCTAssertEqual(TopicWire.bodies(move).map { $0["from_topic_id"] as? Int64 }, [1])
        XCTAssertEqual(links(vm), [[], ["t1"], ["t1"]])
        XCTAssertEqual(vm.topics.topic?.tasks, [])
        XCTAssertEqual(vm.topics.topics(of: "t1").map(\.id), [2, 3])
        XCTAssertEqual(TopicWire.writes(), [move])
    }

    func testAMoveThatFailsLeavesTheLinkWhereItWas() async {
        serveTopics()
        TopicWire.on(list, topics(linked(1, "active", "t1"), linked(2, "waiting")))
        TopicWire.on("GET /api/chat/topics/1", linked(1, "active", "t1"))
        let move = "PUT /api/chat/topics/2/tasks/t1"
        TopicWire.on(move, "down", code: 502)
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)

        var moved = await vm.topics.moveTask("t1", from: 1, to: 2)
        XCTAssertFalse(moved)
        XCTAssertEqual(vm.topics.error, .unreachable)
        XCTAssertEqual(links(vm), [["t1"], []])

        // Another device moved it first: what is there now is shown.
        TopicWire.on(move, #"{"error":"no","code":"topic_task_moved"}"#, code: 409)
        TopicWire.on(list, topics(linked(1, "active"), linked(2, "waiting")))
        TopicWire.on("GET /api/chat/topics/1", linked(1, "active"))
        moved = await vm.topics.moveTask("t1", from: 1, to: 2)
        XCTAssertFalse(moved)
        XCTAssertEqual(vm.topics.error, .taskMoved)
        XCTAssertEqual(links(vm), [[], []])
    }

    func testLinkingReadsTheTasksAndMarksTheOnesWaitingForAReview() async {
        serveTopics()
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        XCTAssertFalse(vm.topics.showsTasks)
        TopicWire.on("GET /api/chat/tasks", #"{"session_id":"cx1","tasks":[{"id":"t1","title":"일","status":"review","turns_total":3},{"id":"t2","title":"둘","status":"new"}],"counts":{},"truncated":false}"#)
        await vm.topics.loadTasks()
        XCTAssertEqual(vm.topics.tasks?.map(\.id), ["t1", "t2"])
        XCTAssertEqual(vm.topics.reviews, ["t1"])

        TopicWire.on("PUT /api/chat/topics/1/tasks/t1", linked(1, "active", "t1"))
        TopicWire.on("GET /api/chat/topics/1", linked(1, "active", "t1"))
        TopicWire.on(list, topics(linked(1, "active", "t1"), linked(2, "waiting")))
        await vm.topics.linkTask(1, "t1")
        XCTAssertNil(vm.topics.error)
        XCTAssertTrue(vm.topics.showsTasks)
        XCTAssertTrue(vm.topics.topic?.line(reviews: vm.topics.reviews).contains("작업 1 · 검토 기다림 1") == true)
        XCTAssertEqual(TopicWire.writes(), ["PUT /api/chat/topics/1/tasks/t1"])

        // A list that cannot be read takes no link away.
        TopicWire.on("GET /api/chat/tasks", "down", code: 503)
        await vm.topics.loadTasks()
        XCTAssertTrue(vm.topics.tasksFailed)
        XCTAssertEqual(links(vm), [["t1"], []])
    }

    func testAPageOfATopicNeverHidesAGap() async {
        serveTopics()
        TopicWire.on(pageOf(1), page(message(9, "user", "새것", 1), more: #","has_more":true,"prev_cursor":9"#))
        TopicWire.on(pageOf(1) + "&before=9", page(message(2, "user", "하나", 1), message(5, "user", "중간", 1)))
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        XCTAssertEqual(vm.shownMessages.map(\.id), [9])
        let read = await vm.topics.loadOlder()
        XCTAssertTrue(read)
        XCTAssertEqual(vm.shownMessages.map(\.id), [2, 5, 9])
    }

    private func file(_ id: String) -> ChatAttachment { ChatAttachment(id: id, filename: "\(id).png", kind: "png", bytes: 10, sha256: id) }

    func testAnExpiredFileIsNamedAndTheRestOfTheDraftStaysAcrossARestart() async {
        serveTopics()
        TopicWire.on(send, #"{"error":"없음","code":"attachments_gone","attachment_ids":["old"]}"#, code: 404)
        let first = viewModel()
        await first.load()
        await first.topics.open(1)
        first.draft.text = "사진 두 장"
        first.topics.editComposer(1) { $0.attachments = [self.file("old"), self.file("new")] }
        await first.sendDraft()
        XCTAssertEqual(first.error, .attachmentGone)

        let vm = viewModel()
        await vm.load()
        XCTAssertEqual(vm.draft.text, "사진 두 장")
        XCTAssertEqual(vm.attachments.map(\.isGone), [true, false])
        // It is not asked for again until the person has dealt with it.
        await vm.sendDraft()
        XCTAssertEqual(TopicWire.count(send), 1)

        await vm.removeAttachment(id: "old")
        TopicWire.on(send, #"{"message":\#(message(10, "user", "사진 두 장", 1)),"send":{"client_key":"k","state":"sent","replayed":false}}"#)
        await vm.sendDraft()
        XCTAssertEqual(TopicWire.bodies(send).last?["attachment_ids"] as? [String], ["new"])
        XCTAssertEqual(Set(keys(send)).count, 2)
        XCTAssertTrue(vm.attachments.isEmpty)
        XCTAssertEqual(vm.draft.text, "")
    }

    func testARestartInATopicHidesNoGap() async {
        serveTopics()
        TopicWire.on(pageOf(1), page(message(80, "user", "하나", 1), more: #","has_more":true,"prev_cursor":80"#))
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        let again = viewModel()
        await again.load()
        // The conversation's own page brought 2, and between it and 80 is what nobody has read.
        XCTAssertEqual(again.topics.topicID, 1)
        XCTAssertEqual(again.shownMessages.map(\.id), [80])
    }

    func testAReadingFurtherBackThanTheFirstPageIsReadBackTo() async {
        serveTopics()
        let more = { (cursor: Int64) in #","has_more":true,"prev_cursor":\#(cursor)"# }
        TopicWire.on(latest, chat([message(90, "user", "새것")], active: 1).dropLast() + more(90) + "}")
        TopicWire.on("GET /api/chat/messages?before=90&limit=200", page(message(60, "user", "가"), more: more(60)))
        TopicWire.on("GET /api/chat/messages?before=60&limit=200", page(message(40, "user", "나"), message(50, "user", "다"), more: more(40)))
        TopicWire.on(pageOf(1), page(message(80, "user", "하나", 1), more: more(80)))
        let older = "GET /api/chat/topics/1/messages?limit=200&before=80"
        TopicWire.on(older, "down", code: 503)
        let vm = viewModel()
        await vm.load()

        var reached = await vm.reach(50)
        XCTAssertEqual(reached, .found)
        XCTAssertEqual(vm.shownMessages.map(\.id), [40, 50, 60, 90])
        reached = await vm.reach(55)
        XCTAssertEqual(reached, .gone)

        await vm.topics.open(1)
        reached = await vm.reach(20)
        XCTAssertEqual(reached, .missed)
        XCTAssertEqual(vm.shownMessages.map(\.id), [80])
        TopicWire.on(older, page(message(20, "user", "하나 앞", 1)))
        reached = await vm.reach(20)
        XCTAssertEqual(reached, .found)
        XCTAssertEqual(vm.shownMessages.map(\.id), [20, 80])
        reached = await vm.reach(10)
        XCTAssertEqual(reached, .gone)
        XCTAssertEqual(TopicWire.count(older), 2)
    }

    func testAReadingThousandsBackIsShownFromAroundIt() async {
        serveTopics()
        let more = { (cursor: Int64) in #","has_more":true,"prev_cursor":\#(cursor)"# }
        let newer = #","has_newer":true"#
        let size = ChatViewModel.pageSize
        TopicWire.on(latest, chat([message(9000, "user", "새것")], active: 1).dropLast() + more(9000) + "}")
        TopicWire.on("GET /api/chat/messages?before=9000&limit=200", page(message(8000, "user", "가"), more: more(8000)))
        TopicWire.on("GET /api/chat/messages?before=8000&limit=200", page(message(7000, "user", "나"), more: more(7000)))
        TopicWire.on("GET /api/chat/messages?before=7000&limit=200", page(more: more(7000)))
        let around = "GET /api/chat/messages?around=50&limit=200"
        TopicWire.on(around, page(message(40, "user", "앞"), message(50, "user", "여기"), message(60, "user", "뒤"), more: more(40) + newer))
        let vm = viewModel()
        await vm.load()
        var reached = await vm.reach(50)
        XCTAssertEqual(reached, .found)
        XCTAssertEqual(vm.shownMessages.map(\.id), [40, 50, 60])
        XCTAssertEqual(vm.newestMessages.map(\.id), [7000, 8000, 9000])

        // Back at the end, a message that is gone leaves the newest ones on screen.
        vm.topics.leavePast()
        TopicWire.on("GET /api/chat/messages?around=49&limit=200", "message not found", code: 404)
        TopicWire.on("GET /api/chat/messages?around=48&limit=200", "down", code: 503)
        reached = await vm.reach(49)
        XCTAssertEqual(reached, .gone)
        reached = await vm.reach(48)
        XCTAssertEqual(reached, .missed)
        XCTAssertEqual(vm.shownMessages.map(\.id), [7000, 8000, 9000])

        // Reading on in both directions, over a failure, until it meets the newest messages.
        reached = await vm.reach(50)
        XCTAssertEqual(reached, .found)
        TopicWire.on("GET /api/chat/messages?before=40&limit=\(size)", page(message(30, "user", "더 앞")))
        var read = await vm.topics.readPast(after: false)
        XCTAssertTrue(read)
        let next = "GET /api/chat/messages?after=60&limit=\(size)"
        TopicWire.on(next, "down", code: 503)
        read = await vm.topics.readPast(after: true)
        XCTAssertFalse(read)
        XCTAssertNotNil(vm.topics.past?.newerError)
        TopicWire.on(next, page(message(6999, "user", "사이"), message(7000, "user", "나")))
        read = await vm.topics.readPast(after: true)
        XCTAssertTrue(read)
        XCTAssertNil(vm.topics.past)
        XCTAssertEqual(vm.shownMessages.map(\.id), [30, 40, 50, 60, 6999, 7000, 8000, 9000])
        XCTAssertFalse(vm.canLoadOlder)

        // Another place on screen starts at its own newest messages.
        TopicWire.on(pageOf(1), page(message(80, "user", "하나", 1)))
        await vm.topics.open(1)
        XCTAssertEqual(vm.shownMessages.map(\.id), [80])
    }

    func testSendingInATopicNamesItAndAOneOffGoesToTheGeneralConversation() async {
        serveTopics()
        TopicWire.on(
            send, #"{"message":\#(message(10, "user", "가", 1)),"send":{"state":"sent"}}"#,
            #"{"message":\#(message(11, "user", "나")),"send":{"state":"sent"}}"#
        )
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(1)
        vm.draft.text = "가"
        await vm.sendDraft()
        vm.draft.text = "나"
        await vm.sendDraft(topicID: 0)
        let bodies = TopicWire.bodies(send)
        XCTAssertEqual(bodies.first?["topic_id"] as? Int, 1)
        XCTAssertNil(bodies.last?["topic_id"])
        XCTAssertEqual(Set(keys(send)).count, 2)
        XCTAssertEqual(vm.shownMessages.map(\.id), [2, 10])
        XCTAssertEqual(vm.draft.text, "")
    }

    func testALostAnswerIsRetriedWithTheSameKeyAcrossARestart() async {
        serveTopics()
        TopicWire.on(send, "upstream", code: 502)
        let first = viewModel()
        await first.load()
        first.draft.text = "중요한 말"
        await first.sendDraft()

        let again = viewModel()
        await again.load()
        XCTAssertEqual(again.draft.text, "중요한 말")
        await again.sendDraft()
        again.draft.text = "중요한 말!"
        await again.sendDraft()
        again.draft.text = ""
        again.draft.text = "중요한 말!"
        await again.sendDraft()

        let sent = keys(send)
        XCTAssertEqual(sent.count, 4)
        XCTAssertEqual(sent[0], sent[1])
        XCTAssertEqual(Set(sent).count, 3)
    }

    func testAnUnconfirmedMessageIsAskedAboutWithItsOwnKey() async {
        serveTopics()
        TopicWire.on(
            send,
            #"{"queued":{"id":"q1","content":"둘까","queued_at":1,"state":"unconfirmed"},"send":{"state":"unconfirmed"}}"#,
            #"{"message":\#(message(10, "user", "둘까")),"send":{"state":"sent","replayed":true}}"#
        )
        let vm = viewModel()
        await vm.load()
        vm.draft.text = "둘까"
        await vm.sendDraft()
        XCTAssertEqual(vm.queued?.isUnconfirmed, true)
        XCTAssertFalse(vm.canSend)
        await vm.recheckQueued()
        XCTAssertEqual(Set(keys(send)).count, 1)
        XCTAssertNil(vm.queued)
        XCTAssertEqual(vm.messages.last?.id, 10)
    }

    func testAnUnconfirmedAnswerWithNothingToShowKeepsTheWords() async {
        serveTopics()
        TopicWire.on(send, #"{"send":{"state":"unconfirmed"}}"#, #"{"send":{"state":"canceled"}}"#)
        let vm = viewModel()
        await vm.load()
        vm.draft.text = "말"
        await vm.sendDraft()
        XCTAssertEqual(vm.error, .unconfirmed)
        await vm.sendDraft()
        XCTAssertEqual(vm.error, .canceled)
        await vm.sendDraft()
        XCTAssertEqual(vm.draft.text, "말")
        let sent = keys(send)
        XCTAssertEqual(sent[0], sent[1])
        XCTAssertNotEqual(sent[1], sent[2])
    }

    func testDraftsArePerTopicAndPerConversation() async {
        serveTopics()
        let vm = viewModel()
        await vm.load()
        vm.draft.text = "일반 초안"
        await vm.topics.open(2)
        XCTAssertEqual(vm.draft.text, "")
        vm.draft.text = "둘 메모"
        await vm.topics.open(0)
        XCTAssertEqual(vm.draft.text, "일반 초안")
        await vm.topics.open(2)

        let back = viewModel()
        await back.load()
        XCTAssertEqual(back.topics.topicID, 2)
        XCTAssertEqual(back.draft.text, "둘 메모")
        TopicWire.on("GET /api/chat?after=3", chat(conversation: 8))
        TopicWire.on(latest, chat(conversation: 8))
        await back.load()
        XCTAssertEqual(back.topics.topicID, 0)
        XCTAssertEqual(back.draft.text, "")
    }

    func testRegisteringFromTheComposerEmptiesItOnlyOnceSaved() async {
        serveTopics()
        TopicWire.on(create, "upstream", code: 502)
        let vm = viewModel()
        await vm.load()
        vm.draft.text = "나중에 볼 것"
        vm.topics.openRegister(lifts: true)
        vm.topics.cancelRegister()
        XCTAssertEqual(vm.draft.text, "나중에 볼 것")

        vm.topics.openRegister(lifts: true, front: true)
        await vm.topics.saveRegister()
        XCTAssertEqual(vm.draft.text, "나중에 볼 것")
        XCTAssertEqual(vm.topics.register?.note, "나중에 볼 것")
        TopicWire.on(create, topic(4, "waiting"), code: 201)
        await vm.topics.saveRegister()
        XCTAssertEqual(Set(keys(create)).count, 1)
        XCTAssertEqual(TopicWire.bodies(create).last?["front"] as? Bool, true)
        XCTAssertEqual(vm.draft.text, "")
        XCTAssertNil(vm.topics.register)
    }

    func testANoteStaysWithTheTopicAndOutOfTheConversation() async {
        serveTopics()
        TopicWire.on("POST /api/chat/topics/2/notes", topic(2, "waiting", last: 3), code: 201)
        let vm = viewModel()
        await vm.load()
        await vm.topics.open(2)
        vm.draft.text = "참고"
        let added = await vm.topics.addNote()
        XCTAssertTrue(added)
        XCTAssertEqual(vm.draft.text, "")
        XCTAssertEqual(TopicWire.count(send), 0)
    }

    func testStartingATopicAsksAboutTheActiveOneAndAFailureChangesNothing() async {
        serveTopics()
        let activate = "POST /api/chat/topics/2/activate"
        TopicWire.on(activate, #"{"error":"no","code":"topic_active_changed"}"#, code: 409)
        let vm = viewModel()
        await vm.load()
        await vm.topics.requestActivate(2)
        XCTAssertEqual(vm.topics.switching?.activeID, 1)
        XCTAssertEqual(TopicWire.count(activate), 0)
        await vm.topics.activate(2, expectedActiveID: 1, resolution: .held)
        XCTAssertEqual(vm.topics.error, .activeChanged)
        XCTAssertEqual(vm.topics.status?.activeID, 1)
        XCTAssertEqual(vm.topics.topicID, 0)

        TopicWire.on(activate, topic(2, "active", last: 3))
        TopicWire.on("GET /api/chat/topics/2", topic(2, "active", last: 3))
        TopicWire.on(list, topics(topic(2, "active", last: 3), topic(1, "held", last: 2)))
        await vm.topics.activate(2, expectedActiveID: 1, resolution: .held)
        XCTAssertEqual(TopicWire.bodies(activate).last?["resolution"] as? String, "held")
        XCTAssertEqual(vm.topics.topicID, 2)
        XCTAssertEqual(vm.topics.composes, .message)
    }

    /// The screen watches one model, so what its parts hold has to reach it as well.
    func testAChangeInsideTheTopicsModelIsAnnouncedByIt() async {
        serveTopics()
        let vm = viewModel()
        await vm.load()
        var told = 0
        let hearing = vm.topics.objectWillChange.sink { _ in told += 1 }
        func tells(_ change: () async -> Void) async -> Bool {
            let before = told
            await change()
            return told > before
        }
        let registering = await tells { vm.topics.openRegister() }
        let writing = await tells { vm.topics.editRegister { $0.note = "환불" } }
        let closing = await tells { vm.topics.cancelRegister() }
        let looking = await tells { await vm.topics.open(7) }
        let tasks = await tells { await vm.topics.loadTasks() }
        XCTAssertEqual([registering, writing, closing, looking, tasks], [true, true, true, true, true])
        withExtendedLifetime(hearing) {}
    }

    func testAStaleOrderIsPutBackAndReadAgain() async {
        serveTopics()
        let order = "PUT /api/chat/topics/order"
        TopicWire.on(order, #"{"error":"no","code":"topic_order_changed"}"#, code: 409)
        let vm = viewModel()
        await vm.load()
        await vm.topics.move(3, by: -1)
        XCTAssertEqual(TopicWire.bodies(order).last?["ids"] as? [Int], [3, 2])
        XCTAssertEqual(vm.topics.waiting.map(\.id), [2, 3])
        XCTAssertEqual(vm.topics.error, .orderChanged)
        XCTAssertEqual(TopicWire.count(list), 2)
    }

    /// A small phone with the keyboard up leaves the two about 160pt.
    func testTheTopicBarLeavesTheMessagesTheLargerPartOfAShortRoom() {
        for room in [CGFloat(160), 420] {
            XCTAssertGreaterThan(room - ChatTopicsModel.barHeight(in: room), room / 2)
        }
        XCTAssertEqual(ChatTopicsModel.barHeight(in: -1), 0)
    }
}
