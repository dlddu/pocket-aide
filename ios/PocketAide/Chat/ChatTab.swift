import DesignSystem
import PhotosUI
import PocketAideAPI
import SwiftUI
import UniformTypeIdentifiers

// docs/mockups/screen-chat-text.html — header, bubbles, composer. The header's
// three actions sync the conversation on demand, refresh plugin skills (one
// conversation, no "new chat") and archive the session answering it, and the
// composer's round button sends (voice mode is not built yet).
struct ChatTab: View {
    @EnvironmentObject private var auth: AppAuthCoordinator
    @Environment(\.scenePhase) private var scenePhase
    // Held by the root rather than by this view, because the unsent draft it
    // carries has to outlive leaving the tab (PRD-AI채팅.AC14).
    @ObservedObject var viewModel: ChatViewModel
    @ObservedObject private var topics: ChatTopicsModel
    @State private var showsTopicDetail = false
    /// The message at the top of what is on screen, which is where a reading is taken up again.
    @State private var topMessage: Int64?
    @State private var olderAnchor: Int64?
    /// Where a reading further back than the first page goes once the list holds it.
    @State private var reachedMessage: Int64?
    // The three pick paths' presentation, and the photo-library selection the
    // picker writes back. These stay here, unlike the draft: they are the
    // sheet's state, and a half-open picker is not something to carry across
    // tabs. The photos themselves are on the view model, so they do outlive it.
    @State private var followsLatest = true
    // The session the confirmation was drawn for. Held rather than read again
    // when the person confirms: drawing the confirmation and tapping it are two
    // steps, and if another session took over the conversation in between the
    // server must refuse rather than archive the one that took over (AC15).
    @State private var archiveTarget: String?
    @State private var showsListEnd = false

    private let area: DesignTokens.Area = .aiChat
    private static let bottomAnchor = "chat.messages.bottom"
    private static let tail: CGFloat = 6
    private static let avatarSize: CGFloat = 28
    private static let headerButtonSize: CGFloat = 36
    private static let sendSize: CGFloat = 44
    private static let mutedOpacity = 0.55
    // Bubbles stop short of the trailing edge (patterns.md §2: 78–82% wide).
    private static let bubbleInset: CGFloat = 56
    private static let followSlack: CGFloat = 48
    /// tokens.md §6.1: from here the list of topics stands beside the conversation.
    private static let wideWidth: CGFloat = 600

    init(viewModel: ChatViewModel) {
        self.viewModel = viewModel
        topics = viewModel.topics
    }

    private var conversation: some View {
        VStack(spacing: 0) {
            ScreenHeader(
                area: area,
                title: (viewModel.conversation?.title).flatMap { $0.isEmpty ? nil : $0 } ?? "새 대화",
                subtitle: "\(viewModel.messages.count)개의 메시지"
            ) {
                HStack(spacing: DesignTokens.Spacing.sm) {
                    syncButton
                    refreshButton
                    archiveButton
                }
            }
            Rectangle().fill(DesignTokens.Color.rule(area)).frame(height: 1)
            // What the header and the composer leave, so the keyboard takes from
            // the topic bar before it takes the messages.
            GeometryReader { room in
                VStack(spacing: 0) {
                    ChatTopicBar(model: topics, room: room.size.height) { showsTopicDetail = true }
                    if let notice = viewModel.notice {
                        banner(notice, color: DesignTokens.Color.ink(area), identifier: "chat.notice")
                            .onTapGesture { viewModel.notice = nil }
                    }
                    if let error = viewModel.error {
                        banner(error.message, color: DesignTokens.StatusColor.failure, identifier: "chat.error")
                    }
                    // Its own banner, dismissable: an archive that did not happen is
                    // about the action the person just took, not about the conversation
                    // being broken — and 「아카이브 꺼짐」 is not a failure at all
                    // (PRD-11 AC8).
                    if let archiveError = viewModel.archiveError {
                        banner(
                            archiveError.message,
                            color: archiveError == .disabled ? DesignTokens.Color.ink(area) : DesignTokens.StatusColor.failure,
                            identifier: "chat.archive.error"
                        )
                        .onTapGesture { viewModel.archiveError = nil }
                    }
                    messageList.id(topics.topicID)
                }
            }
            composer
        }
    }

