import Foundation

// PRD-AI채팅 AC17~AC20: topics line up what to talk about next over the one
// conversation. They share its AI context; only what a message belongs to, and
// what is shown, is kept apart.

/// Where the topics stand, as every conversation read carries it. A moved `rev` means re-read the list.
public struct ChatTopicStatus: Codable, Hashable, Sendable {
    public var activeID: Int64
    public var activeTitle: String
    public var waiting: Int
    public var held: Int
    public var rev: Int64

    enum CodingKeys: String, CodingKey {
        case activeID = "active_id"
        case activeTitle = "active_title"
        case waiting, held, rev
    }

    public init(activeID: Int64 = 0, activeTitle: String = "", waiting: Int = 0, held: Int = 0, rev: Int64 = 0) {
        self.activeID = activeID
        self.activeTitle = activeTitle
        self.waiting = waiting
        self.held = held
        self.rev = rev
    }
}

public struct ChatTopicSummary: Codable, Hashable, Sendable {
    public let agreed: String
    public let result: String
    public let open: String
    public let next: String
    /// The topic went on after this was written.
    public let stale: Bool
}

public struct ChatTopicInvestigation: Codable, Hashable, Sendable {
    public let state: String
    public let question: String
    public let result: String
    public let at: Int64

    public var isOngoing: Bool { state == "queued" || state == "running" }

    public var label: String {
        switch state {
        case "queued": return "조사 대기 중"
        case "running": return "조사 중"
        case "failed": return "조사 실패"
        default: return "조사 완료"
        }
    }
}

public struct ChatTopicTask: Codable, Hashable, Identifiable, Sendable {
    public let taskID: String
    public let title: String
    public let source: String

    public var id: String { taskID }

    enum CodingKeys: String, CodingKey {
        case taskID = "task_id"
        case title, source
    }
}

/// A task of the session, as far as a topic shows it. It is only read: what the
/// person does about a task is done where it is now.
public struct ChatTask: Codable, Hashable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let status: String
    public let description: String?
    public let completionCriteria: String?

    enum CodingKeys: String, CodingKey {
        case id, title, status, description
        case completionCriteria = "completion_criteria"
    }

    public var awaitsReview: Bool { status == "review" }

    public var statusLabel: String {
        switch status {
        case "review": return "검토"
        case "running": return "진행"
        case "planned": return "예정"
        case "completed": return "완료"
        case "cancelled": return "취소"
        default: return "알 수 없음"
        }
    }
}

public struct ChatTopicNote: Codable, Hashable, Identifiable, Sendable {
    public let id: Int64
    public let content: String
    public let delivered: Bool
    public let createdAt: Int64
    public let attachments: [SentAttachment]?

    enum CodingKeys: String, CodingKey {
        case id, content, delivered, attachments
        case createdAt = "created_at"
    }
}

public struct ChatTopic: Codable, Hashable, Identifiable, Sendable {
    public enum State: String, Codable, Sendable {
        case active, waiting, held, done

        public var label: String {
            switch self {
            case .active: return "진행 중"
            case .waiting: return "대기"
            case .held: return "보류"
            case .done: return "마무리"
            }
        }
    }

    public let id: Int64
    public let title: String
    public let state: State
    public let position: Int64
    public let summary: ChatTopicSummary?
    public let proposal: String?
    public let investigation: ChatTopicInvestigation?
    public let tasks: [ChatTopicTask]?
    public let noteCount: Int
    public let pendingNotes: Int
    public let lastMessageID: Int64
    public let notes: [ChatTopicNote]?

    enum CodingKeys: String, CodingKey {
        case id, title, state, position, summary, proposal, investigation, tasks, notes
        case noteCount = "note_count"
        case pendingNotes = "pending_notes"
        case lastMessageID = "last_message_id"
    }

    public var name: String { title.isEmpty ? "제목 만드는 중" : title }

    /// The AI thinks this one can be wrapped up. Only the person's tap does it.
    public var proposesWrapUp: Bool { state == .active && proposal == "wrap_up" }

