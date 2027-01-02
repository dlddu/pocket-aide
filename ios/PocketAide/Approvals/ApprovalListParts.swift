import DesignSystem
import SwiftUI

struct ApprovalErrorBanner: View {
    let title: String
    let message: String
    let idPrefix: String
    let area: DesignTokens.Area
    let retry: () async -> Void

    var body: some View {
        HStack(alignment: .top, spacing: DesignTokens.Spacing.sm) {
            Image(systemName: "exclamationmark.circle")
                .foregroundStyle(DesignTokens.StatusColor.failure)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm, weight: .bold))
                    .foregroundStyle(DesignTokens.Color.ink(area))
                Text(message)
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionXs))
                    .foregroundStyle(DesignTokens.Color.ink(area).opacity(0.55))
                    .lineLimit(2)
            }
            Spacer(minLength: 0)
            Button("다시 시도") {
                Task { await retry() }
            }
            .buttonStyle(.borderless)
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm, weight: .semibold))
            .foregroundStyle(DesignTokens.Color.accent(area))
            .accessibilityIdentifier("\(idPrefix).error.retry")
        }
        .padding(.horizontal, DesignTokens.Spacing.md)
        .padding(.vertical, 10)
        .background(DesignTokens.Color.soft(area))
        .overlay(
            RoundedRectangle(cornerRadius: 6, style: .continuous)
                .stroke(DesignTokens.Color.accent(area), lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        .listRowSeparator(.hidden)
        .listRowBackground(Color.clear)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("\(idPrefix).error.banner")
    }
}

struct ApprovalSectionHeader: View {
    let title: String
    let idPrefix: String
    let area: DesignTokens.Area

    var body: some View {
        HStack(spacing: DesignTokens.Spacing.sm) {
            Rectangle()
                .fill(DesignTokens.Color.accent(area))
                .frame(width: 4, height: 12)
            Text(title)
                .font(.system(size: DesignTokens.Typography.captionXs, weight: .bold, design: .monospaced))
                .foregroundStyle(DesignTokens.Color.accent(area))
                .accessibilityIdentifier("\(idPrefix).section.pending")
            Rectangle()
                .fill(DesignTokens.Color.rule(area))
                .frame(height: 1)
        }
        .listRowSeparator(.hidden)
        .listRowBackground(Color.clear)
    }
}
