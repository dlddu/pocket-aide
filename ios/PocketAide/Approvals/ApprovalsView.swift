import DesignSystem
import PocketAideAPI
import SwiftUI

struct ApprovalsView: View {
    @EnvironmentObject private var auth: AppAuthCoordinator
    @Environment(\.scenePhase) private var scenePhase
    @ObservedObject var viewModel: ApprovalsViewModel
    @ObservedObject var commitStatuses: CommitStatusRequestsViewModel
    @Binding var openedApprovalID: String?
    @Binding var openedCommitStatusID: String?
    @State private var path: [ApprovalRoute] = []

    private static let area: DesignTokens.Area = .prMonitor

    var body: some View {
        NavigationStack(path: $path) {
            ZStack {
                DesignTokens.Color.surface(Self.area).ignoresSafeArea()
                VStack(spacing: 0) {
                    header
                    list
                }
            }
            .navigationTitle("승인")
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(for: ApprovalRoute.self, destination: destination)
        }
        .onChange(of: path) { _, newPath in
            if newPath.isEmpty {
                Task { await loadAll() }
            } else if newPath.last == .history {
                Task { await commitStatuses.load() }
            }
        }
        .task {
            if viewModel.api == nil, let api = auth.api {
                viewModel.replaceAPI(api)
            }
            if commitStatuses.api == nil, let api = auth.api {
                commitStatuses.replaceAPI(api)
            }
            await loadAll()
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active {
                Task { await loadAll() }
            }
        }
        .modifier(ApprovalDeepLinkOpener(openedApprovalID: $openedApprovalID, openedCommitStatusID: $openedCommitStatusID, path: $path, api: viewModel.api ?? auth.api))
    }

    @ViewBuilder
    private func destination(_ route: ApprovalRoute) -> some View {
        let api = viewModel.api ?? auth.api
        switch route {
        case .approval(let item):
            ApprovalDetailView(item: item, api: api).id(item.id)
        case .commitStatus(let item):
            CommitStatusDetailView(item: item, api: api).id(item.id)
        case .settings:
            ApprovalKeysView(api: api)
        case .history:
            ApprovalHistoryView(api: api, commitStatuses: commitStatuses) { path.append(.commitStatus($0)) }
        }
    }

    private func loadAll() async {
        await viewModel.load()
        await commitStatuses.load()
    }

    private var isEmpty: Bool { viewModel.items.isEmpty && commitStatuses.items.isEmpty }

