import DesignSystem
import PocketAideAPI
import SwiftUI

/// Registering a topic, over the conversation and apart from its composer.
struct ChatTopicRegisterSheet<Attach: View>: View {
    @ObservedObject var model: ChatTopicsModel
    @ViewBuilder let attach: () -> Attach

    private func field<Value>(_ path: WritableKeyPath<ChatTopicRegister, Value>, _ empty: Value) -> Binding<Value> {
        Binding(
            get: { model.register?[keyPath: path] ?? empty },
            set: { value in model.editRegister { $0[keyPath: path] = value } }
        )
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("제목 (비우면 자동으로 지어요)", text: field(\.title, ""))
                        .accessibilityIdentifier("chat.register.title")
                    TextField("메모", text: field(\.note, ""), axis: .vertical)
                        .lineLimit(3...10)
                        .accessibilityIdentifier("chat.register.note")
                } footer: {
                    Text("시작하기 전까지 AI에게 전달하지 않아요.")
                }
                Section("첨부") {
                    ForEach(model.register?.attachments ?? []) { file in
                        Button("\(file.filename) · \(file.isGone ? "기한이 지나 다시 골라 주세요" : formatAttachmentSize(file.bytes)) ×") {
                            model.editRegister { $0.attachments.removeAll { $0.id == file.id } }
                        }
                        .accessibilityLabel("첨부 제거: \(file.filename)")
                    }
                    attach()
                }
                Section {
                    Toggle("다음 순서로 (맨 앞에 등록)", isOn: field(\.front, false))
                        .accessibilityIdentifier("chat.register.front")
                    Toggle("사전 조사 (읽기만 해요)", isOn: field(\.investigate, false))
                        .accessibilityIdentifier("chat.register.investigate")
                }
                if let error = model.registerError {
                    Text(error)
                        .foregroundStyle(DesignTokens.StatusColor.failure)
                        .accessibilityIdentifier("chat.register.error")
                }
            }
            .navigationTitle("주제 등록")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("취소", action: model.cancelRegister).accessibilityIdentifier("chat.register.cancel")
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(model.isSaving ? "저장 중" : "등록") { Task { await model.saveRegister() } }
                        .disabled(model.isSaving || model.register?.isEmpty != false)
                        .accessibilityIdentifier("chat.register.save")
                }
            }
        }
        .interactiveDismissDisabled(model.isSaving)
    }
}

/// What a topic has gathered: its summary, look-up, notes and the tasks it is linked with.
struct ChatTopicDetailSheet: View {
    @ObservedObject var model: ChatTopicsModel
    @Environment(\.dismiss) private var dismiss
    @State private var title = ""
    @State private var question = ""

    var body: some View {
        NavigationStack {
            Form {
                if let topic = model.topic { sections(topic) }
                ChatTopicNotice(model: model)
            }
            .navigationTitle("주제 자세히")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("닫기") { dismiss() } } }
        }
        .onAppear { title = model.topic?.title ?? "" }
        .task { await model.pollTasks() }
    }

    @ViewBuilder
    private func sections(_ topic: ChatTopic) -> some View {
        Section("제목") {
            TextField("주제 제목", text: $title).accessibilityIdentifier("chat.topic.rename")
            if !title.trimmingCharacters(in: .whitespaces).isEmpty, title != topic.title {
                Button("제목 바꾸기") { Task { await model.rename(topic.id, title) } }
            }
        }
        if let summary = topic.summary {
            Section(summary.stale ? "요약 (그 뒤로 대화가 더 있었어요)" : "요약") {
                ForEach([("합의", summary.agreed), ("결과", summary.result), ("미결", summary.open), ("다음", summary.next)], id: \.0) { part in
                    if !part.1.isEmpty { Text("\(part.0): \(part.1)") }
                }
            }
        }
        investigation(topic)
        if let notes = topic.notes, !notes.isEmpty {
            Section("메모") {
                ForEach(notes) { note in
                    VStack(alignment: .leading) {
                        if !note.content.isEmpty { Text(note.content) }
                        ForEach(Array((note.attachments ?? []).enumerated()), id: \.offset) { _, file in
                            Text("\(file.filename) · \(formatAttachmentSize(file.bytes))").font(.footnote)
                        }
                        Text(note.delivered ? "AI에게 전달했어요" : "아직 전달하지 않았어요").font(.footnote)
                    }
                }
            }
        }
        Section("관련 작업") {
            ForEach(topic.tasks ?? []) { link in
                ChatTopicTaskRow(model: model, topic: topic, link: link) { dismiss() }
            }
            if model.tasksFailed {
                Text("작업 목록을 읽지 못했어요. 이어 둔 작업은 그대로예요.")
                    .font(.footnote)
                    .accessibilityIdentifier("chat.topic.task.error")
            }
            NavigationLink("작업 연결하기") { ChatTopicTaskPicker(model: model, topicID: topic.id) }
                .accessibilityIdentifier("chat.topic.task.add")
        }
    }

    private func investigation(_ topic: ChatTopic) -> some View {
        Section("사전 조사") {
            if let look = topic.investigation {
                Text(look.label).accessibilityIdentifier("chat.topic.investigation")
                if !look.question.isEmpty { Text("물어본 것: \(look.question)") }
                if !look.result.isEmpty { Text(look.result).textSelection(.enabled) }
            }
            if topic.investigation?.isOngoing != true, topic.state != .done {
                TextField("무엇을 조사할까요? (비워도 돼요)", text: $question, axis: .vertical)
                Button(topic.investigation == nil ? "읽기만 하는 조사 시작" : "다시 조사") {
                    Task { await model.investigate(topic.id, question) }
                }
                .disabled(model.isActing)
                .accessibilityIdentifier("chat.topic.investigate")
            }
        }
    }
}

