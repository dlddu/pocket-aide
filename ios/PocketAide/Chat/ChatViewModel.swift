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

@MainActor
final class ChatViewModel: ObservableObject {
    @Published private(set) var conversation: ChatConversation?
    @Published private(set) var messages: [ChatMessage] = []
    @Published private(set) var pending: ChatPending?
    @Published private(set) var queued: ChatQueued?
    @Published private(set) var hasLoaded = false
    @Published private(set) var isSending = false
    /// Photos the composer is holding for the next message, in the order they
    /// were picked. They are already on the server; a send names their ids.
    @Published private(set) var attachments: [ChatAttachment] = []
    /// Why the last pick could not be attached. Separate from `error` so a
    /// refused photo does not read as a failed message.
    @Published private(set) var attachmentError: ChatAttachmentError?
    @Published private(set) var isAttaching = false
    @Published private(set) var isRefreshing = false
    @Published private(set) var isSyncing = false
    /// Whether the conversation goes on before what is held, and the id to ask
    /// for that page by — the newest page's word, never an increment's. An
    /// incremental read carries nothing about the far past, and taking its
    /// silence for "the conversation starts here" would take 「이전 대화 더
    /// 보기」 away from somebody who has not reached the start.
    @Published private(set) var hasOlder = false
    @Published private(set) var isLoadingOlder = false
    /// Kept apart from `error` because the two are about different things: one
    /// read failed to fetch the past, which leaves what is on screen exactly as
    /// it was and is retried by tapping again; the other is the conversation
    /// itself failing to read.
    @Published private(set) var olderError: ChatError?
    /// The message that was at the top before the last page was prepended, so
    /// the screen can put it back where it was. Non-nil for exactly one change
    /// of `messages`; the view takes it with `consumePrependAnchor()`.
    @Published private(set) var prependAnchor: Int64?
    @Published private(set) var isArchiving = false
    @Published var notice: String?
    @Published private(set) var error: ChatError?
    @Published var archiveError: ChatArchiveError?
    // The composer's unsent words, which the field writes straight into. They
    // live here, not in the tab's view, because this view model outlives the
    // view (PRD-AI채팅.AC14). Only `text` is writable — which conversation the
    // words belong to is settled by a read, in `applyView`.
    @Published var draft = ChatDraft() {
        didSet { if draft != oldValue { topics.keepComposer() } }
    }

    /// The topics over this conversation, writing in the same composer (PRD-AI채팅 AC17~AC20).
    let topics: ChatTopicsModel

    static let replyPollNanos: UInt64 = 1_500_000_000
    static let idlePollNanos: UInt64 = 15_000_000_000
    /// One page of the conversation. Enough that opening the screen shows more
    /// than fits on it — so the first thing somebody does is read, not fetch —
    /// and small enough that it is a page rather than the history
    /// (PRD-AI채팅.AC1, 2026-11-28 개정). The backend caps it at 200.
    static let pageSize = 30

    private(set) var api: APIClient?
    // The newest message id a read has delivered — not one appended by send(),
    // which could be newer than a reply the polls have not fetched yet.
    private var cursor: Int64?
    private var etag: String?
    // The cursor for the page before the oldest message held.
    private var olderCursor: Int64 = 0
    // readSeq orders the conversation's reads. The poll loop and the sync
    // button both call load(), so two reads are in the air whenever somebody
    // taps while a poll is out; a reply that is no longer the newest read's is
    // dropped rather than applied, because its pending/queued would put the
    // screen back to a state it has already left.
    private var readSeq: Int64 = 0
    // olderReadSeq does the same for the reads of the past. A first page moves
    // it too, so a page that was in the air when the conversation was replaced
    // is not prepended to the new one.
    private var olderReadSeq: Int64 = 0

    init(api: APIClient?, defaults: UserDefaults = .standard) {
        self.api = api
        topics = ChatTopicsModel(defaults: defaults)
        topics.chat = self
    }

    func replaceAPI(_ api: APIClient?) {
        self.api = api
    }

    var isReplying: Bool { pending != nil }

    // What is on screen: the whole conversation, or one topic's part of it.
    var shownMessages: [ChatMessage] { topics.past?.messages ?? newestMessages }