    private var header: some View {
        HStack(alignment: .bottom) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(DesignTokens.Color.accent(Self.area))
                        .frame(width: 8, height: 8)
                    Text("APPROVAL · GATE")
                        .font(.system(size: DesignTokens.Typography.captionXs, weight: .bold, design: .monospaced))
                        .tracking(2.4)
                        .foregroundStyle(DesignTokens.Color.accent(Self.area))
                }
                Text("승인")
                    .font(DesignTokens.Typography.font(size: 26, weight: .bold))
                    .foregroundStyle(DesignTokens.Color.ink(Self.area))
                    .accessibilityIdentifier("approvals.title")
                ApprovalAutoResponseHeader(mode: viewModel.autoResponse, area: Self.area)
            }
            Spacer()
            VStack(spacing: 2) {
                Text("\(viewModel.pendingCount + commitStatuses.pendingCount)")
                    .font(.system(size: 15, weight: .bold, design: .monospaced))
                    .accessibilityIdentifier("approvals.pending.count")
                Text("대기")
                    .font(.system(size: 8, weight: .bold, design: .monospaced))
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 10)
            .padding(.vertical, DesignTokens.Spacing.xs)
            .background(DesignTokens.Color.accent(Self.area))
            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            Button {
                path.append(.history)
            } label: {
                Image(systemName: "clock")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(DesignTokens.Color.ink(Self.area))
                    .frame(width: 36, height: 36)
                    .background(DesignTokens.Color.card(Self.area))
                    .overlay(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .stroke(DesignTokens.Color.rule(Self.area), lineWidth: 1)
                    )
            }
            .buttonStyle(.plain)
            .accessibilityLabel("처리 이력")
            .accessibilityIdentifier("approvals.history.button")
            Button {
                path.append(.settings)
            } label: {
                Image(systemName: "gearshape")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(DesignTokens.Color.ink(Self.area))
                    .frame(width: 36, height: 36)
                    .background(DesignTokens.Color.card(Self.area))
                    .overlay(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .stroke(DesignTokens.Color.rule(Self.area), lineWidth: 1)
                    )
            }
            .buttonStyle(.plain)
            .accessibilityLabel("승인 게이트 설정")
            .accessibilityIdentifier("approvals.settings.button")
        }
        .padding(.horizontal, DesignTokens.Spacing.xl)
        .padding(.top, DesignTokens.Spacing.md)
        .padding(.bottom, DesignTokens.Spacing.md)
    }

    private var list: some View {
        List {
            if let message = viewModel.errorMessage {
                ApprovalErrorBanner(title: "승인 요청을 불러오지 못했습니다", message: message, idPrefix: "approvals", area: Self.area) { await viewModel.load() }
            }
            if let message = commitStatuses.errorMessage {
                ApprovalErrorBanner(title: "커밋 상태 요청을 불러오지 못했습니다", message: message, idPrefix: "commitStatus", area: Self.area) { await commitStatuses.load() }
            }
            if let title = viewModel.autoResponse.bannerTitle {
                ApprovalAutoResponseBanner(title: title, notice: viewModel.autoResponse.outcomeNotice, area: Self.area) {
                    Task {
                        await viewModel.turnOffAutoResponse()
                        await viewModel.load()
                    }
                }
            }
            if isEmpty {
                emptyState
            }
            if !viewModel.items.isEmpty {
                ApprovalSectionHeader(title: ApprovalFormatting.pendingHeader(viewModel.pendingCount), idPrefix: "approvals", area: Self.area)
                ForEach(viewModel.items) { item in
                    row(for: item)
                }
            }
            if !commitStatuses.items.isEmpty {
                ApprovalSectionHeader(title: CommitStatusFormatting.pendingHeader(commitStatuses.pendingCount), idPrefix: "commitStatus", area: Self.area)
                ForEach(commitStatuses.items) { item in
                    CommitStatusRow(item: item, area: Self.area) { path.append(.commitStatus(item)) }
                }
            }
        }
        .listStyle(.plain)
        .scrollContentBackground(.hidden)
        .refreshable { await loadAll() }
        .overlay(alignment: .top) {
            if (viewModel.isLoading || commitStatuses.isLoading) && !isEmpty {
                ProgressView()
                    .padding(.top, DesignTokens.Spacing.xs)
                    .accessibilityIdentifier("approvals.loading")
            }
        }
    }

    private var emptyState: some View {
        ApprovalEmptyState(
            isLoading: viewModel.isLoading || commitStatuses.isLoading
                || (!viewModel.hasLoaded && viewModel.errorMessage == nil)
                || (!commitStatuses.hasLoaded && commitStatuses.errorMessage == nil),
            showsMessage: viewModel.errorMessage == nil && commitStatuses.errorMessage == nil,
            mode: viewModel.autoResponse,
            area: Self.area
        )
    }

    private func row(for item: ApprovalRequest) -> some View {
        Button {
            path.append(.approval(item))
        } label: {
            if item.expiresAt == nil {
                card(for: item, now: Date())
            } else {
                TimelineView(.periodic(from: .now, by: 1)) { context in
                    card(for: item, now: context.date)
                }
            }
        }
        .buttonStyle(.plain)
        .listRowSeparator(.hidden)
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets(top: 5, leading: DesignTokens.Spacing.xl, bottom: 5, trailing: DesignTokens.Spacing.xl))
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("approvals.row.\(item.externalId)")
    }

    private func card(for item: ApprovalRequest, now: Date) -> ApprovalRowCard {
        ApprovalRowCard(
            item: item,
            remaining: ApprovalFormatting.remaining(expiresAt: item.expiresAt, now: now),
            createdText: ApprovalFormatting.requestTime(item.createdAt, now: now),
            area: Self.area
        )
    }
}

private struct ApprovalRowCard: View {
    let item: ApprovalRequest
    let remaining: String
    let createdText: String
    let area: DesignTokens.Area

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(item.keyName)
                    .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                    .padding(.horizontal, DesignTokens.Spacing.sm)
                    .padding(.vertical, 2)
                    .background(DesignTokens.Color.soft(area))
                    .foregroundStyle(DesignTokens.StatusColor.arrivalGlow)
                    .clipShape(RoundedRectangle(cornerRadius: 2, style: .continuous))
                Spacer()
                Text(remaining)
                    .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                    .monospacedDigit()
                    .foregroundStyle(DesignTokens.Color.accent(area))
            }
            Text(ApprovalFormatting.summary(of: item.context))
                .font(DesignTokens.Typography.font(size: 13.5, weight: .semibold))
                .foregroundStyle(DesignTokens.Color.ink(area))
                .lineLimit(2)
            Text(item.requesterName.isEmpty ? createdText : "\(item.requesterName) · \(createdText)")
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionXs))
                .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.55))
            if item.keyRevoked {
                Text("폐기된 키로 생성됨 — 자동 처리되지 않음")
                    .font(DesignTokens.Typography.font(size: 10.5, weight: .bold))
                    .foregroundStyle(DesignTokens.StatusColor.failure)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, DesignTokens.Spacing.md)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(DesignTokens.Color.card(area))
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(DesignTokens.Color.accent(area))
                .frame(width: 3)
        }
        .overlay(
            RoundedRectangle(cornerRadius: 6, style: .continuous)
                .stroke(DesignTokens.Color.rule(area), lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
    }
}
