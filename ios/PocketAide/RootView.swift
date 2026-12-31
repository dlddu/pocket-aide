import DesignSystem
import SwiftUI
import UIKit

enum RootTab: Hashable {
    case chat, scratchpad, personal, work, routines, affirmations, prMonitor, approval, commitStatus, sessions, notifications
}

struct RootView: View {
    @EnvironmentObject private var auth: AppAuthCoordinator
    @Binding var selectedTab: RootTab
    @Binding var highlightedEventID: Int64?
    @Binding var openedApprovalID: String?
    @Binding var openedCommitStatusID: String?
    @Binding var notificationsReloadToken: Int
    @Binding var openedNotificationID: Int64?
    @StateObject private var scratchpad: ScratchpadViewModel
    @StateObject private var approvals: ApprovalsViewModel
    @StateObject private var commitStatuses: CommitStatusRequestsViewModel
    // The chat tab's own model is held here for the same reason as these: a
    // tab's view can go away, and the message being written must not go with
    // it (PRD-AI채팅.AC14). It stays idle until the tab appears — the tab's own
    // task is what hands it the API client and starts the polling.
    @StateObject private var chat: ChatViewModel

    private static let approvalBadgeAppearance: Void = {
        let badge = UIColor { traits in
            var environment = EnvironmentValues()
            environment.colorScheme = traits.userInterfaceStyle == .dark ? .dark : .light
            return UIColor(cgColor: DesignTokens.Color.accent(.prMonitor).resolve(in: environment).cgColor)
        }
        let appearance = UITabBarAppearance()
        for layout in [appearance.stackedLayoutAppearance, appearance.inlineLayoutAppearance, appearance.compactInlineLayoutAppearance] {
            layout.normal.badgeBackgroundColor = badge
            layout.selected.badgeBackgroundColor = badge
        }
        UITabBar.appearance().standardAppearance = appearance
    }()

    init(
        selectedTab: Binding<RootTab>,
        highlightedEventID: Binding<Int64?> = .constant(nil),
        openedApprovalID: Binding<String?> = .constant(nil),
        openedCommitStatusID: Binding<String?> = .constant(nil),
        notificationsReloadToken: Binding<Int> = .constant(0),
        openedNotificationID: Binding<Int64?> = .constant(nil)
    ) {
        _ = Self.approvalBadgeAppearance
        _selectedTab = selectedTab
        _highlightedEventID = highlightedEventID
        _openedApprovalID = openedApprovalID
        _openedCommitStatusID = openedCommitStatusID
        _notificationsReloadToken = notificationsReloadToken
        _openedNotificationID = openedNotificationID
        _scratchpad = StateObject(wrappedValue: ScratchpadViewModel(api: nil))
        _approvals = StateObject(wrappedValue: ApprovalsViewModel(api: nil))
        _commitStatuses = StateObject(wrappedValue: CommitStatusRequestsViewModel(api: nil))
        _chat = StateObject(wrappedValue: ChatViewModel(api: nil))
    }

    var body: some View {
        Group {
            if auth.signedIn {
                signedInContent
            } else {
                LoginView()
            }
        }
    }

    private var signedInContent: some View {
        VStack(spacing: 0) {
            if auth.pushAuthorizationDenied {
                pushDeniedBanner
            }
            signedInTabs
        }
        .overlay {
            if let suggestion = auth.deviceNamePrompt {
                DeviceNameSheet(initial: suggestion, onSave: auth.saveDeviceName, onSkip: auth.skipDeviceName)
            }
        }
    }

    private var pushDeniedBanner: some View {
        Button {
            if let url = URL(string: UIApplication.openSettingsURLString) {
                UIApplication.shared.open(url)
            }
        } label: {
            HStack(spacing: DesignTokens.Spacing.sm) {
                Image(systemName: "bell.slash.fill")
                Text("알림 권한이 꺼져 있어 PR 푸시가 도착하지 않습니다. 설정에서 켜기")
                    .font(.system(size: DesignTokens.Typography.captionXs))
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, DesignTokens.Spacing.md)
            .padding(.vertical, DesignTokens.Spacing.sm)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(DesignTokens.Color.accent(.work).opacity(0.18))
            .foregroundStyle(DesignTokens.Color.ink(.work))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("PushDeniedBanner")
    }

    private var activeTint: Color {
        switch selectedTab {
        case .prMonitor, .approval, .commitStatus, .sessions, .notifications: return DesignTokens.Color.accent(.prMonitor)
        case .affirmations: return DesignTokens.Color.accent(.affirmations)
        case .personal: return DesignTokens.Color.accent(.personal)
        case .work: return DesignTokens.Color.accent(.work)
        case .routines: return DesignTokens.Color.accent(.routines)
        case .chat: return DesignTokens.Color.accent(.aiChat)
        case .scratchpad: return DesignTokens.Color.accent(.scratchpad)
        }
    }

    private var signedInTabs: some View {
        // 탭 선언 순서가 곧 하단 노출 순서다 — 앞 4개 + 「더 보기」만 탭 바에 서고 나머지는 「더 보기」 목록으로 간다.
        // tokens.md §7 「하단 노출 개정 (알림 기록 넷째 칸, 2026-12-17)」.
        TabView(selection: $selectedTab) {
            Tab("채팅", systemImage: "bubble.left.and.bubble.right", value: RootTab.chat) {
                ChatTab(viewModel: chat)
            }
            Tab("승인", systemImage: "checkmark.shield", value: RootTab.approval) {
                ApprovalsView(viewModel: approvals, openedApprovalID: $openedApprovalID)
            }
            .badge(approvals.pendingCount)
            Tab("세션", systemImage: "terminal", value: RootTab.sessions) {
                SessionsView()
            }
            Tab("알림 기록", systemImage: "bell", value: RootTab.notifications) {
                ExternalNotificationsView(reloadToken: notificationsReloadToken, openedNotificationID: $openedNotificationID)
            }
            Tab("다짐", systemImage: "heart.fill", value: RootTab.affirmations) {
                AffirmationsView()
            }
            Tab("PR 모니터", systemImage: "checkmark.seal", value: RootTab.prMonitor) {
                PRMonitorView(highlightedEventID: $highlightedEventID)
            }
            Tab("임시공간", systemImage: "doc.text", value: RootTab.scratchpad) {
                ScratchpadTab(viewModel: scratchpad)
            }
            .badge(scratchpad.unclassifiedCount)
            Group {
                Tab("개인", systemImage: "person", value: RootTab.personal) {
                    PersonalTab()
                }
                Tab("회사", systemImage: "briefcase", value: RootTab.work) {
                    WorkTab()
                }
                Tab("루틴", systemImage: "arrow.triangle.2.circlepath", value: RootTab.routines) {
                    RoutinesTab()
                }
                Tab("커밋 상태", systemImage: "arrow.triangle.branch", value: RootTab.commitStatus) {
                    CommitStatusRequestsView(viewModel: commitStatuses, openedRequestID: $openedCommitStatusID)
                }
                .badge(commitStatuses.pendingCount)
            }
        }
        .tint(activeTint)
        .task {
            if scratchpad.api == nil, let api = auth.api {
                scratchpad.replaceAPI(api)
            }
            await scratchpad.load()
            if approvals.api == nil, let api = auth.api {
                approvals.replaceAPI(api)
            }
            await approvals.load()
            if commitStatuses.api == nil, let api = auth.api {
                commitStatuses.replaceAPI(api)
            }
            await commitStatuses.load()
        }
    }
}
