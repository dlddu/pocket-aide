import Foundation
import PocketAideAPI

// The conversation as the topics over it narrow it down: what is on screen,
// and what the composer can do there.
extension ChatViewModel {
    // What is on screen: the whole conversation, or one topic's part of it.
    var shownMessages: [ChatMessage] { topics.past?.messages ?? newestMessages }

    /// What is held of the newest messages here, also while a stretch further back is on screen.
    var newestMessages: [ChatMessage] { topics.topicID == 0 ? messages : topics.page.messages }
    var shownPending: ChatPending? { topics.past == nil && (topics.topicID == 0 || pending?.topicID == topics.topicID) ? pending : nil }
    var shownQueued: ChatQueued? { topics.past == nil && (topics.topicID == 0 || queued?.topicID == topics.topicID) ? queued : nil }

    var shownCount: Int {
        shownMessages.count + (shownPending == nil ? 0 : 1) + (shownQueued == nil ? 0 : 1)
    }

    var isReadingOlder: Bool {
        topics.past?.isLoadingOlder ?? (topics.topicID == 0 ? isLoadingOlder : topics.page.isLoading)
    }

    var olderFailure: ChatError? {
        if let past = topics.past { return past.olderError }
        return topics.topicID == 0 ? olderError : topics.page.error
    }

    var showsOlder: Bool {
        isReadingOlder || olderFailure != nil
            || topics.past?.hasOlder ?? (topics.topicID == 0 ? canLoadOlder : topics.page.hasOlder)
    }

    /// A file the server no longer has goes nowhere, so it has to be taken off or picked again first.
    var hasGoneAttachments: Bool { attachments.contains(where: \.isGone) }

    var canCompose: Bool {
        switch topics.composes {
        case .message: return canSend
        case .note: return !isAttaching && !topics.isActing && !hasGoneAttachments
        case .nothing: return false
        }
    }

    var composerHint: String {
        if topics.composes == .note { return "메모로 남겨요 — 시작하기 전까지 AI에게 전달하지 않아요" }
        if topics.composes == .nothing { return "마무리한 주제예요 — 이어서 말하려면 다시 시작해 주세요" }
        if let queued, queued.isUnconfirmed || queued.isRefused {
            return "보냈는지 확인이 필요한 메시지가 있어요 — 다시 확인하거나 취소해 주세요"
        }
        if queued != nil {
            return "대기 중인 메시지가 있어요 — 답이 끝나면 보낼게요"
        }
        if isReplying {
            return "답을 쓰는 중이에요 — 보내면 끝난 뒤 바로 전달돼요"
        }
        return "ChatGPT 계정의 Codex가 답해요"
    }

    /// Reads back until the list on screen reaches `messageID`, where a reading
    /// was left, in pages larger than a tap asks for and only so many of them.
    func reach(_ messageID: Int64) async -> ChatReach {
        let place = topics.topicID
        for turn in 0...Self.reachPages {
            while place == 0 ? isLoadingOlder : topics.page.isLoading {
                guard (try? await Task.sleep(nanoseconds: 50_000_000)) != nil else { return .missed }
            }
            guard place == topics.topicID else { return .missed }
            if shownMessages.contains(where: { $0.id == messageID }) { return .found }
            if topics.past != nil { return await topics.openPast(messageID) }
            let more = place == 0 ? hasOlder : topics.page.hasOlder
            guard let first = shownMessages.first, first.id > messageID, more else { return .gone }
            // Further back than this it is the messages around it that are shown.
            guard turn < Self.reachPages else { return await topics.openPast(messageID) }
            let read = place == 0 ? await loadOlder(limit: Self.reachPage) : await topics.loadOlder(limit: Self.reachPage)
            if !read { return .missed }
        }
        return .gone
    }

    /// The most one read of messages may ask for, and how many of them a restored reading may take.
    static let reachPage = 200
    static let reachPages = 2
}
