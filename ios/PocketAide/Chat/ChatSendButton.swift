import DesignSystem
import PocketAideAPI
import SwiftUI

/// Tapping sends where the person is. Holding offers the other ways, each for this one time.
struct ChatSendButton: View {
    @ObservedObject var viewModel: ChatViewModel
    @ObservedObject var topics: ChatTopicsModel

    private let area: DesignTokens.Area = .aiChat
    private static let size: CGFloat = 44

    var body: some View {
        // Words, photos, or both — a photo on its own is a message too.
        let hasWords = viewModel.hasSomethingToSend(viewModel.draft.text)
        let canSend = hasWords && viewModel.canCompose
        if topics.isOffered {
            Menu {
                Button("일반 대화로 한 번 보내기") { Task { await viewModel.sendDraft(topicID: 0) } }
                    .disabled(!viewModel.canSend || !hasWords)
                Button("새 주제로 등록") { topics.openRegister(lifts: true) }
                Button("다음 순서로 등록") { topics.openRegister(lifts: true, front: true) }
            } label: {
                sendLabel
            } primaryAction: {
                if canSend { sendHere() }
            }
            .opacity(canSend ? 1 : 0.4)
            .accessibilityLabel(topics.composes == .note ? "메모 남기기" : "보내기")
            .accessibilityHint("길게 누르면 다른 방법으로 보낼 수 있어요")
            .accessibilityIdentifier("chat.composer.send")
        } else {
            Button(action: sendHere) { sendLabel }
                .buttonStyle(.plain)
                .disabled(!canSend)
                .opacity(canSend ? 1 : 0.4)
                .accessibilityLabel("보내기")
                .accessibilityIdentifier("chat.composer.send")
        }
    }

    private func sendHere() {
        guard viewModel.canCompose else { return }
        Task {
            if topics.composes == .note { await topics.addNote() } else { await viewModel.sendDraft() }
        }
    }

    private var sendLabel: some View {
        Group {
            if viewModel.isSending {
                ProgressView().tint(DesignTokens.Color.card(area))
            } else {
                Image(systemName: "arrow.up")
                    .font(.system(size: 16, weight: .bold))
            }
        }
        .frame(width: Self.size, height: Self.size)
        .background(Circle().fill(DesignTokens.Color.accent(area)))
        .foregroundStyle(DesignTokens.Color.card(area))
    }
}
