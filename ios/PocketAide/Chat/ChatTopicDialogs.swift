import DesignSystem
import PocketAideAPI
import SwiftUI

/// What opens over the conversation for its topics, and the reading of their tasks while they show.
struct ChatTopicDialogs: ViewModifier {
    @ObservedObject var topics: ChatTopicsModel
    @Binding var showsDetail: Bool
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content
            .sheet(isPresented: $showsDetail) { ChatTopicDetailSheet(model: topics) }
            .sheet(isPresented: Binding(
                get: { topics.register != nil },
                set: { if !$0 { topics.cancelRegister() } }
            )) {
                ChatTopicRegisterSheet(model: topics) {
                    ChatAttachMenu(isBusy: topics.isSaving, identifier: "chat.register.attach", onRefused: topics.refuseRegisterAttachment) { name, data in
                        await topics.attachToRegister(filename: name, bytes: data)
                    }
                }
            }
            .confirmationDialog(
                "「\(topics.switching?.activeTitle ?? "")」을 어떻게 하고 「\(topics.switching?.title ?? "")」을 시작할까요?",
                isPresented: Binding(get: { topics.switching != nil }, set: { if !$0 { topics.cancelSwitch() } }),
                titleVisibility: .visible,
                presenting: topics.switching
            ) { asked in
                Button("마무리하고 시작") { start(asked, .done) }
                Button("보류하고 시작") { start(asked, .held) }
                Button("대기로 돌리고 시작") { start(asked, .waiting) }
                Button("취소", role: .cancel) { topics.cancelSwitch() }
            }
            .task(id: scenePhase == .active && topics.showsTasks && !showsDetail) {
                guard scenePhase == .active, topics.showsTasks, !showsDetail else { return }
                await topics.pollTasks()
            }
    }

    private func start(_ asked: ChatTopicSwitch, _ resolution: ChatTopic.State) {
        Task { await topics.activate(asked.topicID, expectedActiveID: asked.activeID, resolution: resolution) }
    }
}
