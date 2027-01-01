import Foundation
import PocketAideAPI

// The conversation as the topics over it narrow it down: what is on screen,
// and what the composer can do there.
extension ChatViewModel {
    static let replyPollNanos: UInt64 = 1_500_000_000
    static let idlePollNanos: UInt64 = 15_000_000_000
    /// One page of the conversation. Enough that opening the screen shows more
    /// than fits on it — so the first thing somebody does is read, not fetch —
    /// and small enough that it is a page rather than the history
    /// (PRD-AI채팅.AC1, 2026-11-28 개정). The backend caps it at 200.
    static let pageSize = 30

    var isReplying: Bool { pending != nil }
    // Sending while a reply is in progress queues instead of failing (server
    // decides), so only an already-queued message blocks the composer.
    var canSend: Bool { hasLoaded && !isSending && queued == nil && !isRefreshing && !isAttaching && !hasGoneAttachments }
    var canRefresh: Bool { hasLoaded && !isSending && !isReplying && !isRefreshing && !messages.isEmpty }
    // A plain re-read of the conversation, so it stays available even while a
    // reply is in progress, queued or sending — only guarded against itself
    // (rapid taps).
    var canSync: Bool { hasLoaded && !isSyncing }

    func pollWhileVisible() async {
        while !Task.isCancelled {
            await load()
            try? await Task.sleep(nanoseconds: isReplying ? Self.replyPollNanos : Self.idlePollNanos)
        }
    }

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

    /// Sends what is in the composer and clears it only once the backend has
    /// taken it, so a failure leaves the words to retry.
    ///
    /// Only the words that went out are cleared: the field stays editable while
    /// a send is in flight, and clearing outright would swallow whatever was
    /// typed in the meantime.
    @discardableResult
    func sendDraft(topicID: Int64? = nil) async -> Bool {
        let sent = draft.text
        // The person may be writing somewhere else by the time this is answered.
        let from = topics.topicID
        guard await send(sent, topicID: topicID) else { return false }
        topics.editComposer(from) { if $0.text == sent { $0.text = "" } }
        return true
    }

    /// The session answering this conversation, which is what an archive names
    /// (PRD-1 AC15). Empty until the first message opens one.
    var sessionID: String { conversation?.sessionID ?? "" }

    /// Whether there is a session to hand back. Off before the first message
    /// opens one, and off for the states the server refuses anyway — a reply in
    /// progress or a message waiting, either of which would restore the session
    /// right after it was archived (PRD-1 AC15).
    var canArchive: Bool {
        hasLoaded && !sessionID.isEmpty && !isArchiving && !isSending && !isReplying && queued == nil
    }

    /// A message is sendable with words, with photos, or with both.
    func hasSomethingToSend(_ draft: String) -> Bool {
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty
    }
}

extension ChatMessagePage {
    /// Keep nothing to retry once the start of the conversation is reached: an
    /// empty page before a cursor that still promised more would otherwise be
    /// offered again.
    var cursorForMore: Int64 { (hasMore ?? false) ? (prevCursor ?? 0) : 0 }
}
