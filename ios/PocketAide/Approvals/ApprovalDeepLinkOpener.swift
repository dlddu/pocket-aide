import PocketAideAPI
import SwiftUI

enum ApprovalRoute: Hashable {
    case approval(ApprovalRequest)
    case commitStatus(CommitStatusRequest)
    case settings
    case history
}

struct ApprovalDeepLinkOpener: ViewModifier {
    @Binding var openedApprovalID: String?
    @Binding var openedCommitStatusID: String?
    @Binding var path: [ApprovalRoute]
    let api: APIClient?

    func body(content: Content) -> some View {
        content
            .onChange(of: openedApprovalID, initial: true) { _, id in
                guard let id else { return }
                openedApprovalID = nil
                Task { await openApproval(id) }
            }
            .onChange(of: openedCommitStatusID, initial: true) { _, id in
                guard let id else { return }
                openedCommitStatusID = nil
                Task { await openCommitStatus(id) }
            }
    }

    private func openApproval(_ id: String) async {
        guard let api, let item = try? await api.approval(id: id) else { return }
        path = [.approval(item)]
    }

    private func openCommitStatus(_ id: String) async {
        guard let api, let item = try? await api.commitStatusRequest(id: id) else { return }
        path = [.commitStatus(item)]
    }
}