    /// What is held of the newest messages here, also while a stretch further back is on screen.
    var newestMessages: [ChatMessage] { topics.topicID == 0 ? messages : topics.page.messages }
    var shownPending: ChatPending? { topics.past == nil && (topics.topicID == 0 || pending?.topicID == topics.topicID) ? pending : nil }
    var shownQueued: ChatQueued? { topics.past == nil && (topics.topicID == 0 || queued?.topicID == topics.topicID) ? queued : nil }

    func holdAttachments(_ held: [ChatAttachment]) { attachments = held }
    // Sending while a reply is in progress queues instead of failing (server
    // decides), so only an already-queued message blocks the composer.
    var canSend: Bool { hasLoaded && !isSending && queued == nil && !isRefreshing && !isAttaching && !hasGoneAttachments }
    /// A file the server no longer has goes nowhere, so it has to be taken off or picked again first.
    var hasGoneAttachments: Bool { attachments.contains(where: \.isGone) }
    var canRefresh: Bool { hasLoaded && !isSending && !isReplying && !isRefreshing && !messages.isEmpty }
    // A plain re-read of the conversation, so it stays available even while a
    // reply is in progress, queued or sending — only guarded against itself
    // (rapid taps).
    var canSync: Bool { hasLoaded && !isSyncing }
    // Reading the past is guarded only against itself: a page before the oldest
    // message held does not change with a reply coming in, so there is no
    // reason to make somebody wait for one to finish before reading back.
    var canLoadOlder: Bool { hasOlder && olderCursor > 0 && !isLoadingOlder }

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

    func pollWhileVisible() async {
        while !Task.isCancelled {
            await load()
            try? await Task.sleep(nanoseconds: isReplying ? Self.replyPollNanos : Self.idlePollNanos)
        }
    }

    /// Reads the conversation: only what came after the last read, and nothing
    /// at all when the server answers 304. Its newest page is read when there is
    /// no read to continue from — before the first one, and whenever an answer
    /// turns out to be a different conversation than the one on screen, whose
    /// ids this cursor says nothing about.
    func load() async {
        guard let api else { return }
        readSeq += 1
        let mine = readSeq
        do {
            if let cursor, let known = conversation?.id {
                switch try await api.chat(after: cursor, ifNoneMatch: etag) {
                // Nothing changed, so nothing is applied — in particular the
                // messages on screen are not replaced by the empty body.
                case .notModified:
                    break
                case .fresh(let view, let tag) where view.conversation.id == known:
                    guard mine == readSeq else { return }
                    applyView(view, merging: true)
                    etag = tag
                case .fresh:
                    try await loadFirstPage(api, mine)
                }
            } else {
                try await loadFirstPage(api, mine)
            }
            guard mine == readSeq else { return }
            hasLoaded = true
            if error == .unreachable { error = nil }
            await topics.catchUp()
        } catch is CancellationError {
        } catch {
            // A superseded read's failure is not the screen's: a newer read has
            // answered, and its outcome is the one the screen is showing.
            guard mine == readSeq else { return }
            hasLoaded = true
            self.error = ChatError(error)
        }
    }

    /// The conversation's newest page, which is where the screen starts and
    /// where it starts over when the conversation turns out to be another one.
    ///
    /// Starting over drops the older pages that were read: they belong to the
    /// conversation that is no longer on screen, and the page just read says
    /// from scratch how far back this one goes.
    private func loadFirstPage(_ api: APIClient, _ mine: Int64) async throws {
        // Checked before the request, not only after it: a superseded read that
        // was answered with another conversation would otherwise fall back to
        // reading that conversation's page just to throw the answer away. The
        // newest read is already reading it.
        guard mine == readSeq else { return }
        let view = try await api.chatLatest(limit: Self.pageSize)
        // Checked again: the newest read can change while this one is in the
        // air, and then this answer is not the screen's to apply.
        guard mine == readSeq else { return }
        applyView(view, merging: false)
        etag = nil
    }

    private func applyView(_ view: ChatThread, merging: Bool) {
        // Before the messages are merged, which is what says which of them are new.
        topics.received(view, known: messages, merging: merging)
        conversation = view.conversation
        messages = merging ? messages.merging(view.messages) : view.messages
        pending = view.pending
        queued = view.queued
        // Which conversation the unsent words belong to is settled here, where
        // the conversation itself arrives — a read that turns out to be another
        // conversation drops them instead of offering them under it.
        draft = draft.belonging(to: view.conversation.id)
        let newest = view.messages.last?.id ?? 0
        cursor = merging ? max(cursor ?? 0, newest) : newest
        guard !merging else { return }
        // A first page also ends whatever read of the past was in the air and
        // clears its failure: that read was about the conversation being
        // replaced.
        olderReadSeq += 1
        hasOlder = view.hasMore ?? false
        olderCursor = view.prevCursor ?? 0
        isLoadingOlder = false
        olderError = nil
        prependAnchor = nil
        topics.leavePast()
    }

