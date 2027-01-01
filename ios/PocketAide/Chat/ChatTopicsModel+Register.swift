import Foundation
import PocketAideAPI

// Registering a topic.
extension ChatTopicsModel {
    /// Opens the register sheet, with what the composer holds when `lifts`; the composer keeps it until it is saved.
    func openRegister(lifts: Bool = false, front: Bool = false) {
        var form = book.register ?? ChatTopicRegister()
        if lifts, let chat {
            let text = chat.draft.text
            form.note = form.note.isEmpty || form.note == text ? text : text.isEmpty ? form.note : form.note + "\n" + text
            form.attachments += chat.attachments.filter { file in !form.attachments.contains { $0.id == file.id } }
            form.from = topicID
            form.fromText = text
        }
        form.front = form.front || front
        registerError = nil
        setRegister(form)
    }

    func editRegister(_ change: (inout ChatTopicRegister) -> Void) {
        guard var form = register, !isSaving else { return }
        change(&form)
        setRegister(form)
    }

    private func setRegister(_ form: ChatTopicRegister?) {
        write { $0.register = form }
        register = form
    }

    /// Puts the sheet away without saving. The composer was never touched.
    func cancelRegister() {
        guard !isSaving, register != nil else { return }
        write { $0.keys["topic"] = nil }
        setRegister(nil)
        registerError = nil
    }

    @discardableResult
    func saveRegister() async -> Bool {
        guard let api, let form = register, !isSaving, !form.attachments.contains(where: \.isGone) else { return false }
        guard !form.isEmpty else {
            registerError = ChatTopicError.empty.message
            return false
        }
        let ids = form.attachments.map(\.id)
        let key = key("topic", [form.title, form.note, ids.joined(separator: ","), "\(form.front)", "\(form.investigate)"])
        isSaving = true
        registerError = nil
        defer { isSaving = false }
        do {
            let topic = try await api.createChatTopic(form, clientKey: key)
            write { $0.keys["topic"] = nil }
            setRegister(nil)
            if let from = form.from {
                editComposer(from) { now in
                    if now.text == form.fromText { now.text = "" }
                    now.attachments.removeAll { ids.contains($0.id) }
                }
            }
            put(topic)
            notice = form.front ? "다음 순서로 등록했어요." : "주제를 등록했어요."
            return true
        } catch {
            let why = ChatTopicError(error)
            if why == .keyReused { write { $0.keys["topic"] = nil } }
            registerError = why.message
            let gone = goneChatAttachments(error)
            if !gone.isEmpty, var now = register {
                now.attachments.mark(gone: gone)
                setRegister(now)
            }
            if let from = form.from { markGone(from, gone) }
            return false
        }
    }

    func attachToRegister(filename: String, bytes: Data?) async {
        guard let api, let form = register, !isSaving else { return }
        guard let bytes else {
            registerError = ChatAttachmentError.unreadable.message
            return
        }
        if let refusal = ChatAttachmentError.refusal(held: form.attachments, adding: bytes.count) {
            registerError = refusal.message
            return
        }
        isSaving = true
        registerError = nil
        defer { isSaving = false }
        do {
            let saved = try await api.uploadChatAttachment(filename: filename, bytes: bytes)
            guard var now = register else { return }
            now.attachments.append(saved)
            setRegister(now)
        } catch {
            registerError = ChatAttachmentError(error).message
        }
    }

    func refuseRegisterAttachment(_ reason: ChatAttachmentError) { registerError = reason.message }
}
