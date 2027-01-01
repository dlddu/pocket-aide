import Foundation
import PocketAideAPI

/// The book of the conversation on screen, written down as it changes.
@MainActor
final class ChatTopicMemory {
    private(set) var owner: Int64?
    private(set) var book = ChatTopicBook()
    private let defaults: UserDefaults
    private var store: ChatTopicStore?

    init(defaults: UserDefaults) {
        self.defaults = defaults
    }

    func adopt(_ conversationID: Int64, server: String) {
        owner = conversationID
        store = ChatTopicStore(defaults: defaults, server: server)
        book = store?.load(conversationID) ?? ChatTopicBook()
    }

    func write(_ change: (inout ChatTopicBook) -> Void) {
        change(&book)
        if let owner { store?.save(owner, book) }
    }

    func key(_ slot: String, _ said: [String]) -> String {
        var key = ""
        write { key = $0.key(slot, said: said.joined(separator: "\u{0}")) }
        return key
    }
}

extension ChatTopicBook {
    /// Keeps what is being written in `place`.
    mutating func keep(_ here: ChatComposerSave, at place: Int64) {
        composers[place] = here.isEmpty ? nil : here
        // Emptying the composer ends that message: the same words later are a new one.
        if here.isEmpty {
            keys["send:\(place)"] = nil
            keys["note:\(place)"] = nil
        }
    }
}

extension ChatComposerSave {
    /// Lets go of what was taken from it. Words changed since, and files added since, stay.
    mutating func letGo(_ taken: String?, _ ids: [String]) {
        if text == taken { text = "" }
        attachments.removeAll { ids.contains($0.id) }
    }
}
