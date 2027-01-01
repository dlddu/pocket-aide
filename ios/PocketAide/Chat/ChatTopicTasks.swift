import Foundation
import PocketAideAPI

/// The session's tasks, as the topics link them.
@MainActor
final class ChatTopicTasks {
    private(set) var tasks: [ChatTask]? { willSet { onChange() } }
    private(set) var failed = false { willSet { onChange() } }

    /// Something here is about to change, which is the model's to announce.
    var onChange: () -> Void = {}
    private var seq = 0

    func clear() {
        seq += 1
        tasks = nil
        failed = false
    }

    func load(_ api: APIClient) async {
        seq += 1
        let mine = seq
        do {
            let read = try await api.chatTasks()
            guard mine == seq else { return }
            tasks = read
            failed = false
        } catch {
            guard mine == seq, !(error is CancellationError), !Task.isCancelled else { return }
            tasks = nil
            failed = true
        }
    }
}
