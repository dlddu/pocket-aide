import Foundation
import PocketAideAPI

// Sending a message, and what becomes of one that waits.
extension ChatViewModel {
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
        let from = topics.topicID
        let target = topicID ?? from
        let ids = attachments.map(\.id)
        let out = Outgoing(
            text: text, ids: ids, from: from, target: target,
            key: topics.sendKey(from: from, topicID: target, text: text, attachmentIds: ids),
            sentTo: conversation?.id, readTo: cursor ?? 0
        )
        // What was just said is at the end.
        topics.leavePast()
        isSending = true
        error = nil
        notice = nil
        attachmentError = nil
        defer { isSending = false }
        do {
            return settle(out, try await api.sendChatMessage(text, attachmentIds: ids, topicID: target, clientKey: out.key))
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

    /// One send, as it was when it went out.
    private struct Outgoing {
        let text: String
        let ids: [String]
        /// The composer it was written in, and the topic it is for.
        let from: Int64
        let target: Int64
        let key: String?
        let sentTo: Int64?
        let readTo: Int64
    }

    /// Takes the server's answer to a send. True when the message is the server's now.
    private func settle(_ out: Outgoing, _ outcome: ChatSendOutcome) -> Bool {
        switch outcome {
        case .sent(let sent):
            guard stillOurs(out.sentTo) else { return true }
            letGo(out.ids, from: out.from)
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
            guard stillOurs(out.sentTo) else { return true }
            letGo(out.ids, from: out.from)
            // A waiting message lives on the server, so only the server
            // says whether it is still waiting. If a read has delivered
            // newer messages since this send, that read already carries the
            // answer: by then the message may have been sent, which is a
            // bubble in the list and nothing waiting. Putting this answer's
            // queued back would show it waiting under its own sent bubble.
            if let key = out.key {
                topics.hold(ChatHeldSend(queuedID: held.id, key: key, content: out.text, attachmentIds: out.ids, topicID: out.target))
            }
            if (cursor ?? 0) <= out.readTo {
                queued = held
            }
        // Nothing on the server to point at, so the words stay here and
        // sending them again asks about the same message.
        case .unconfirmed:
            error = .unconfirmed
            return false
        case .canceled:
            topics.sendSettled(from: out.from)
            error = .canceled
            return false
        }
        return true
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

    /// The message went out, so the composer it was written in lets go of its photos and its key.
    private func letGo(_ ids: [String], from place: Int64) {
        topics.sendSettled(from: place)
        topics.editComposer(place) { now in now.attachments.removeAll { ids.contains($0.id) } }
    }
}

// The key a send goes out under, and the one that waits.
extension ChatTopicsModel {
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
}
