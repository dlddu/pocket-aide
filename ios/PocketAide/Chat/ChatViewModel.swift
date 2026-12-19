import Foundation
import PocketAideAPI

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
    @Published private(set) var isArchiving = false
    @Published var notice: String?
    @Published private(set) var error: ChatError?
    @Published var archiveError: ChatArchiveError?
    // The composer's unsent words, which the field writes straight into. They
    // live here, not in the tab's view, because this view model outlives the
    // view (PRD-AI채팅.AC14). Only `text` is writable — which conversation the
    // words belong to is settled by a read, in `applyView`.
    @Published var draft = ChatDraft()

    static let replyPollNanos: UInt64 = 1_500_000_000
    static let idlePollNanos: UInt64 = 15_000_000_000

    private var api: APIClient?
    // The newest message id a read has delivered — not one appended by send(),
    // which could be newer than a reply the polls have not fetched yet.
    private var cursor: Int64?
    private var etag: String?
    // readSeq orders the conversation's reads. The poll loop and the sync
    // button both call load(), so two reads are in the air whenever somebody
    // taps while a poll is out; a reply that is no longer the newest read's is
    // dropped rather than applied, because its pending/queued would put the
    // screen back to a state it has already left.
    private var readSeq: Int64 = 0

    init(api: APIClient?) {
        self.api = api
    }

    func replaceAPI(_ api: APIClient?) {
        self.api = api
    }

    var isReplying: Bool { pending != nil }
    // Sending while a reply is in progress queues instead of failing (server
    // decides), so only an already-queued message blocks the composer.
    var canSend: Bool { hasLoaded && !isSending && queued == nil && !isRefreshing && !isAttaching }
    var canRefresh: Bool { hasLoaded && !isSending && !isReplying && !isRefreshing && !messages.isEmpty }
    // A plain re-read of the conversation, so it stays available even while a
    // reply is in progress, queued or sending — only guarded against itself
    // (rapid taps).
    var canSync: Bool { hasLoaded && !isSyncing }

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
    /// at all when the server answers 304. The whole conversation is read when
    /// there is no read to continue from — before the first one, and whenever an
    /// answer turns out to be a different conversation than the one on screen,
    /// whose ids this cursor says nothing about.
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
                    try await loadAll(api, mine)
                }
            } else {
                try await loadAll(api, mine)
            }
            guard mine == readSeq else { return }
            hasLoaded = true
            if error == .unreachable { error = nil }
        } catch is CancellationError {
        } catch {
            // A superseded read's failure is not the screen's: a newer read has
            // answered, and its outcome is the one the screen is showing.
            guard mine == readSeq else { return }
            hasLoaded = true
            self.error = ChatError(error)
        }
    }

    private func loadAll(_ api: APIClient, _ mine: Int64) async throws {
        // Checked before the request, not only after it: a superseded read that
        // was answered with another conversation would otherwise fall back to
        // reading that whole conversation — megabytes on a long one — just to
        // throw the answer away. The newest read is already reading it.
        guard mine == readSeq else { return }
        let view = try await api.chat()
        // Checked again: the newest read can change while this one is in the
        // air, and then this answer is not the screen's to apply.
        guard mine == readSeq else { return }
        applyView(view, merging: false)
        etag = nil
    }

    private func applyView(_ view: ChatThread, merging: Bool) {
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
    }

    /// Sends what is in the composer and clears it only once the backend has
    /// taken it, so a failure leaves the words to retry.
    ///
    /// Only the words that went out are cleared: the field stays editable while
    /// a send is in flight, and clearing outright would swallow whatever was
    /// typed in the meantime.
    @discardableResult
    func sendDraft() async -> Bool {
        let sent = draft.text
        guard await send(sent) else { return false }
        if draft.text == sent { draft.text = "" }
        return true
    }

    func send(_ content: String) async -> Bool {
        let text = content.trimmingCharacters(in: .whitespacesAndNewlines)
        // Words, photos, or both — but not nothing.
        guard let api, !text.isEmpty || !attachments.isEmpty, canSend else { return false }
        if text.utf8.count > ChatError.maxMessageBytes {
            error = .tooLarge
            return false
        }
        let attached = attachments
        isSending = true
        error = nil
        notice = nil
        attachmentError = nil
        defer { isSending = false }
        do {
            switch try await api.sendChatMessage(text, attachmentIds: attached.map(\.id)) {
            case .sent(let sent):
                messages.append(sent)
                if pending == nil { pending = ChatPending() }
                attachments = []
            case .queued(let held):
                queued = held
                attachments = []
            }
            return true
        } catch {
            // The photos stay on the composer, so a retry sends the same
            // message: the server holds the same ids and naming them again
            // costs no second upload.
            self.error = ChatError(error)
            return false
        }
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
        if attachments.count >= ChatAttachmentError.maxAttachmentsPerMessage {
            attachmentError = .tooMany
            return false
        }
        if bytes.count > ChatAttachmentError.maxAttachmentBytes {
            attachmentError = .tooLarge
            return false
        }
        let total = attachments.reduce(0) { $0 + Int($1.bytes) }
        if total + bytes.count > ChatAttachmentError.maxMessageAttachmentBytes {
            attachmentError = .tooLargeTogether
            return false
        }
        isAttaching = true
        attachmentError = nil
        defer { isAttaching = false }
        do {
            attachments.append(try await api.uploadChatAttachment(filename: filename, bytes: bytes))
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
