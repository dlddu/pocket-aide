import Foundation
import PocketAideAPI

/// A stretch of the conversation around a reading that was left far back, shown
/// instead of its newest messages until the two meet.
struct ChatPast {
    var messages: [ChatMessage]
    var hasOlder: Bool
    var isLoadingOlder = false
    var olderError: ChatError?
    var isLoadingNewer = false
    var newerError: ChatError?
}

/// What came of reading back to where a reading was left.
enum ChatReach {
    case found
    /// The message is not there any more.
    case gone
    /// It could not be read this time.
    case missed
}

/// The place on screen: which topic it is, its messages, and what is further
/// back than its newest ones.
@MainActor
final class ChatTopicReading {
    private(set) var topicID: Int64 = 0 { willSet { onChange() } }
    private(set) var detail: ChatTopic? { willSet { onChange() } }
    private(set) var page = ChatTopicPage() { willSet { onChange() } }
    private(set) var past: ChatPast? { willSet { onChange() } }

    weak var chat: ChatViewModel?
    /// Something here is about to change, which is the model's to announce.
    var onChange: () -> Void = {}
    /// Messages were read, and a read that failed has to be tried again.
    var onRead: () -> Void = {}
    var onStale: () -> Void = {}
    private var api: APIClient? { chat?.api }
    private var openSeq = 0
    private var detailSeq = 0

    /// Goes to another place. Reads in flight for the one before are not for it.
    func move(to id: Int64) {
        openSeq += 1
        topicID = id
        detail = nil
        page = ChatTopicPage()
        past = nil
    }

    func put(_ topic: ChatTopic) {
        if topicID == topic.id { detail = topic }
    }

    func merge(_ messages: [ChatMessage]) {
        if topicID != 0 { page.merge(messages, topicID: topicID) }
    }

    /// Reads the topic again, and its newest messages too when `whole`. Only a
    /// whole read takes the place of a read of its messages in flight: a poll
    /// that only wants the topic must not leave one unanswered.
    func readTopic(_ id: Int64, whole: Bool) async {
        guard let api else { return }
        guard whole else { return await readDetail(id, api) }
        openSeq += 1
        let mine = openSeq
        page.isLoading = true
        page.error = nil
        do {
            try await takeDetail(id, api, asked: nextDetail())
            guard mine == openSeq else { return }
            let read = try await api.chatTopicMessages(id, before: 0, limit: ChatViewModel.pageSize)
            guard mine == openSeq else { return }
            takeNewest(read, of: id)
            onRead()
        } catch {
            guard mine == openSeq else { return }
            onStale()
            page.isLoading = false
            if !(error is CancellationError) { page.error = ChatError(error) }
        }
    }

    private func readDetail(_ id: Int64, _ api: APIClient) async {
        let asked = nextDetail()
        do {
            try await takeDetail(id, api, asked: asked)
            onRead()
        } catch {
            if asked == detailSeq { onStale() }
        }
    }

    private func nextDetail() -> Int {
        detailSeq += 1
        return detailSeq
    }

    private func takeDetail(_ id: Int64, _ api: APIClient, asked: Int) async throws {
        let topic = try await api.chatTopic(id)
        if asked == detailSeq, topicID == id { detail = topic }
    }

    private func takeNewest(_ read: ChatMessagePage, of id: Int64) {
        // What is held and does not join up with this page would be shown over a hole.
        if read.hasMore == true, let from = read.messages.first?.id, let held = page.messages.last?.id, held < from {
            page.messages = []
        }
        take(read)
        page.isRead = true
        page.merge(chat?.messages ?? [], topicID: id)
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
}
