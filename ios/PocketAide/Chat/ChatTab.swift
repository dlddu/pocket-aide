import DesignSystem
import PhotosUI
import PocketAideAPI
import SwiftUI
import UniformTypeIdentifiers

// docs/mockups/screen-chat-text.html — header, bubbles, composer. The header's
// actions sync the conversation on demand, refresh plugin skills (one
// conversation, no "new chat") and archive or delete the session answering it,
// and the composer's round button sends (voice mode is not built yet).
struct ChatTab: View {
    @EnvironmentObject private var auth: AppAuthCoordinator
    @Environment(\.scenePhase) private var scenePhase
    // Held by the root rather than by this view, because the unsent draft it
    // carries has to outlive leaving the tab (PRD-AI채팅.AC14).
    @ObservedObject var viewModel: ChatViewModel
    // The three pick paths' presentation, and the photo-library selection the
    // picker writes back. These stay here, unlike the draft: they are the
    // sheet's state, and a half-open picker is not something to carry across
    // tabs. The photos themselves are on the view model, so they do outlive it.
    @State private var showCamera = false
    @State private var showPhotos = false
    @State private var showFiles = false
    @State private var pickedPhoto: PhotosPickerItem?
    @State private var followsLatest = true
    // The session the confirmation was drawn for. Held rather than read again
    // when the person confirms: drawing the confirmation and tapping it are two
    // steps, and if another session took over the conversation in between the
    // server must refuse rather than archive the one that took over (AC15).
    @State private var archiveTarget: String?
    @State private var deleteTarget: String?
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

