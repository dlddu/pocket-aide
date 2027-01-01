import DesignSystem
import PocketAideAPI
import SwiftUI

private let area: DesignTokens.Area = .aiChat

func chatTopicMuted(_ text: String) -> some View {
    Text(text)
        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
        .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.6))
}

func chatTopicWords(_ text: String, bold: Bool = false) -> some View {
    Text(text)
        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.body, weight: bold ? .bold : .regular))
        .foregroundStyle(DesignTokens.Color.ink(area))
}

/// One small action, as the chat's other chips look.
struct ChatTopicChip: View {
    let label: String
    let identifier: String
    let action: () -> Void

    init(_ label: String, _ identifier: String, action: @escaping () -> Void) {
        self.label = label
        self.identifier = identifier
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            Text(label)
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.75))
                .padding(.horizontal, DesignTokens.Spacing.md)
                .padding(.vertical, DesignTokens.Spacing.xs)
                .background(Capsule().fill(DesignTokens.Color.card(area)))
                .overlay(Capsule().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(identifier)
    }
}

/// Lays its children in rows and wraps, so large type pushes a chip down instead of cutting it off.
struct ChatFlow: Layout {
    var spacing: CGFloat = DesignTokens.Spacing.xs

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? .infinity
        let placed = place(subviews, width: width)
        return CGSize(width: proposal.width ?? placed.width, height: placed.height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for (subview, frame) in zip(subviews, place(subviews, width: bounds.width).frames) {
            subview.place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY),
                proposal: ProposedViewSize(frame.size)
            )
        }
    }

    private struct Placed {
        let frames: [CGRect]
        let width: CGFloat
        let height: CGFloat
    }

    private func place(_ subviews: Subviews, width: CGFloat) -> Placed {
        var frames: [CGRect] = []
        var x: CGFloat = 0
        var y: CGFloat = 0
        var row: CGFloat = 0
        var widest: CGFloat = 0
        for subview in subviews {
            let size = subview.sizeThatFits(ProposedViewSize(width: width.isFinite ? width : nil, height: nil))
            if x > 0, x + size.width > width {
                x = 0
                y += row + spacing
                row = 0
            }
            frames.append(CGRect(origin: CGPoint(x: x, y: y), size: size))
            x += size.width + spacing
            row = max(row, size.height)
            widest = max(widest, x - spacing)
        }
        return Placed(frames: frames, width: widest, height: y + row)
    }
}

/// As tall as what it holds, up to [cap]. Past that it scrolls.
private struct ChatTopicBarHeight: Layout {
    let cap: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        subviews.first?.sizeThatFits(ProposedViewSize(width: proposal.width, height: cap)) ?? .zero
    }

    func placeSubviews(in bounds: CGRect, proposal _: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        subviews.first?.place(at: bounds.origin, proposal: ProposedViewSize(bounds.size))
    }
}

/// Where the conversation stands among its topics. Nothing at all for somebody
/// who has none, so the general chat loses no room to it.
struct ChatTopicBar: View {
    @ObservedObject var model: ChatTopicsModel
    /// The room this and the messages have between them.
    let room: CGFloat
    let onDetail: () -> Void

    var body: some View {
        if let status = model.status,
           model.topicID != 0 || !model.topics.isEmpty || model.notice != nil || model.error != nil {
            ChatTopicBarHeight(cap: ChatTopicsModel.barHeight(in: room)) {
                ViewThatFits(in: .vertical) {
                    content(status)
                    ScrollView { content(status) }
                }
            }
        }
    }

    private func content(_ status: ChatTopicStatus) -> some View {
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.xs) {
            if let topic = model.topic {
                chatTopicWords(topic.name, bold: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("chat.topic.title")
                chatTopicMuted(topic.line(reviews: model.reviews)).accessibilityIdentifier("chat.topic.state")
            }
            ChatFlow {
                if model.topicID != 0 {
                    ChatTopicChip(model.elsewhere > 0 ? "전체 대화 · 새 답 \(model.elsewhere)" : "전체 대화", "chat.topic.all") {
                        Task { await model.open(0) }
                    }
                }
                if status.activeID != 0, status.activeID != model.topicID {
                    ChatTopicChip("지금 주제: \(status.activeTitle.isEmpty ? "제목 만드는 중" : status.activeTitle)", "chat.topic.active") {
                        Task { await model.open(status.activeID) }
                    }
                }
                ChatTopicChip(
                    "주제 목록 · 대기 \(status.waiting) · 보류 \(status.held)" + (model.unread.isEmpty ? "" : " · 새 답 \(model.unread.count)"),
                    "chat.topic.list"
                ) { model.openShelf(.topics) }
                if let topic = model.topic {
                    actions(topic)
                    ChatTopicChip("자세히", "chat.topic.detail", action: onDetail)
                }
            }
            if let topic = model.topic, topic.proposesWrapUp {
                ChatFlow {
                    chatTopicMuted("AI가 이 주제를 마무리하자고 해요.")
                    ChatTopicChip("마무리", "chat.topic.proposal.accept") { Task { await model.setState(topic.id, .done) } }
                    ChatTopicChip("계속하기", "chat.topic.proposal.dismiss") { Task { await model.dismissProposal(topic.id) } }
                }
            }
            if let next = model.next, next.id != model.topicID {
                ChatFlow {
                    chatTopicMuted("다음 주제: \(next.name)")
                    ChatTopicChip("시작", "chat.topic.next.start") { Task { await model.requestActivate(next.id) } }
                }
            }
            ChatTopicNotice(model: model)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, DesignTokens.Spacing.xl)
        .padding(.vertical, DesignTokens.Spacing.sm)
    }

    /// The moves open to a topic from the state it is in. Starting one is never implied by looking.
    @ViewBuilder
    private func actions(_ topic: ChatTopic) -> some View {
        if topic.state != .active {
            ChatTopicChip(topic.state == .waiting ? "시작" : "다시 시작", "chat.topic.start") {
                Task { await model.requestActivate(topic.id) }
            }
        }
        if topic.state == .active || topic.state == .waiting {
            ChatTopicChip("보류", "chat.topic.hold") { Task { await model.setState(topic.id, .held) } }
        }
        if topic.state == .active || topic.state == .held {
            ChatTopicChip("대기로", "chat.topic.wait") { Task { await model.setState(topic.id, .waiting) } }
        }
        if topic.state != .done {
            ChatTopicChip("마무리", "chat.topic.done") { Task { await model.setState(topic.id, .done) } }
        }
    }
}

struct ChatTopicNotice: View {
    @ObservedObject var model: ChatTopicsModel

    var body: some View {
        if let text = model.error?.message ?? model.notice {
            Button(action: model.dismissNotice) {
                Text(text)
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                    .foregroundStyle(model.error == nil ? DesignTokens.Color.ink(area) : DesignTokens.StatusColor.failure)
                    .multilineTextAlignment(.leading)
            }
            .buttonStyle(.plain)
            .accessibilityHint("두 번 탭하면 닫아요")
            .accessibilityIdentifier("chat.topic.notice")
        }
    }
}