    /// How many of the linked tasks are among `reviews`, the ones waiting for the person's review.
    public func reviewsWaiting(_ reviews: Set<String>) -> Int {
        (tasks ?? []).filter { reviews.contains($0.taskID) }.count
    }

    public func line(reviews: Set<String> = []) -> String {
        var parts = [state.label]
        if pendingNotes > 0 { parts.append("전달 전 메모 \(pendingNotes)") }
        if let investigation { parts.append(investigation.label) }
        if let tasks, !tasks.isEmpty { parts.append("작업 \(tasks.count)") }
        if reviewsWaiting(reviews) > 0 { parts.append("검토 기다림 \(reviewsWaiting(reviews))") }
        if proposesWrapUp { parts.append("마무리 제안") }
        return parts.joined(separator: " · ")
    }
}

/// Why a topic action did not happen. Each refusal has its own code because each is a different thing to do next.
public enum ChatTopicError: Hashable, Sendable {
    case empty, keyReused, tooLarge, tooManyFiles, attachmentGone, orderChanged, notFound, stateChanged
    case activeChanged, investigating, taskNotFound, taskMoved, tasksUnavailable, unreachable, failed

    public init(_ error: Error) {
        switch error as? APIError {
        case let .badStatus(status, body)?:
            let codes: [(String, ChatTopicError)] = [
                ("topic_empty", .empty), ("client_key_reused", .keyReused), ("topic_order_changed", .orderChanged),
                ("topic_not_found", .notFound), ("topic_state", .stateChanged),
                ("topic_active_changed", .activeChanged), ("topic_resolution_required", .activeChanged),
                ("topic_investigation_active", .investigating), ("task_not_found", .taskNotFound),
                ("attachments_gone", .attachmentGone), ("topic_task_moved", .taskMoved), ("tasks_unavailable", .tasksUnavailable),
            ]
            if let named = codes.first(where: { body.contains("\"\($0.0)\"") }) {
                self = named.1
                return
            }
            switch status {
            case 404: self = .attachmentGone
            case 413: self = .tooLarge
            case 422: self = .tooManyFiles
            case 502, 503, 504: self = .unreachable
            default: self = .failed
            }
        case .transport?, .missingBaseURL?: self = .unreachable
        default: self = .failed
        }
    }

    public var message: String {
        switch self {
        case .empty: return "제목이나 내용, 첨부 중 하나는 있어야 해요."
        case .keyReused: return "저장하던 내용이 바뀌어 저장하지 않았어요. 다시 저장해 주세요."
        case .tooLarge: return "내용이 너무 길어요. 16 KB 이하로 줄여 주세요."
        case .tooManyFiles: return "첨부가 너무 많아요. 개수나 용량을 줄여 주세요."
        case .attachmentGone: return "보관 기한이 지난 첨부가 있어 저장하지 않았어요. 표시된 첨부를 빼거나 다시 골라 주세요. 글과 다른 첨부는 그대로예요."
        case .orderChanged: return "그 사이 대기 순서가 바뀌었어요. 새 순서를 불러왔으니 다시 옮겨 주세요."
        case .notFound: return "이 주제를 찾지 못했어요."
        case .stateChanged: return "그 사이 주제 상태가 바뀌었어요. 지금 상태를 다시 불러왔어요."
        case .activeChanged: return "그 사이 진행 중인 주제가 바뀌었어요. 확인하고 다시 골라 주세요."
        case .investigating: return "이미 사전 조사를 하고 있어요."
        case .taskNotFound: return "이 작업을 찾지 못했어요."
        case .taskMoved: return "그 사이 이 작업의 연결이 바뀌었어요. 지금 연결을 다시 불러왔어요."
        case .tasksUnavailable: return "지금은 작업 목록을 읽지 못해 연결할 수 없어요."
        case .unreachable: return "서버에 연결하지 못했어요. 쓴 내용은 그대로 두었으니 다시 시도해 주세요."
        case .failed: return "요청을 처리하지 못했어요."
        }
    }
}