    var body: some View {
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
                    deleteSessionButton
                }
            }
            Rectangle().fill(DesignTokens.Color.rule(area)).frame(height: 1)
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
            if let deleteError = viewModel.deleteSessionError {
                banner(deleteError.message, color: DesignTokens.StatusColor.failure, identifier: "chat.session.delete.error")
                    .onTapGesture { viewModel.deleteSessionError = nil }
            }
            messageList
            composer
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
        // Says what goes for good and that the conversation does not (AC17).
        .confirmationDialog(
            "이 대화를 맡은 세션을 삭제할까요?",
            isPresented: Binding(get: { deleteTarget != nil }, set: { if !$0 { deleteTarget = nil } }),
            titleVisibility: .visible
        ) {
            Button("삭제", role: .destructive) {
                guard let target = deleteTarget else { return }
                deleteTarget = nil
                Task { await viewModel.deleteSession(sessionID: target) }
            }
            .accessibilityIdentifier("chat.session.delete.confirm")
            Button("취소", role: .cancel) { deleteTarget = nil }
                .accessibilityIdentifier("chat.session.delete.cancel")
        } message: {
            Text("세션과 그 안의 작업 목록·모니터·파일이 사라지고 되돌릴 수 없어요. 저장된 대화와 기다리는 메시지는 그대로 남아요. 다음 메시지나 기다리던 메시지는 새 세션이 받고, 새 세션은 이전 맥락을 모르고 시작해요.")
        }
        .task(id: scenePhase) {
            viewModel.replaceAPI(auth.api)
            guard scenePhase == .active else { return }
            await viewModel.pollWhileVisible()
        }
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

    private var deleteSessionButton: some View {
        headerIconButton(
            systemImage: "trash",
            isLoading: viewModel.isDeletingSession,
            enabled: viewModel.canDeleteSession,
            accessibilityLabel: "이 대화를 맡은 세션 삭제",
            accessibilityIdentifier: "chat.session.delete.button"
        ) {
            let session = viewModel.sessionID
            guard !session.isEmpty else { return }
            deleteTarget = session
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
        if viewModel.hasLoaded && viewModel.messages.isEmpty && !viewModel.isReplying {
            Text("무엇이든 물어보세요. 첫 메시지를 보내면 ChatGPT 로그인 안내가 이 대화에 나와요.")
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
                        if viewModel.canLoadOlder || viewModel.isLoadingOlder || viewModel.olderError != nil {
                            olderPage
                        }
                        ForEach(viewModel.messages) { message in
                            Group {
                                if message.isMine {
                                    myMessage(message)
                                } else {
                                    aiBubble(message.content, pending: false)
                                }
                            }
                            // Each bubble is addressable by its message, so a
                            // prepended page can put the one being read back
                            // where it was (AC1 2026-11-28 개정 · AC9 「앞선
                            // 메시지도 제자리에 있다」).
                            .id(message.id)
                        }
                        if let pending = viewModel.pending {
                            aiBubble(pending.content, pending: true)
                        }
                        if let queued = viewModel.queued {
                            queuedBubble(queued.content)
                        }
                        Color.clear.frame(height: 1).id(Self.bottomAnchor)
                    }
                    .padding(.horizontal, DesignTokens.Spacing.xl)
                    .padding(.vertical, DesignTokens.Spacing.lg)
                }
                .onScrollPhaseChange { _, phase, context in
                    if phase == .idle {
                        guard !followsLatest else { return }
                        followsLatest = Self.isAtEnd(
                            visibleMaxY: context.geometry.visibleRect.maxY,
                            contentHeight: context.geometry.contentSize.height
                        )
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
                .onChange(of: viewModel.messages.count) { _, _ in
                    if let anchor = viewModel.consumePrependAnchor() {
                        proxy.scrollTo(anchor, anchor: .top)
                    } else {
                        follow(proxy)
                    }
                }
                .onChange(of: viewModel.pending) { _, _ in follow(proxy) }
                // A message held for after the reply is the newest thing on
                // screen, so following the end (AC9) covers it too.
                .onChange(of: viewModel.queued) { _, _ in follow(proxy) }
                .onAppear { follow(proxy) }
                .overlay(alignment: .bottomTrailing) {
                    if showsListEnd {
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
    @ViewBuilder
    private var olderPage: some View {
        HStack {
            Spacer()
            if viewModel.isLoadingOlder {
                ProgressView()
                    .tint(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
                    .accessibilityIdentifier("chat.older.loading")
            } else if let failure = viewModel.olderError {
                VStack(spacing: DesignTokens.Spacing.xs) {
                    Text(failure.message)
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .foregroundStyle(DesignTokens.StatusColor.failure)
                        .accessibilityIdentifier("chat.older.error")
                    olderPageButton("다시 시도", identifier: "chat.older.retry")
                }
            } else {
                olderPageButton("이전 대화 더 보기", identifier: "chat.older.more")
            }
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }

    private func olderPageButton(_ label: String, identifier: String) -> some View {
        Button {
            Task { await viewModel.loadOlder() }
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
    private func queuedBubble(_ text: String) -> some View {
        VStack(alignment: .trailing, spacing: DesignTokens.Spacing.xs) {
            Text(text)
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
                Text("대기 중")
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                    .foregroundStyle(DesignTokens.Color.ink(area).opacity(Self.mutedOpacity))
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
        Menu {
            Button("카메라") { showCamera = true }
            Button("갤러리") { showPhotos = true }
            Button("파일") { showFiles = true }
        } label: {
            Text("＋")
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.bodyLg))
                .foregroundStyle(DesignTokens.Color.ink(area))
                .frame(width: Self.sendSize, height: Self.sendSize)
                .background(Circle().fill(DesignTokens.Color.card(area)))
        }
        .disabled(viewModel.isAttaching)
        .accessibilityIdentifier("chat.composer.attach")
        .photosPicker(isPresented: $showPhotos, selection: $pickedPhoto, matching: .images)
        .onChange(of: pickedPhoto) { _, item in
            guard let item else { return }
            Task {
                // A cancelled pick never sets this, so reaching here means
                // something was chosen; nil bytes mean it could not be read.
                let data = try? await item.loadTransferable(type: Data.self)
                await viewModel.attach(filename: item.itemIdentifier ?? "photo.jpg", bytes: data)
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
                        await viewModel.attach(filename: "photo.jpg", bytes: data)
                    }
                    // data nil is a cancelled capture, which says nothing.
                }
            } onDenied: {
                viewModel.reportAttachmentRefusal(.cameraDenied)
            }
        }
    }

    /// Reads a file the importer handed back, inside its security scope.
    private func attachFromFile(_ url: URL) async {
        let scoped = url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        let data = try? Data(contentsOf: url, options: .mappedIfSafe)
        await viewModel.attach(filename: url.lastPathComponent, bytes: data)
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
                Text("\(attachment.filename) · \(attachment.kind.uppercased()) · \(formatAttachmentSize(attachment.bytes))")
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                    .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.75))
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
        .accessibilityLabel("첨부 제거: \(attachment.filename)")
        .accessibilityIdentifier("chat.composer.attachment.\(attachment.id)")
    }

    private var composerHint: String {
        if viewModel.queued != nil {
            return "대기 중인 메시지가 있어요 — 답이 끝나면 보낼게요"
        }
        if viewModel.isReplying {
            return "답을 쓰는 중이에요 — 보내면 끝난 뒤 바로 전달돼요"
        }
        return "ChatGPT 계정의 Codex가 답해요"
    }

    private var composer: some View {
        // Words, photos, or both — a photo on its own is a message too.
        let canSend = viewModel.canSend && viewModel.hasSomethingToSend(viewModel.draft.text)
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
            HStack(alignment: .bottom, spacing: DesignTokens.Spacing.sm) {
                attachMenu
                TextField("메시지를 입력하세요", text: $viewModel.draft.text, axis: .vertical)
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
                Button {
                    Task { await viewModel.sendDraft() }
                } label: {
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
                .buttonStyle(.plain)
                .disabled(!canSend)
                .opacity(canSend ? 1 : 0.4)
                .accessibilityLabel("보내기")
                .accessibilityIdentifier("chat.composer.send")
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
