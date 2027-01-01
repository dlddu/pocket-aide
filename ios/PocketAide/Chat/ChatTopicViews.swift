import DesignSystem
import PocketAideAPI
import SwiftUI

private let area: DesignTokens.Area = .aiChat

private func muted(_ text: String) -> some View {
    Text(text)
        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
        .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.6))
}

private func words(_ text: String, bold: Bool = false) -> some View {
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

    private func place(_ subviews: Subviews, width: CGFloat) -> (frames: [CGRect], width: CGFloat, height: CGFloat) {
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
        return (frames, widest, y + row)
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
                words(topic.name, bold: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("chat.topic.title")
                muted(topic.line(reviews: model.reviews)).accessibilityIdentifier("chat.topic.state")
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
                    muted("AI가 이 주제를 마무리하자고 해요.")
                    ChatTopicChip("마무리", "chat.topic.proposal.accept") { Task { await model.setState(topic.id, .done) } }
                    ChatTopicChip("계속하기", "chat.topic.proposal.dismiss") { Task { await model.dismissProposal(topic.id) } }
                }
            }
            if let next = model.next, next.id != model.topicID {
                ChatFlow {
                    muted("다음 주제: \(next.name)")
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

private struct ChatTopicNotice: View {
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

/// The topics in order, or the finished ones. Beside the conversation in a wide window, over it in a narrow one.
struct ChatTopicShelf: View {
    @ObservedObject var model: ChatTopicsModel
    let beside: Bool

    private var isArchive: Bool { model.shelf == .archive }

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: DesignTokens.Spacing.sm) {
                words(isArchive ? "보관함" : "주제 목록", bold: true).accessibilityAddTraits(.isHeader)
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
                if model.rows.isEmpty { muted(emptyText).accessibilityIdentifier("chat.shelf.empty") }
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
                    words(topic.name, bold: true)
                    muted(topic.line(reviews: model.reviews) + (model.unread.contains(topic.id) ? " · 새 답" : ""))
                    if topic.state == .done, let agreed = topic.summary?.agreed, !agreed.isEmpty { muted(agreed) }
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
                    muted("≡ 끌어서 순서 바꾸기").accessibilityHidden(true)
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