    var body: some View {
        GeometryReader { window in
            let beside = window.size.width >= Self.wideWidth
            let showsShelf = topics.isOffered && topics.shelf != .none
            HStack(spacing: 0) {
                if showsShelf {
                    ChatTopicShelf(model: topics, beside: beside)
                    if beside { Rectangle().fill(DesignTokens.Color.rule(area)).frame(width: 1) }
                }
                if !showsShelf || beside { conversation }
            }
        }
        .background(DesignTokens.Color.surface(area).ignoresSafeArea())
        // Asks before handing the environment back (PRD-1 AC15). It says what
        // goes and what stays: the environment is returned, and the
        // conversation is not — the next message restores this very session and
        // carries on (AC4). It is not the sessions tab's delete, so it does not
        // borrow its words about something that cannot be undone.
        .confirmationDialog(
            "이 대화를 맡은 세션을 아카이브할까요?",
            isPresented: Binding(get: { archiveTarget != nil }, set: { if !$0 { archiveTarget = nil } }),
            titleVisibility: .visible
        ) {
            Button("아카이브") {
                guard let target = archiveTarget else { return }
                archiveTarget = nil
                Task { await viewModel.archive(sessionID: target) }
            }
            .accessibilityIdentifier("chat.archive.confirm")
            Button("취소", role: .cancel) { archiveTarget = nil }
                .accessibilityIdentifier("chat.archive.cancel")
        } message: {
            Text("환경을 반납하고 작업 내용은 보관해요. 대화 기록은 그대로이고, 다음 메시지를 보내면 이 세션이 복원되어 이어져요.")
        }
        .sheet(isPresented: $showsTopicDetail) { ChatTopicDetailSheet(model: topics) }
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
        .task(id: scenePhase == .active && topics.showsTasks && !showsTopicDetail) {
            guard scenePhase == .active, topics.showsTasks, !showsTopicDetail else { return }
            await topics.pollTasks()
        }
        .task(id: scenePhase) {
            viewModel.replaceAPI(auth.api)
            guard scenePhase == .active else { return }
            await viewModel.pollWhileVisible()
        }
    }

    private func start(_ asked: ChatTopicSwitch, _ resolution: ChatTopic.State) {
        Task { await topics.activate(asked.topicID, expectedActiveID: asked.activeID, resolution: resolution) }
    }

    private var syncButton: some View {
        headerIconButton(
            systemImage: "arrow.triangle.2.circlepath",
            isLoading: viewModel.isSyncing,
            enabled: viewModel.canSync,
            accessibilityLabel: "대화 동기화",
            accessibilityIdentifier: "chat.sync.button"
        ) {
            Task { await viewModel.sync() }
        }
    }

    private var refreshButton: some View {
        headerIconButton(
            systemImage: "arrow.clockwise",
            isLoading: viewModel.isRefreshing,
            enabled: viewModel.canRefresh,
            accessibilityLabel: "스킬 새로고침",
            accessibilityIdentifier: "chat.refresh.button"
        ) {
            Task { await viewModel.refreshPlugins() }
        }
    }

    // Disabled until a session answers this conversation (before the first
    // message there is nothing to hand back) and while the server would refuse
    // anyway. A tap only opens the confirmation, and the loading state covers
    // the archive itself — so repeated taps while one is in flight send
    // nothing (PRD-1 AC15).
    private var archiveButton: some View {
        headerIconButton(
            systemImage: "archivebox",
            isLoading: viewModel.isArchiving,
            enabled: viewModel.canArchive,
            accessibilityLabel: "이 대화를 맡은 세션 아카이브",
            accessibilityIdentifier: "chat.archive.button"
        ) {
            let session = viewModel.sessionID
            guard !session.isEmpty else { return }
            archiveTarget = session
        }
    }

