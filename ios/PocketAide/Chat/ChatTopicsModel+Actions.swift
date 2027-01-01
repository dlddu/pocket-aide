import Foundation
import PocketAideAPI

// What a topic can be told, and the tasks it is linked with.
extension ChatTopicsModel {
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
        topicsMoved()
        await catchUp()
        return done
    }
}