/// One linked task: where it stands, and what can be done about the link.
private struct ChatTopicTaskRow: View {
    @ObservedObject var model: ChatTopicsModel
    let topic: ChatTopic
    let link: ChatTopicTask
    let onLeave: () -> Void

    private var task: ChatTask? { model.tasks?.first { $0.id == link.taskID } }
    private var others: [ChatTopic] {
        let linked = Set(model.topics(of: link.taskID).map(\.id))
        return model.topics.filter { $0.id != topic.id && $0.state != .done && !linked.contains($0.id) }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.xs) {
            if let task {
                NavigationLink { ChatTaskPage(model: model, task: task, onLeave: onLeave) } label: { label }
                    .accessibilityIdentifier("chat.topic.task.open.\(link.taskID)")
            } else {
                label
            }
            HStack {
                if !others.isEmpty {
                    Menu("다른 주제로 옮기기") {
                        ForEach(others) { other in
                            Button(other.name) { Task { await model.moveTask(link.taskID, from: topic.id, to: other.id) } }
                        }
                    }
                    .accessibilityIdentifier("chat.topic.task.move.\(link.taskID)")
                }
                Spacer()
                Button("연결 해제") { Task { await model.unlinkTask(topic.id, link.taskID) } }
                    .accessibilityIdentifier("chat.topic.task.unlink.\(link.taskID)")
            }
            .buttonStyle(.borderless)
            .font(.footnote)
            .disabled(model.isActing)
        }
    }

    private var label: some View {
        VStack(alignment: .leading) {
            Text(link.title.isEmpty ? task?.title ?? link.taskID : link.title)
            if let task {
                Text(task.awaitsReview ? "검토를 기다리고 있어요" : task.statusLabel).font(.footnote)
            }
        }
    }
}

/// Picks a task to link. Nothing here changes a task.
private struct ChatTopicTaskPicker: View {
    @ObservedObject var model: ChatTopicsModel
    let topicID: Int64
    @State private var query = ""

    private var offered: [ChatTask] {
        let linked = Set((model.topics.first { $0.id == topicID }?.tasks ?? []).map(\.taskID))
        let asked = query.trimmingCharacters(in: .whitespaces)
        return (model.tasks ?? []).filter { !linked.contains($0.id) && (asked.isEmpty || $0.title.localizedCaseInsensitiveContains(asked)) }
    }

    var body: some View {
        List {
            ChatTopicNotice(model: model)
            if model.tasksFailed {
                Button("작업 목록을 읽지 못했어요. 다시 읽기") { Task { await model.loadTasks() } }
            } else if offered.isEmpty {
                Text(model.tasks == nil ? "작업 목록을 불러오는 중이에요." : "연결할 작업이 없어요.")
            }
            ForEach(offered) { task in
                Button {
                    Task { await model.linkTask(topicID, task.id) }
                } label: {
                    VStack(alignment: .leading) {
                        Text(task.title)
                        Text(task.awaitsReview ? "검토를 기다리고 있어요" : task.statusLabel).font(.footnote)
                    }
                }
                .disabled(model.isActing)
                .accessibilityHint("이 주제에 연결해요")
                .accessibilityIdentifier("chat.topic.task.link.\(task.id)")
            }
        }
        .searchable(text: $query, prompt: "작업 찾기")
        .navigationTitle("작업 연결하기")
        .navigationBarTitleDisplayMode(.inline)
    }
}

/// A task as its topics need it, and the way back to each of them. It is read only.
private struct ChatTaskPage: View {
    @ObservedObject var model: ChatTopicsModel
    let task: ChatTask
    let onLeave: () -> Void

    var body: some View {
        List {
            Section {
                Text(task.title).font(.headline)
                Text(task.awaitsReview ? "검토를 기다리고 있어요" : task.statusLabel)
                if let text = task.description, !text.isEmpty { Text(text) }
            }
            if let text = task.completionCriteria, !text.isEmpty { Section("완료 기준") { Text(text) } }
            Section("이어 둔 주제") {
                ForEach(model.topics(of: task.id)) { topic in
                    Button("\(topic.name) · \(topic.state.label)") {
                        Task { await model.open(topic.id) }
                        onLeave()
                    }
                    .accessibilityIdentifier("chat.task.topic.\(topic.id)")
                }
            }
        }
        .navigationTitle("작업")
        .navigationBarTitleDisplayMode(.inline)
    }
}
