import Foundation

struct ChatTopicList: Decodable { let topics: [ChatTopic] }
struct ChatTaskList: Decodable { let tasks: [ChatTask] }

struct ChatTopicCreatePayload: Encodable {
    let title: String
    let note: String
    let attachmentIds: [String]
    let front: Bool
    let investigate: Bool
    let clientKey: String

    enum CodingKeys: String, CodingKey {
        case title, note, front, investigate
        case attachmentIds = "attachment_ids"
        case clientKey = "client_key"
    }
}

struct ChatTopicPatchPayload: Encodable {
    var title: String?
    var state: String?
    var dismissProposal: Bool?

    enum CodingKeys: String, CodingKey {
        case title, state
        case dismissProposal = "dismiss_proposal"
    }
}

struct ChatTopicNotePayload: Encodable {
    let content: String
    let attachmentIds: [String]
    let clientKey: String

    enum CodingKeys: String, CodingKey {
        case content
        case attachmentIds = "attachment_ids"
        case clientKey = "client_key"
    }
}

struct ChatTopicActivatePayload: Encodable {
    let expectedActiveID: Int64
    let resolution: String?

    enum CodingKeys: String, CodingKey {
        case expectedActiveID = "expected_active_id"
        case resolution
    }
}

struct ChatTopicInvestigatePayload: Encodable { let question: String? }
struct ChatTopicOrderPayload: Encodable { let ids: [Int64] }

struct ChatTopicTaskPayload: Encodable {
    let fromTopicID: Int64?

    enum CodingKeys: String, CodingKey { case fromTopicID = "from_topic_id" }
}

private let topicsPath = "/api/chat/topics"

public extension APIClient {
    func chatTopics(query: String = "") async throws -> [ChatTopic] {
        let asked = query.trimmingCharacters(in: .whitespacesAndNewlines)
            .addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? ""
        let list: ChatTopicList = try await get(asked.isEmpty ? topicsPath : "\(topicsPath)?q=\(asked)", authenticated: true)
        return list.topics
    }

    func chatTopic(_ id: Int64) async throws -> ChatTopic {
        try await get("\(topicsPath)/\(id)", authenticated: true)
    }

    /// The topic's own messages; `before` 0 asks for the newest page.
    func chatTopicMessages(_ id: Int64, before: Int64, limit: Int) async throws -> ChatMessagePage {
        try await get("\(topicsPath)/\(id)/messages?limit=\(limit)" + (before > 0 ? "&before=\(before)" : ""), authenticated: true)
    }

    func createChatTopic(_ form: ChatTopicRegister, clientKey: String) async throws -> ChatTopic {
        try await post(topicsPath, body: ChatTopicCreatePayload(
            title: form.title.trimmingCharacters(in: .whitespacesAndNewlines), note: form.note,
            attachmentIds: form.attachments.map(\.id), front: form.front, investigate: form.investigate, clientKey: clientKey
        ))
    }

    func renameChatTopic(_ id: Int64, title: String) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(title: title))
    }

    func setChatTopicState(_ id: Int64, _ state: ChatTopic.State) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(state: state.rawValue))
    }

    func dismissChatTopicProposal(_ id: Int64) async throws -> ChatTopic {
        try await patch("\(topicsPath)/\(id)", body: ChatTopicPatchPayload(dismissProposal: true))
    }

    /// Makes `id` the active topic. `expectedActiveID` is the one the person was
    /// shown, so a choice made about one topic is never applied to another.
    func activateChatTopic(_ id: Int64, expectedActiveID: Int64, resolution: ChatTopic.State?) async throws -> ChatTopic {
        try await post("\(topicsPath)/\(id)/activate", body: ChatTopicActivatePayload(
            expectedActiveID: expectedActiveID, resolution: resolution?.rawValue
        ))
    }

    func addChatTopicNote(_ id: Int64, content: String, attachmentIds: [String], clientKey: String) async throws -> ChatTopic {
        try await post("\(topicsPath)/\(id)/notes", body: ChatTopicNotePayload(
            content: content, attachmentIds: attachmentIds, clientKey: clientKey
        ))
    }

    func investigateChatTopic(_ id: Int64, question: String) async throws -> ChatTopic {
        let asked = question.trimmingCharacters(in: .whitespacesAndNewlines)
        return try await post("\(topicsPath)/\(id)/investigate", body: ChatTopicInvestigatePayload(question: asked.isEmpty ? nil : asked))
    }

    func orderChatTopics(_ ids: [Int64]) async throws {
        let _: EmptyResponse = try await put("\(topicsPath)/order", body: ChatTopicOrderPayload(ids: ids))
    }

    /// The tasks of the session answering the chat.
    func chatTasks() async throws -> [ChatTask] {
        let list: ChatTaskList = try await get("/api/chat/tasks", authenticated: true)
        return list.tasks
    }

    /// Links a task, or with `from` takes the link over from that topic in one step.
    func linkChatTopicTask(_ id: Int64, taskID: String, from: Int64? = nil) async throws -> ChatTopic {
        try await put(taskPath(id, taskID), body: ChatTopicTaskPayload(fromTopicID: from))
    }

    func unlinkChatTopicTask(_ id: Int64, taskID: String) async throws {
        try await delete(taskPath(id, taskID), authenticated: true)
    }
}

private func taskPath(_ id: Int64, _ taskID: String) -> String {
    "\(topicsPath)/\(id)/tasks/\(taskID.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? taskID)"
}