    /// Takes the stretch that was on screen in front of the newest messages it has met.
    func join(_ past: ChatPast) {
        olderReadSeq += 1
        messages = past.messages.merging(messages)
        hasOlder = past.hasOlder
        olderCursor = past.hasOlder ? past.messages.first?.id ?? 0 : 0
        isLoadingOlder = false
        olderError = nil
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

    /// Reads the page before the oldest message held and puts it in front of
    /// them. True when a page was read.
    ///
    /// The page is bounded by a cursor, which is a message id, so it is the
    /// same page no matter what arrives in the conversation meanwhile — a reply
    /// landing mid-read gets an id above everything held and comes down the
    /// poll's `?after` read instead. Merging by id on top of that leaves no
    /// room for a gap, a repeat, or a reordering: the retry of a page whose
    /// answer never arrived is the same page, and applying it twice is applying
    /// it once.
    @discardableResult
    func loadOlder(limit: Int = ChatViewModel.pageSize) async -> Bool {
        guard let api, canLoadOlder else { return false }
        olderReadSeq += 1
        let mine = olderReadSeq
        let from = olderCursor
        // What is on screen stays on screen while the past is fetched: this
        // read is somebody asking for *more*, not for what they have to be
        // taken away and given back.
        isLoadingOlder = true
        olderError = nil
        do {
            let page = try await api.chatMessages(before: from, limit: limit)
            // A page that lost its race belongs to a conversation the screen
            // has left, or to a cursor it has already read past.
            guard mine == olderReadSeq else { return false }
            // Taken before the merge: it is the message the screen is anchored
            // on, and after the merge it is no longer the first. Only armed
            // when the page actually brought something — the view takes the
            // anchor on the next change of the list, and a page that added
            // nothing produces no such change, which would leave the anchor
            // waiting to pull some later arrival back up here.
            if !page.messages.isEmpty {
                prependAnchor = messages.first?.id
            }
            messages = messages.merging(page.messages)
            hasOlder = page.hasMore ?? false
            // Keep nothing to retry once the start of the conversation is
            // reached: an empty page before a cursor that still promised more
            // would otherwise be offered again.
            olderCursor = (page.hasMore ?? false) ? (page.prevCursor ?? 0) : 0
            isLoadingOlder = false
            return true
        } catch is CancellationError {
            guard mine == olderReadSeq else { return false }
            isLoadingOlder = false
            return false
        } catch {
            guard mine == olderReadSeq else { return false }
            // The failure is the read's, not the conversation's: the messages,
            // the reply in progress and the cursor all stay as they are, so the
            // same tap retries the same page.
            isLoadingOlder = false
            olderError = ChatError(error)
            return false
        }
    }

    /// The anchor to put back on screen, once. Returning it clears it, so the
    /// next change of `messages` follows the end again (AC9) instead of
    /// jumping back to where the last page landed.
    func consumePrependAnchor() -> Int64? {
        defer { prependAnchor = nil }
        return prependAnchor
    }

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

    func send(_ content: String, topicID: Int64? = nil) async -> Bool {
        let text = content.trimmingCharacters(in: .whitespacesAndNewlines)
        // Words, photos, or both — but not nothing.
        guard let api, !text.isEmpty || !attachments.isEmpty, canSend else { return false }
        if text.utf8.count > ChatError.maxMessageBytes {
            error = .tooLarge
            return false
        }
        // Which conversation this send belongs to, and how far the server had
        // been read when it went out. Both are looked at again when the answer
        // lands: the server stores the message *before* answering the send, so
        // a poll in between comes back carrying this very message — and often
        // the answer to it as well.
        let sentTo = conversation?.id
        let readTo = cursor ?? 0
        let attached = attachments
        let from = topics.topicID
        let target = topicID ?? from
        let ids = attached.map(\.id)
        let key = topics.sendKey(from: from, topicID: target, text: text, attachmentIds: ids)
        // What was just said is at the end.
        topics.leavePast()
        isSending = true
        error = nil
        notice = nil
        attachmentError = nil
        defer { isSending = false }
        do {
            switch try await api.sendChatMessage(text, attachmentIds: ids, topicID: target, clientKey: key) {
            case .sent(let sent):
                guard stillOurs(sentTo) else { return true }
                letGo(ids, from: from)
                // Merged by id, not appended: a poll that overtakes the answer
                // brings the same message back — and with it, often, the reply
                // to it, which has a larger id. Appending then showed the
                // message twice and out of order, the reply sitting above the
                // question it answered.
                messages = messages.merging([sent])
                topics.merge(sent)
                // The 「입력 중」 bubble this puts up is a guess that an answer
                // is coming, and it is only the app's to make while the server
                // has said nothing newer than the message just sent. Once a
                // read has got past it, what the server says about the answer —
                // including that it is finished, so there is no reply in
                // progress — is the word that holds.
                if pending == nil, (cursor ?? 0) <= sent.id {
                    pending = ChatPending(topicID: sent.topicID)
                }
            case .queued(let held):
                guard stillOurs(sentTo) else { return true }
                letGo(ids, from: from)
                // A waiting message lives on the server, so only the server
                // says whether it is still waiting. If a read has delivered
                // newer messages since this send, that read already carries the
                // answer: by then the message may have been sent, which is a
                // bubble in the list and nothing waiting. Putting this answer's
                // queued back would show it waiting under its own sent bubble.
                if let key {
                    topics.hold(ChatHeldSend(queuedID: held.id, key: key, content: text, attachmentIds: ids, topicID: target))
                }
                if (cursor ?? 0) <= readTo {
                    queued = held
                }
            // Nothing on the server to point at, so the words stay here and
            // sending them again asks about the same message.
            case .unconfirmed:
                self.error = .unconfirmed
                return false
            case .canceled:
                topics.sendSettled(from: from)
                self.error = .canceled
                return false
            }
            return true
        } catch {
            // The photos stay on the composer, so a retry sends the same
            // message: the server holds the same ids and naming them again
            // costs no second upload.
            let why = ChatError(error)
            topics.markGone(from, goneChatAttachments(error))
            if why == .keyReused { topics.sendSettled(from: from) }
            if why == .topicNotActive || why == .topicGone { topics.topicsMoved() }
            self.error = why
            return false
        }
    }

    /// The message went out, so the composer it was written in lets go of its photos and its key.
    private func letGo(_ ids: [String], from place: Int64) {
        topics.sendSettled(from: place)
        topics.editComposer(place) { now in now.attachments.removeAll { ids.contains($0.id) } }
    }

    /// Asks about the waiting message again, as the very message it was: the
    /// same key with the same words, so an answer that was lost is found and
    /// nothing is sent twice. Without the key this only reads the conversation.
    func recheckQueued() async {
        guard let api, let waiting = queued else { return }
        guard let held = topics.held, held.queuedID == waiting.id, !isSending else {
            await sync()
            return
        }
        let sentTo = conversation?.id
        isSending = true
        error = nil
        defer { isSending = false }
        do {
            let outcome = try await api.sendChatMessage(
                held.content, attachmentIds: held.attachmentIds, topicID: held.topicID, clientKey: held.key
            )
            guard stillOurs(sentTo), queued?.id == waiting.id else { return }
            switch outcome {
            case .sent(let message):
                messages = messages.merging([message])
                topics.merge(message)
                queued = nil
                topics.hold(nil)
            case .queued(let now): queued = now
            case .unconfirmed: break
            case .canceled:
                queued = nil
                topics.hold(nil)
            }
        } catch {
            self.error = ChatError(error)
        }
    }

    /// Whether an answer that was in the air is still this screen's to apply.
    ///
    /// The conversation can be replaced under a send — load() starts the newest
    /// page over when a read names a different one — and that send's message
    /// belongs to the conversation that has left, not to the one now on screen.
    private func stillOurs(_ sentTo: Int64?) -> Bool {
        guard let sentTo, let now = conversation?.id else { return true }
        return now == sentTo
    }

    /// Attaches one picked photo to the next message.
    ///
    /// `bytes` is nil when the picker handed back something unreadable; a
    /// cancelled pick never reaches here. The format is decided by the server
    /// from the bytes themselves — a HEIC is refused rather than converted,
    /// because a transcode would mean the session receives something other than
    /// the photo that was picked.
    @discardableResult
    func attach(filename: String, bytes: Data?) async -> Bool {
        guard let api else { return false }
        guard let bytes else {
            attachmentError = .unreadable
            return false
        }
        if let refusal = ChatAttachmentError.refusal(held: attachments, adding: bytes.count) {
            attachmentError = refusal
            return false
        }
        // The photo joins the message it was picked for, even if the person has
        // moved to another topic while it was uploading.
        let from = topics.topicID
        isAttaching = true
        attachmentError = nil
        defer { isAttaching = false }
        do {
            let saved = try await api.uploadChatAttachment(filename: filename, bytes: bytes)
            topics.editComposer(from) { $0.attachments.append(saved) }
            return true
        } catch {
            attachmentError = ChatAttachmentError(error)
            return false
        }
    }

    /// Takes one photo back off the message before it is sent.
    @discardableResult
    func removeAttachment(id: String) async -> Bool {
        // Dropped from the composer first: the chip goes on the tap even if the
        // server call is slow, and a delete that fails leaves nothing the next
        // send would name — the copy ages out on its own within a day.
        attachments.removeAll { $0.id == id }
        topics.keepComposer()
        attachmentError = nil
        guard let api else { return false }
        do {
            try await api.deleteChatAttachment(id: id)
            return true
        } catch {
            return false
        }
    }

    /// Says that a pick could not happen for a named reason — a refused camera
    /// permission today. Separate from `attach` so a refusal is reported as
    /// itself rather than as a photo that "could not be read".
    func reportAttachmentRefusal(_ reason: ChatAttachmentError) {
        attachmentError = reason
    }

    func dismissAttachmentError() {
        attachmentError = nil
    }

    /// A message is sendable with words, with photos, or with both.
    func hasSomethingToSend(_ draft: String) -> Bool {
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty
    }

    // Reads right away instead of waiting for the next poll tick, and reads the
    // same way a poll does: what came after the last read. A tap is therefore
    // the cost of one poll rather than of the whole conversation, which on a
    // long one was megabytes (PRD-AI채팅.AC1, 2026-11-28 개정). The background
    // poll loop keeps calling load() on its own schedule the whole time; the
    // two overlapping is what readSeq is for.
    @discardableResult
    func sync() async -> Bool {
        guard canSync else { return false }
        isSyncing = true
        defer { isSyncing = false }
        await load()
        return true
    }

    /// Drops the message waiting for after the reply in progress. A 404
    /// means it was already dispatched just as the user cancelled — not an
    /// error worth showing, since it is about to appear as a sent message.
    func cancelQueued() async {
        guard let api, let waiting = queued else { return }
        do {
            try await api.cancelQueuedChatMessage(id: waiting.id)
        } catch {
            if case .badStatus(404, _)? = error as? APIError {
            } else {
                self.error = ChatError(error)
                return
            }
        }
        queued = nil
        topics.hold(nil)
        if waiting.isUnconfirmed { notice = "취소했어요. 이미 접수된 메시지였다면 답이 올 수 있어요." }
    }

    func refreshPlugins() async {
        guard let api, canRefresh else { return }
        isRefreshing = true
        error = nil
        notice = nil
        defer { isRefreshing = false }
        do {
            notice = try await api.refreshChatPlugins().notice
        } catch {
            self.error = ChatError(error, refreshing: true)
        }
    }

    /// Hands back the environment of `sessionID` — the session the confirmation
    /// named (PRD-1 AC15).
    ///
    /// The id comes from the confirmation rather than from the state as it is
    /// now: drawing the confirmation and tapping it are two steps, and if
    /// another session took over the conversation in between, the server
    /// refuses rather than archiving the one that took over.
    ///
    /// The conversation is re-read afterwards either way: on success because
    /// the history and the session it points at are untouched and the screen
    /// should show that (PRD-1 AC4), and on the two refusals that mean the
    /// screen's idea of the session is stale. Nothing here touches the draft —
    /// a refusal must not cost the words somebody is in the middle of writing.
    @discardableResult
    func archive(sessionID: String) async -> Bool {
        guard let api, !sessionID.isEmpty, canArchive else { return false }
        isArchiving = true
        error = nil
        notice = nil
        archiveError = nil
        defer { isArchiving = false }
        do {
            notice = try await api.archiveChatSession(sessionID: sessionID).notice
            await load()
            return true
        } catch {
            let failure = ChatArchiveError(error)
            archiveError = failure
            if failure.rereadsConversation { await load() }
            return false
        }
    }
}
