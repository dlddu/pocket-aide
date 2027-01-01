import Foundation

public enum ChatError: Hashable, Sendable {
    case busy
    case noConversation
    case tooLarge
    case unreachable
    case slotsBusy
    case failed
    case topicNotActive
    case topicGone
    case queueFull
    case keyReused
    case unconfirmed
    case canceled
    case attachmentGone

    public static let maxMessageBytes = 16 * 1024

    public init(_ error: Error, refreshing: Bool = false) {
        switch error as? APIError {
        case let .badStatus(_, body)? where Self.code(in: body) != nil:
            self = Self.code(in: body) ?? .failed
        case let .badStatus(status, body)?:
            switch status {
            case 409: self = refreshing && body.contains("send a message first") ? .noConversation : .busy
            case 413: self = .tooLarge
            case 503: self = body.contains(APIError.authPoolExhaustedCode) ? .slotsBusy : .unreachable
            case 502, 504: self = .unreachable
            default: self = .failed
            }
        case .transport?, .missingBaseURL?:
            self = .unreachable
        default:
            self = .failed
        }
    }

    public var message: String {
        switch self {
        case .busy: return "이전 답이 끝난 뒤에 다시 해 주세요."
        case .noConversation: return "먼저 메시지를 한 번 보내 주세요."
        case .tooLarge: return "메시지가 너무 깁니다."
        case .unreachable: return "세션 플랫폼에 연결하지 못했어요. 잠시 뒤 다시 시도해 주세요."
        case .slotsBusy: return "로그인 슬롯이 모두 사용 중이에요. 다른 세션이 끝난 뒤 다시 시도해 주세요."
        case .failed: return "요청을 처리하지 못했어요."
        case .topicNotActive: return "이 주제는 지금 진행 중이 아니에요. 쓴 내용은 그대로 두었어요."
        case .topicGone: return "이 주제를 찾지 못했어요. 쓴 내용은 그대로 두었어요."
        case .queueFull: return "이미 기다리는 메시지가 있어요. 그 메시지가 나간 뒤에 다시 보내 주세요."
        case .keyReused: return "보낸 내용이 바뀌어 보내지 않았어요. 다시 보내 주세요."
        case .unconfirmed: return "메시지가 접수됐는지 확인하지 못했어요. 그대로 다시 보내면 같은 메시지로 확인하고 두 번 보내지 않아요."
        case .attachmentGone: return "보관 기한이 지난 첨부가 있어 보내지 않았어요. 표시된 첨부를 빼거나 다시 골라 주세요. 글과 다른 첨부는 그대로예요."
        case .canceled: return "취소한 메시지라 보내지 않았어요. 보내려면 다시 눌러 주세요."
        }
    }

    private static func code(in body: String) -> ChatError? {
        let codes: [(String, ChatError)] = [
            ("topic_not_active", .topicNotActive), ("topic_not_found", .topicGone),
            ("queue_full", .queueFull), ("client_key_reused", .keyReused),
            ("attachments_gone", .attachmentGone),
        ]
        return codes.first { body.contains("\"\($0.0)\"") }?.1
    }
}
