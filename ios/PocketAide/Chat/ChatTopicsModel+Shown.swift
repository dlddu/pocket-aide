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

// What the topics come to on screen. Nothing here changes them.
extension ChatTopicsModel {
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

    /// The topics with a waiting one moved `by` places, nil when it cannot go there.
    func reordered(_ id: Int64, by: Int) -> [ChatTopic]? {
        var order = waiting
        guard let from = order.firstIndex(where: { $0.id == id }) else { return nil }
        let to = min(max(from + by, 0), order.count - 1)
        guard to != from else { return nil }
        order.insert(order.remove(at: from), at: to)
        var moved = order.makeIterator()
        return topics.map { $0.state == .waiting ? moved.next() ?? $0 : $0 }
    }

    /// The tasks waiting for the person's review.
    var reviews: Set<String> { Set((tasks ?? []).filter(\.awaitsReview).map(\.id)) }

    /// The topics a task is linked with.
    func topics(of taskID: String) -> [ChatTopic] { topics.filter { ($0.tasks ?? []).contains { $0.taskID == taskID } } }

    /// Whether something on screen shows what the linked tasks wait for.
    var showsTasks: Bool { (topicID != 0 || shelf != .none) && topics.contains { !($0.tasks ?? []).isEmpty } }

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
}
