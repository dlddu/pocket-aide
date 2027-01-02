import DesignSystem
import PocketAideAPI
import SwiftUI

struct CommitStatusRow: View {
    let item: CommitStatusRequest
    let area: DesignTokens.Area
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            CommitStatusRowCard(item: item, area: area)
        }
        .buttonStyle(.plain)
        .listRowSeparator(.hidden)
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets(top: 5, leading: DesignTokens.Spacing.xl, bottom: 5, trailing: DesignTokens.Spacing.xl))
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("commitStatus.row.\(item.id)")
    }
}

struct CommitStatusRowCard: View {
    let item: CommitStatusRequest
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
                Text(item.status == .pending
                     ? ApprovalFormatting.requestTime(item.createdAt)
                     : CommitStatusFormatting.statusLabel(item.status))
                    .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                    .foregroundStyle(DesignTokens.Color.accent(area))
            }
            Text(CommitStatusFormatting.title(item))
                .font(DesignTokens.Typography.font(size: 13.5, weight: .semibold))
                .foregroundStyle(DesignTokens.Color.ink(area))
                .lineLimit(2)
            Text(CommitStatusFormatting.target(item))
                .font(.system(size: DesignTokens.Typography.captionXs, design: .monospaced))
                .foregroundStyle(DesignTokens.Color.ink(area))
            Text(item.requester)
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionXs))
                .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.55))
                .lineLimit(1)
            if item.status == .pending, !item.lastError.isEmpty {
                Text(CommitStatusFormatting.writeFailedNotice(item.lastError))
                    .font(DesignTokens.Typography.font(size: 10.5, weight: .bold))
                    .foregroundStyle(DesignTokens.StatusColor.failure)
                    .lineLimit(2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, DesignTokens.Spacing.md)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(DesignTokens.Color.card(area))
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(item.status == .pending ? DesignTokens.Color.accent(area) : DesignTokens.Color.rule(area))
                .frame(width: 3)
        }
        .overlay(
            RoundedRectangle(cornerRadius: 6, style: .continuous)
                .stroke(DesignTokens.Color.rule(area), lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        .opacity(item.status == .pending ? 1 : 0.7)
    }
}
