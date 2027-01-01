import DesignSystem
import PocketAideAPI
import SwiftUI

/// The top of the list: reading the conversation's past one page at a time.
///
/// Fetching, failed (tap to try again) and "there is more" are three
/// different things, and none of them takes the conversation off the screen
/// — a read of the past that fails leaves exactly what was being read.
struct ChatPageHandle: View {
    let name: String
    let label: String
    let isLoading: Bool
    let error: ChatError?
    let load: () async -> Void

    private let area: DesignTokens.Area = .aiChat

    var body: some View {
        HStack {
            Spacer()
            if isLoading {
                ProgressView()
                    .tint(DesignTokens.Color.ink(area).opacity(0.55))
                    .accessibilityIdentifier("chat.\(name).loading")
            } else if let error {
                VStack(spacing: DesignTokens.Spacing.xs) {
                    Text(error.message)
                        .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                        .foregroundStyle(DesignTokens.StatusColor.failure)
                        .accessibilityIdentifier("chat.\(name).error")
                    pageButton("다시 시도", identifier: "chat.\(name).retry")
                }
            } else {
                pageButton(label, identifier: "chat.\(name).more")
            }
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }

    private func pageButton(_ label: String, identifier: String) -> some View {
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
}