    private func headerIconButton(
        systemImage: String,
        isLoading: Bool,
        enabled: Bool,
        accessibilityLabel: String,
        accessibilityIdentifier: String,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView().tint(DesignTokens.Color.ink(area))
                } else {
                    Image(systemName: systemImage)
                        .font(.system(size: 14, weight: .semibold))
                }
            }
            .frame(width: Self.headerButtonSize, height: Self.headerButtonSize)
            .overlay(Circle().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
            .foregroundStyle(DesignTokens.Color.ink(area))
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.4)
        .accessibilityLabel(accessibilityLabel)
        .accessibilityIdentifier(accessibilityIdentifier)
    }

    private func banner(_ text: String, color: Color, identifier: String) -> some View {
        Text(text)
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
            .foregroundStyle(color)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, DesignTokens.Spacing.xl)
            .padding(.vertical, DesignTokens.Spacing.sm)
            .accessibilityIdentifier(identifier)
    }

    @ViewBuilder
    private var messageList: some View {
        if viewModel.hasLoaded && shownCount == 0 && !showsOlder {
            Text(topics.topicID == 0
                ? "무엇이든 물어보세요. 첫 메시지를 보내면 ChatGPT 로그인 안내가 이 대화에 나와요."
                : "아직 이 주제로 나눈 대화가 없어요.")
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.body))
                .foregroundStyle(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                .padding(DesignTokens.Spacing.xl)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .accessibilityIdentifier("chat.empty")
        } else {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: DesignTokens.Spacing.md) {
                        // Drawn from what can actually be read rather than from
                        // hasOlder alone, so there is no handle for a page
                        // nobody can ask for; a read in flight and a read that
                        // failed keep it there, as the spinner and the retry.
                        if showsOlder {
                            pageHandle(
                                "older", "이전 대화 더 보기", isLoading: isLoadingOlder, error: olderError, load: loadOlder
                            )
                        }
                        ForEach(viewModel.shownMessages) { message in
                            Group {
                                if message.isMine {
                                    myMessage(message)
                                } else {
                                    aiBubble(message.isInvestigation ? "사전 조사 결과\n" + message.content : message.content, pending: false)
                                }
                            }
                            // Each bubble is addressable by its message, so a
                            // prepended page can put the one being read back
                            // where it was (AC1 2026-11-28 개정 · AC9 「앞선
                            // 메시지도 제자리에 있다」).
                            .id(message.id)
                        }
                        if let pending = viewModel.shownPending {
                            aiBubble(pending.content, pending: true)
                        }
                        if let queued = viewModel.shownQueued {
                            queuedBubble(queued)
                        }
                        if let past = topics.past {
                            pageHandle(
                                "newer", "이후 대화 더 보기", isLoading: past.isLoadingNewer, error: past.newerError
                            ) { await topics.readPast(after: true) }
                        }
                        Color.clear.frame(height: 1).id(Self.bottomAnchor)
                    }
                    .scrollTargetLayout()
                    .padding(.horizontal, DesignTokens.Spacing.xl)
                    .padding(.vertical, DesignTokens.Spacing.lg)
                }
                .onScrollTargetVisibilityChange(idType: Int64.self, threshold: 0.1) { topMessage = $0.min() }
                .onScrollPhaseChange { _, phase, context in
                    if phase == .idle {
                        guard !followsLatest else {
                            topics.keepReading(at: nil)
                            return
                        }
                        // The end of a stretch of the past is a place to read on from, not to stay at.
                        followsLatest = topics.past == nil && Self.isAtEnd(
                            visibleMaxY: context.geometry.visibleRect.maxY,
                            contentHeight: context.geometry.contentSize.height
                        )
                        topics.keepReading(at: followsLatest ? nil : topMessage)
                    } else if phase != .animating {
                        followsLatest = false
                    }
                }
                .onScrollGeometryChange(for: Bool.self) { geometry in
                    Self.isAtEnd(
                        visibleMaxY: geometry.visibleRect.maxY,
                        contentHeight: geometry.contentSize.height
                    )
                } action: { _, atEnd in
                    showsListEnd = !atEnd
                }
                // A page of the past arriving is the one change of the list
                // that must not follow the end: somebody scrolled back to read,
                // and the messages that went in above theirs would otherwise
                // carry the list away from what they were reading. Putting the
                // message that was at the top back at the top is what keeps
                // their place, since the content above it is new and taller.
                // With no page prepended this is exactly follow(proxy), which
                // is what 「맨 아래로」 and the streaming reply rely on.
                .onChange(of: viewModel.shownMessages.count) { before, _ in
                    if before == 0, takeUpReading(proxy) { return }
                    if let anchor = viewModel.consumePrependAnchor() ?? takeOlderAnchor() {
                        proxy.scrollTo(anchor, anchor: .top)
                    } else {
                        follow(proxy)
                    }
                }
                .onChange(of: reachedMessage) { _, reached in
                    guard let reached else { return }
                    proxy.scrollTo(reached, anchor: .top)
                    reachedMessage = nil
                }
                // Leaving a stretch of the past puts other messages on screen;
                // meeting the newest ones keeps its own.
                .onChange(of: topics.past?.messages.first?.id) { before, now in
                    guard let before, now == nil, let first = viewModel.shownMessages.first?.id, first > before else { return }
                    followsLatest = true
                    follow(proxy)
                }
                .onChange(of: viewModel.shownPending) { _, _ in follow(proxy) }
                // A message held for after the reply is the newest thing on
                // screen, so following the end (AC9) covers it too.
                .onChange(of: viewModel.shownQueued) { _, _ in follow(proxy) }
                .onAppear {
                    followsLatest = true
                    if !takeUpReading(proxy) { follow(proxy) }
                }
                .overlay(alignment: .bottomTrailing) {
                    if showsListEnd || topics.past != nil {
                        listEndButton(proxy).padding(DesignTokens.Spacing.lg)
                    }
                }
            }
        }
    }

    /// The top of the list: reading the conversation's past one page at a time.
    ///
    /// Fetching, failed (tap to try again) and "there is more" are three
    /// different things, and none of them takes the conversation off the screen
    /// — a read of the past that fails leaves exactly what was being read.
    private var isLoadingOlder: Bool {
        topics.past?.isLoadingOlder ?? (topics.topicID == 0 ? viewModel.isLoadingOlder : topics.page.isLoading)
    }
    private var olderError: ChatError? {
        if let past = topics.past { return past.olderError }
        return topics.topicID == 0 ? viewModel.olderError : topics.page.error
    }
    private var showsOlder: Bool {
        isLoadingOlder || olderError != nil
            || topics.past?.hasOlder ?? (topics.topicID == 0 ? viewModel.canLoadOlder : topics.page.hasOlder)
    }

    private func loadOlder() async {
        if topics.topicID == 0, topics.past == nil {
            await viewModel.loadOlder()
            return
        }
        let first = viewModel.shownMessages.first?.id
        let read = topics.past == nil ? await topics.loadOlder() : await topics.readPast(after: false)
        if read { olderAnchor = first }
    }

    private var shownCount: Int {
        viewModel.shownMessages.count + (viewModel.shownPending == nil ? 0 : 1) + (viewModel.shownQueued == nil ? 0 : 1)
    }

    private func takeOlderAnchor() -> Int64? {
        defer { olderAnchor = nil }
        return olderAnchor
    }

    /// Stands where the reading here was left, reading back to it when the first page does not hold it.
    private func takeUpReading(_ proxy: ScrollViewProxy) -> Bool {
        guard let anchor = topics.anchor, !viewModel.shownMessages.isEmpty else { return false }
        followsLatest = false
        if viewModel.shownMessages.contains(where: { $0.id == anchor }) {
            proxy.scrollTo(anchor, anchor: .top)
            return true
        }
        let place = topics.topicID
        Task {
            let reached = await viewModel.reach(anchor)
            // Somebody who moved on meanwhile, to another place or by scrolling, stays where they are.
            guard place == topics.topicID, topics.anchor == anchor, !followsLatest else { return }
            if reached == .found {
                reachedMessage = anchor
                return
            }
            // A position that could not be read stays written down for the next visit.
            if reached == .gone { topics.keepReading(at: nil) }
            followsLatest = true
            follow(proxy)
        }
        return true
    }

    @ViewBuilder
    private func pageHandle(
        _ name: String, _ label: String, isLoading: Bool, error: ChatError?, load: @escaping () async -> Void
    ) -> some View {
        HStack {
            Spacer()
            if isLoading {
                ProgressView()
                    .tint(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                    .accessibilityIdentifier("chat.\(name).loading")
            } else if let error {
                VStack(spacing: DesignTokens.Spacing.xs) {
                    Text(error.message)
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .foregroundStyle(DesignTokens.StatusColor.failure)
                        .accessibilityIdentifier("chat.\(name).error")
                    pageButton("다시 시도", identifier: "chat.\(name).retry", load: load)
                }
            } else {
                pageButton(label, identifier: "chat.\(name).more", load: load)
            }
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }

    private func pageButton(_ label: String, identifier: String, load: @escaping () async -> Void) -> some View {
        Button {
            Task { await load() }
        } label: {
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

    /// The way back to the newest message, over the list's bottom corner.
    /// Filled with the card colour rather than left transparent like the
    /// header's buttons: it sits on top of message bubbles, and an outline
    /// alone would read as part of whichever bubble is behind it
    /// (design-system components.md §3, `IconCircleButton.floating`). Taking it
    /// hands following back to the list, so a reply that is still arriving is
    /// followed again from here on.
    private func listEndButton(_ proxy: ScrollViewProxy) -> some View {
        Button {
            topics.leavePast()
            followsLatest = true
            proxy.scrollTo(Self.bottomAnchor, anchor: .bottom)
        } label: {
            Image(systemName: "arrow.down")
                .font(.system(size: 14, weight: .semibold))
                .frame(width: Self.headerButtonSize, height: Self.headerButtonSize)
                .background(Circle().fill(DesignTokens.Color.card(area)))
                .overlay(Circle().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
                .foregroundStyle(DesignTokens.Color.ink(area))
        }
        .buttonStyle(.plain)
        .accessibilityLabel("맨 아래로")
        .accessibilityIdentifier("chat.listend.button")
    }

    /// Keeps the end of a streaming reply in view — instantly, because a reply
    /// changes every poll and an animation restarts on each change instead of
    /// arriving. A drag hands the position over until a gesture settles back
    /// at the end.
    private func follow(_ proxy: ScrollViewProxy) {
        guard followsLatest else { return }
        proxy.scrollTo(Self.bottomAnchor, anchor: .bottom)
    }

    private static func isAtEnd(visibleMaxY: CGFloat, contentHeight: CGFloat) -> Bool {
        visibleMaxY >= contentHeight - followSlack
    }

    /// Web addresses become links the system opens in the browser.
    private func linked(_ text: String, color: Color) -> AttributedString {
        var attributed = AttributedString(text)
        for range in chatLinkRanges(in: text) {
            guard let url = URL(string: String(text[range])),
                  let lower = AttributedString.Index(range.lowerBound, within: attributed),
                  let upper = AttributedString.Index(range.upperBound, within: attributed) else { continue }
            attributed[lower..<upper].link = url
            attributed[lower..<upper].foregroundColor = color
            attributed[lower..<upper].underlineStyle = .single
        }
        return attributed
    }

    private func myBubble(_ text: String) -> some View {
        Text(linked(text, color: DesignTokens.Color.card(area)))
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
            .foregroundStyle(DesignTokens.Color.card(area))
            .textSelection(.enabled)
            .padding(.horizontal, DesignTokens.Spacing.lg)
            .padding(.vertical, 10)
            .background(
                UnevenRoundedRectangle(
                    topLeadingRadius: DesignTokens.Radius.bubble,
                    bottomLeadingRadius: DesignTokens.Radius.bubble,
                    bottomTrailingRadius: Self.tail,
                    topTrailingRadius: DesignTokens.Radius.bubble,
                    style: .continuous
                )
                .fill(DesignTokens.Color.ink(area))
            )
            .fixedSize(horizontal: false, vertical: true)
            .padding(.trailing, Self.bubbleInset)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityIdentifier("chat.message.mine")
    }

    /// One of the user's own messages: the words, the files it carried, or both.
    ///
    /// A message that carried nothing renders exactly as it did before files
    /// could be sent — the same single bubble, not a VStack holding one — so
    /// the common case keeps its layout.
    ///
    /// With files, the chips go *under* the bubble: they are what the message
    /// carried, and above the words they would read as something being
    /// composed. A message of files with no words has no bubble at all rather
    /// than an empty one, because an empty bubble is what this whole change
    /// exists to stop showing.
    @ViewBuilder
    private func myMessage(_ message: ChatMessage) -> some View {
        if message.attachments.isEmpty {
            myBubble(message.content)
        } else {
            VStack(alignment: .trailing, spacing: DesignTokens.Spacing.xs) {
                if !message.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    myBubble(message.content)
                }
                ForEach(Array(message.attachments.enumerated()), id: \.offset) { _, attachment in
                    sentAttachmentChip(attachment)
                }
            }
            .frame(maxWidth: .infinity, alignment: .trailing)
            .accessibilityIdentifier("chat.message.mine.sent")
        }
    }

    /// What one sent file was, under the message that carried it.
    ///
    /// It looks like the composer's chip and does none of its things: no
    /// remove, no tap. The photo itself is not here to show — the transfer
    /// copy is deleted a day after the send — so the chip says the name, the
    /// format and the size, which is what tells the sender which file this was.
    private func sentAttachmentChip(_ attachment: SentAttachment) -> some View {
        let label = "\(attachment.filename) · \(attachment.kind.uppercased()) · \(formatAttachmentSize(attachment.bytes))"
        return Text(label)
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
            .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.75))
            .padding(.horizontal, DesignTokens.Spacing.md)
            .padding(.vertical, DesignTokens.Spacing.xs)
            .background(Capsule().fill(DesignTokens.Color.card(area)))
            .overlay(Capsule().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
            .accessibilityLabel("보낸 첨부: \(label)")
            .accessibilityIdentifier("chat.message.attachment")
    }

    /// A message held for after the reply in progress (PRD-1 AC1, 2026-11-09
    /// 개정) — dimmer than a sent bubble, with a cancel button while it waits.
    private func queuedBubble(_ queued: ChatQueued) -> some View {
        VStack(alignment: .trailing, spacing: DesignTokens.Spacing.xs) {
            Text(queued.content)
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
                .foregroundStyle(DesignTokens.Color.card(area))
                .textSelection(.enabled)
                .padding(.horizontal, DesignTokens.Spacing.lg)
                .padding(.vertical, 10)
                .background(
                    UnevenRoundedRectangle(
                        topLeadingRadius: DesignTokens.Radius.bubble,
                        bottomLeadingRadius: DesignTokens.Radius.bubble,
                        bottomTrailingRadius: Self.tail,
                        topTrailingRadius: DesignTokens.Radius.bubble,
                        style: .continuous
                    )
                    .fill(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                )
                .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: DesignTokens.Spacing.xs) {
                Text(queued.isUnconfirmed ? "접수 확인 안 됨" : queued.isRefused ? "보내지 못함" : "대기 중")
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                    .foregroundStyle(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                if queued.isUnconfirmed || queued.isRefused {
                    ChatTopicChip("다시 확인", "chat.queued.recheck") { Task { await viewModel.recheckQueued() } }
                }
                Button {
                    Task { await viewModel.cancelQueued() }
                } label: {
                    Text("취소")
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.75))
                        .padding(.horizontal, DesignTokens.Spacing.md)
                        .padding(.vertical, DesignTokens.Spacing.xs)
                        .background(Capsule().fill(DesignTokens.Color.card(area)))
                        .overlay(Capsule().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("chat.queued.cancel")
            }
        }
        .padding(.leading, Self.bubbleInset)
        .frame(maxWidth: .infinity, alignment: .trailing)
        .accessibilityIdentifier("chat.message.queued")
    }

    private func aiBubble(_ text: String, pending: Bool) -> some View {
        let shape = UnevenRoundedRectangle(
            topLeadingRadius: DesignTokens.Radius.bubble,
            bottomLeadingRadius: Self.tail,
            bottomTrailingRadius: DesignTokens.Radius.bubble,
            topTrailingRadius: DesignTokens.Radius.bubble,
            style: .continuous
        )
        return HStack(alignment: .bottom, spacing: DesignTokens.Spacing.sm) {
            Text("PA")
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.caption2xs, weight: .bold))
                .foregroundStyle(DesignTokens.Color.accent(area))
                .frame(width: Self.avatarSize, height: Self.avatarSize)
                .background(Circle().fill(DesignTokens.Color.accent(area).opacity(0.15)))
                .padding(.bottom, DesignTokens.Spacing.xs)
            VStack(alignment: .leading, spacing: DesignTokens.Spacing.sm) {
                let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmed.isEmpty {
                    Text(linked(trimmed, color: DesignTokens.Color.accent(area)))
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
                        .foregroundStyle(DesignTokens.Color.ink(area))
                        .textSelection(.enabled)
                }
                if pending {
                    HStack(spacing: DesignTokens.Spacing.xs) {
                        Text("입력 중")
                            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodySm))
                            .italic()
                            .foregroundStyle(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                        ForEach(0..<3, id: \.self) { _ in
                            Circle()
                                .fill(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                                .frame(width: 6, height: 6)
                        }
                    }
                } else {
                    Rectangle().fill(DesignTokens.Color.rule(area)).frame(height: 1)
                    Button {
                        UIPasteboard.general.string = text
                    } label: {
                        Text("복사")
                            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                            .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.75))
                            .padding(.horizontal, DesignTokens.Spacing.md)
                            .padding(.vertical, DesignTokens.Spacing.xs)
                            .background(Capsule().fill(DesignTokens.Color.card(area)))
                            .overlay(Capsule().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("chat.message.copy")
                }
            }
            .padding(.horizontal, DesignTokens.Spacing.lg)
            .padding(.vertical, DesignTokens.Spacing.md)
            .background(shape.fill(DesignTokens.Color.card(area)))
            .overlay(shape.stroke(DesignTokens.Color.rule(area), lineWidth: 1))
            .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.trailing, Self.bubbleInset)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityIdentifier(pending ? "chat.message.pending" : "chat.message.ai")
    }

    /// The three ways to attach a photo (PRD-AI채팅 AC1).
    ///
    /// The photo library and the file importer need no permission at all —
    /// `PhotosPicker` and `fileImporter` hand back what the person chose
    /// without the app asking for access to everything. Only the camera needs
    /// one, and it is asked for at the moment it is used.
    private var attachMenu: some View {
        ChatAttachMenu(
            isBusy: viewModel.isAttaching,
            identifier: "chat.composer.attach",
            onRefused: viewModel.reportAttachmentRefusal
        ) { name, data in
            await viewModel.attach(filename: name, bytes: data)
        }
    }

    /// One attached photo as the composer shows it before sending: the name,
    /// its format and size, and a tap to take it off the message.
    ///
    /// No thumbnail: the bytes are on the server by now, and reading them back
    /// to draw a preview would be a second trip for a picture the person just
    /// chose.
    private func attachmentChip(_ attachment: ChatAttachment) -> some View {
        Button {
            Task { await viewModel.removeAttachment(id: attachment.id) }
        } label: {
            HStack(spacing: DesignTokens.Spacing.xs) {
                Text(attachment.isGone
                    ? "\(attachment.filename) · 기한이 지나 다시 골라 주세요"
                    : "\(attachment.filename) · \(attachment.kind.uppercased()) · \(formatAttachmentSize(attachment.bytes))")
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                    .foregroundStyle(attachment.isGone ? DesignTokens.StatusColor.failure : DesignTokens.Color.ink(area).opacity(0.75))
                Text("×")
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm, weight: .bold))
                    .foregroundStyle(DesignTokens.Color.ink(area))
            }
            .padding(.horizontal, DesignTokens.Spacing.md)
            .padding(.vertical, DesignTokens.Spacing.xs)
            .background(Capsule().fill(DesignTokens.Color.card(area)))
            .overlay(Capsule().stroke(DesignTokens.Color.rule(area), lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityLabel((attachment.isGone ? "기한이 지난 첨부 제거: " : "첨부 제거: ") + attachment.filename)
        .accessibilityIdentifier("chat.composer.attachment.\(attachment.id)")
    }

    private var composerHint: String {
        if topics.composes == .note { return "메모로 남겨요 — 시작하기 전까지 AI에게 전달하지 않아요" }
        if topics.composes == .nothing { return "마무리한 주제예요 — 이어서 말하려면 다시 시작해 주세요" }
        if let queued = viewModel.queued, queued.isUnconfirmed || queued.isRefused {
            return "보냈는지 확인이 필요한 메시지가 있어요 — 다시 확인하거나 취소해 주세요"
        }
        if viewModel.queued != nil {
            return "대기 중인 메시지가 있어요 — 답이 끝나면 보낼게요"
        }
        if viewModel.isReplying {
            return "답을 쓰는 중이에요 — 보내면 끝난 뒤 바로 전달돼요"
        }
        return "ChatGPT 계정의 Codex가 답해요"
    }

    private var canCompose: Bool {
        switch topics.composes {
        case .message: return viewModel.canSend
        case .note: return !viewModel.isAttaching && !topics.isActing && !viewModel.hasGoneAttachments
        case .nothing: return false
        }
    }

    private func sendHere() {
        guard canCompose else { return }
        Task {
            if topics.composes == .note { await topics.addNote() } else { await viewModel.sendDraft() }
        }
    }

    /// Tapping sends where the person is. Holding offers the other ways, each for this one time.
    @ViewBuilder
    private func sendButton(canSend: Bool, hasWords: Bool) -> some View {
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

    private var sendLabel: some View {
        Group {
            if viewModel.isSending {
                ProgressView().tint(DesignTokens.Color.card(area))
            } else {
                Image(systemName: "arrow.up")
                    .font(.system(size: 16, weight: .bold))
            }
        }
        .frame(width: Self.sendSize, height: Self.sendSize)
        .background(Circle().fill(DesignTokens.Color.accent(area)))
        .foregroundStyle(DesignTokens.Color.card(area))
    }

    private var composer: some View {
        // Words, photos, or both — a photo on its own is a message too.
        let hasWords = viewModel.hasSomethingToSend(viewModel.draft.text)
        let canSend = hasWords && canCompose
        return VStack(spacing: DesignTokens.Spacing.xs) {
            // What is attached, before it is sent: each chip says the name, the
            // format and the size, and removes that one photo on tap.
            if !viewModel.attachments.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: DesignTokens.Spacing.xs) {
                        ForEach(viewModel.attachments) { attachment in
                            attachmentChip(attachment)
                        }
                    }
                }
                .accessibilityIdentifier("chat.composer.attachments")
            }
            if let attachmentError = viewModel.attachmentError {
                HStack(spacing: DesignTokens.Spacing.xs) {
                    Text(attachmentError.message)
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .foregroundStyle(DesignTokens.StatusColor.failure)
                    Spacer(minLength: 0)
                    Button("닫기") { viewModel.dismissAttachmentError() }
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .buttonStyle(.plain)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityIdentifier("chat.composer.attachment.error")
            }
            if topics.isOffered {
                HStack {
                    ChatTopicChip("주제＋", "chat.composer.topic") { topics.openRegister() }
                    Spacer(minLength: 0)
                }
            }
            HStack(alignment: .bottom, spacing: DesignTokens.Spacing.sm) {
                attachMenu
                TextField(topics.composes == .note ? "메모를 입력하세요" : "메시지를 입력하세요", text: $viewModel.draft.text, axis: .vertical)
                    .textInputAutocapitalization(.sentences)
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
                    .lineLimit(1...6)
                    .padding(.horizontal, DesignTokens.Spacing.lg)
                    .padding(.vertical, 10)
                    .background(
                        RoundedRectangle(cornerRadius: DesignTokens.Radius.cardLarge, style: .continuous)
                            .fill(DesignTokens.Color.card(area))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: DesignTokens.Radius.cardLarge, style: .continuous)
                            .stroke(DesignTokens.Color.rule(area), lineWidth: 1)
                    )
                    .accessibilityIdentifier("chat.composer.field")
                sendButton(canSend: canSend, hasWords: hasWords)
            }
            Text(composerHint)
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.caption2xs))
                .foregroundStyle(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                .accessibilityIdentifier("chat.composer.hint")
        }
        .padding(.horizontal, DesignTokens.Spacing.lg)
        .padding(.vertical, DesignTokens.Spacing.sm)
        .background(DesignTokens.Color.surface(area))
    }
}

