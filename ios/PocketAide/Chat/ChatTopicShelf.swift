import DesignSystem
import PocketAideAPI
import SwiftUI

private let area: DesignTokens.Area = .aiChat

/// The topics in order, or the finished ones. Beside the conversation in a wide window, over it in a narrow one.
struct ChatTopicShelf: View {
    @ObservedObject var model: ChatTopicsModel
    let beside: Bool

    private var isArchive: Bool { model.shelf == .archive }

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: DesignTokens.Spacing.sm) {
                chatTopicWords(isArchive ? "보관함" : "주제 목록", bold: true).accessibilityAddTraits(.isHeader)
                ChatFlow {
                    ChatTopicChip("전체 대화", "chat.shelf.all") { Task { await model.open(0, closesShelf: !beside) } }
                    if isArchive {
                        ChatTopicChip("주제 목록", "chat.shelf.topics") { model.openShelf(.topics) }
                    } else {
                        ChatTopicChip("보관함", "chat.shelf.archive") { model.openShelf(.archive) }
                        ChatTopicChip("주제＋", "chat.shelf.register") { model.openRegister() }
                    }
                    ChatTopicChip("닫기", "chat.shelf.close") { model.openShelf(.none) }
                }
                if isArchive {
                    TextField("제목·메모·요약에서 찾기", text: Binding(
                        get: { model.query },
                        set: { text in Task { await model.search(text) } }
                    ))
                    .textFieldStyle(.roundedBorder)
                    .accessibilityIdentifier("chat.shelf.search")
                }
                ChatTopicNotice(model: model)
                if model.rows.isEmpty { chatTopicMuted(emptyText).accessibilityIdentifier("chat.shelf.empty") }
                ForEach(model.rows) { row($0) }
            }
            .padding(DesignTokens.Spacing.lg)
        }
        .accessibilityIdentifier("chat.topic.shelf")
    }

    private var emptyText: String {
        if !model.hasLoaded { return "불러오는 중이에요." }
        if isArchive { return model.query.isEmpty ? "마무리한 주제가 여기에 모여요." : "찾는 주제가 없어요." }
        return "등록한 주제가 없어요."
    }

    @ViewBuilder
    private func row(_ topic: ChatTopic) -> some View {
        let waiting = model.waiting
        let place = waiting.firstIndex { $0.id == topic.id }
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.xs) {
            Button {
                Task { await model.open(topic.id, closesShelf: !beside) }
            } label: {
                VStack(alignment: .leading, spacing: DesignTokens.Spacing.xs) {
                    chatTopicWords(topic.name, bold: true)
                    chatTopicMuted(topic.line(reviews: model.reviews) + (model.unread.contains(topic.id) ? " · 새 답" : ""))
                    if topic.state == .done, let agreed = topic.summary?.agreed, !agreed.isEmpty { chatTopicMuted(agreed) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("주제 보기")
            .accessibilityIdentifier("chat.topic.row.\(topic.id)")
            if let place, waiting.count > 1 {
                // The two buttons do what the drag does, for VoiceOver and for anyone who cannot drag.
                ChatFlow {
                    chatTopicMuted("≡ 끌어서 순서 바꾸기").accessibilityHidden(true)
                    if place > 0 {
                        ChatTopicChip("위로", "chat.topic.up.\(topic.id)") { Task { await model.move(topic.id, by: -1) } }
                    }
                    if place < waiting.count - 1 {
                        ChatTopicChip("아래로", "chat.topic.down.\(topic.id)") { Task { await model.move(topic.id, by: 1) } }
                    }
                }
            }
        }
        .padding(DesignTokens.Spacing.md)
        .background(RoundedRectangle(cornerRadius: DesignTokens.Radius.cardLarge).fill(DesignTokens.Color.card(area)))
        .overlay(
            RoundedRectangle(cornerRadius: DesignTokens.Radius.cardLarge)
                .stroke(topic.id == model.topicID ? DesignTokens.Color.accent(area) : DesignTokens.Color.rule(area), lineWidth: 1)
        )
        .modifier(ChatTopicDrag(model: model, topicID: topic.id, place: place))
    }
}

/// Dragging one waiting topic onto another puts it in that one's place.
private struct ChatTopicDrag: ViewModifier {
    let model: ChatTopicsModel
    let topicID: Int64
    let place: Int?

    func body(content: Content) -> some View {
        if let place {
            content
                .draggable(String(topicID))
                .dropDestination(for: String.self) { dropped, _ in
                    guard let id = dropped.first.flatMap(Int64.init),
                          let from = model.waiting.firstIndex(where: { $0.id == id }), from != place else { return false }
                    Task { await model.move(id, by: place - from) }
                    return true
                }
        } else {
            content
        }
    }
}
