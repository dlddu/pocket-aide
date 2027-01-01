import Foundation
import PocketAideAPI

/// The topic being registered, apart from what the composer holds.
@MainActor
final class ChatTopicForm {
    private(set) var register: ChatTopicRegister? { willSet { onChange() } }
    private(set) var isSaving = false { willSet { onChange() } }
    private(set) var error: String? { willSet { onChange() } }

    /// Something here is about to change, which is the model's to announce.
    var onChange: () -> Void = {}
    private let memory: ChatTopicMemory

    init(memory: ChatTopicMemory) {
        self.memory = memory
    }

    /// Takes up the form the conversation's book kept.
    func takeUp() { register = memory.book.register }

    /// Opens the register sheet, with what the composer holds when it is lifted; the composer keeps it until it is saved.
    func open(lifting chat: ChatViewModel?, from place: Int64, front: Bool) {
        var form = memory.book.register ?? ChatTopicRegister()
        if let chat {
            let text = chat.draft.text
            form.note = form.note.isEmpty || form.note == text ? text : text.isEmpty ? form.note : form.note + "\n" + text
            form.attachments += chat.attachments.filter { file in !form.attachments.contains { $0.id == file.id } }
            form.from = place
            form.fromText = text
        }
        form.front = form.front || front
        error = nil
        set(form)
    }

    func edit(_ change: (inout ChatTopicRegister) -> Void) {
        guard var form = register, !isSaving else { return }
        change(&form)
        set(form)
    }

    private func set(_ form: ChatTopicRegister?) {
        memory.write { $0.register = form }
        register = form
    }

    /// Puts the sheet away without saving. The composer was never touched.
    func cancel() {
        guard !isSaving, register != nil else { return }
        memory.write { $0.keys["topic"] = nil }
        set(nil)
        error = nil
    }

    /// `saved` hears of the topic once the form is gone, and `gone` which files the composer it came from has lost.
    func save(
        api: APIClient, saved: (ChatTopic, ChatTopicRegister) -> Void, gone: (Int64, Set<String>) -> Void
    ) async -> Bool {
        guard let form = register, !isSaving, !form.attachments.contains(where: \.isGone) else { return false }
        guard !form.isEmpty else {
            error = ChatTopicError.empty.message
            return false
        }
        let ids = form.attachments.map(\.id)
        let key = memory.key("topic", [form.title, form.note, ids.joined(separator: ","), "\(form.front)", "\(form.investigate)"])
        isSaving = true
        error = nil
        defer { isSaving = false }
        do {
            let topic = try await api.createChatTopic(form, clientKey: key)
            memory.write { $0.keys["topic"] = nil }
            set(nil)
            saved(topic, form)
            return true
        } catch let failure {
            let why = ChatTopicError(failure)
            if why == .keyReused { memory.write { $0.keys["topic"] = nil } }
            error = why.message
            let lost = goneChatAttachments(failure)
            if !lost.isEmpty, var now = register {
                now.attachments.mark(gone: lost)
                set(now)
            }
            if let from = form.from { gone(from, lost) }
            return false
        }
    }

    func attach(filename: String, bytes: Data?, api: APIClient) async {
        guard let form = register, !isSaving else { return }
        guard let bytes else {
            error = ChatAttachmentError.unreadable.message
            return
        }
        if let refusal = ChatAttachmentError.refusal(held: form.attachments, adding: bytes.count) {
            error = refusal.message
            return
        }
        isSaving = true
        error = nil
        defer { isSaving = false }
        do {
            let saved = try await api.uploadChatAttachment(filename: filename, bytes: bytes)
            guard var now = register else { return }
            now.attachments.append(saved)
            set(now)
        } catch let failure {
            error = ChatAttachmentError(failure).message
        }
    }

    func refuse(_ reason: ChatAttachmentError) { error = reason.message }
}
