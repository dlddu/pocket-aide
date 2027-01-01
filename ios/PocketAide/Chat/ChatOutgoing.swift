import PocketAideAPI

/// One send, as it was when it went out.
struct ChatOutgoing {
    let text: String
    let ids: [String]
    /// The composer it was written in, and the topic it is for.
    let from: Int64
    let target: Int64
    let key: String?
    /// Which conversation this send belongs to, and how far the server had
    /// been read when it went out. Both are looked at again when the answer
    /// lands: the server stores the message *before* answering the send, so a
    /// poll in between comes back carrying this very message — and often the
    /// answer to it as well.
    let sentTo: Int64?
    let readTo: Int64

    /// The 「입력 중」 bubble this puts up is a guess that an answer
    /// is coming, and it is only the app's to make while the server
    /// has said nothing newer than the message just sent. Once a
    /// read has got past it, what the server says about the answer —
    /// including that it is finished, so there is no reply in
    /// progress — is the word that holds.
    func mayExpectAnswer(to sent: ChatMessage, read cursor: Int64?) -> Bool { (cursor ?? 0) <= sent.id }

    /// A waiting message lives on the server, so only the server
    /// says whether it is still waiting. If a read has delivered
    /// newer messages since this send, that read already carries the
    /// answer: by then the message may have been sent, which is a
    /// bubble in the list and nothing waiting. Putting this answer's
    /// queued back would show it waiting under its own sent bubble.
    func isStillWaiting(read cursor: Int64?) -> Bool { (cursor ?? 0) <= readTo }

    /// Whether an answer that was in the air is still this screen's to apply.
    ///
    /// The conversation can be replaced under a send — load() starts the newest
    /// page over when a read names a different one — and that send's message
    /// belongs to the conversation that has left, not to the one now on screen.
    static func isStill(_ sentTo: Int64?, _ now: Int64?) -> Bool {
        guard let sentTo, let now else { return true }
        return now == sentTo
    }

    /// What is kept of this send to ask about it again; nil when it went out without a key.
    func held(as waiting: ChatQueued) -> ChatHeldSend? {
        key.map { ChatHeldSend(queuedID: waiting.id, key: $0, content: text, attachmentIds: ids, topicID: target) }
    }
}