/// The three ways to pick a file, for the composer and for a topic being registered.
private struct ChatAttachMenu: View {
    let isBusy: Bool
    let identifier: String
    let onRefused: (ChatAttachmentError) -> Void
    let onAttach: (String, Data?) async -> Void
    @State private var showCamera = false
    @State private var showPhotos = false
    @State private var showFiles = false
    @State private var pickedPhoto: PhotosPickerItem?

    private let area: DesignTokens.Area = .aiChat
    private static let size: CGFloat = 44

    var body: some View {
        Menu {
            Button("카메라") { showCamera = true }
            Button("갤러리") { showPhotos = true }
            Button("파일") { showFiles = true }
        } label: {
            Text("＋")
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
                .foregroundStyle(DesignTokens.Color.ink(area))
                .frame(width: Self.size, height: Self.size)
                .background(Circle().fill(DesignTokens.Color.card(area)))
        }
        .disabled(isBusy)
        .accessibilityIdentifier(identifier)
        .photosPicker(isPresented: $showPhotos, selection: $pickedPhoto, matching: .images)
        .onChange(of: pickedPhoto) { _, item in
            guard let item else { return }
            Task {
                // A cancelled pick never sets this, so reaching here means
                // something was chosen; nil bytes mean it could not be read.
                let data = try? await item.loadTransferable(type: Data.self)
                await onAttach(item.itemIdentifier ?? "photo.jpg", data)
                pickedPhoto = nil
            }
        }
        .fileImporter(
            isPresented: $showFiles,
            // The photos and documents a chat message can carry. `.plainText`
            // and `.text` cover .txt, .md, .csv, .json and source, because what
            // makes a file sendable is that its bytes are text — the server
            // reads the bytes, not the name, and refuses anything these filters
            // let through that is not actually readable.
            allowedContentTypes: [.jpeg, .png, .pdf, .plainText, .text, .commaSeparatedText, .json],
            allowsMultipleSelection: false
        ) { result in
            // .failure here includes the person tapping Cancel, which says
            // nothing — only a real read problem is reported.
            guard case .success(let urls) = result, let url = urls.first else { return }
            Task { await attachFromFile(url) }
        }
        .fullScreenCover(isPresented: $showCamera) {
            ChatCameraPicker { data in
                Task {
                    if let data {
                        await onAttach("photo.jpg", data)
                    }
                    // data nil is a cancelled capture, which says nothing.
                }
            } onDenied: {
                onRefused(.cameraDenied)
            }
        }
    }

    /// Reads a file the importer handed back, inside its security scope.
    private func attachFromFile(_ url: URL) async {
        let scoped = url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        let data = try? Data(contentsOf: url, options: .mappedIfSafe)
        await onAttach(url.lastPathComponent, data)
    }
}
