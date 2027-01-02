import PocketAideAPI
import SwiftUI
import UIKit

/// Saving one sent file to the device: read it, then let the person pick the place.
@MainActor
final class ChatSentFileSaver: ObservableObject {
    enum Phase: Equatable {
        case reading
        case choosing
        case saved
        case failed(SentOriginalError)
    }

    struct Export: Identifiable {
        let id = UUID()
        let url: URL
    }

    @Published private(set) var key: SentOriginalKey?
    @Published private(set) var phase: Phase?
    @Published var export: Export?

    private var task: Task<Void, Never>?
    private var folder: URL?

    func start(_ key: SentOriginalKey, filename: String, read: @escaping () async throws -> Data) {
        cancel()
        self.key = key
        phase = .reading
        task = Task {
            do {
                let data = try await read()
                try Task.checkCancellation()
                export = try Export(url: stage(data, named: filename))
                phase = .choosing
            } catch {
                guard !Task.isCancelled else { return }
                clearStaged()
                phase = .failed(error is CocoaError ? .notSaved : SentOriginalError(error))
            }
        }
    }

    func cancel() {
        task?.cancel()
        task = nil
        clearStaged()
        key = nil
        phase = nil
    }

    /// The save screen closed. A swipe that dismisses it reports nothing of its
    /// own, so whoever presents it says so here as well.
    func finish(saved: Bool) {
        guard phase == .choosing else { return }
        if saved {
            clearStaged()
            phase = .saved
        } else {
            cancel()
        }
    }

    // The save screen exports a file, not bytes, and names the copy after it —
    // so the name is the file's own and each save has a folder to itself.
    private func stage(_ data: Data, named filename: String) throws -> URL {
        let folder = FileManager.default.temporaryDirectory
            .appendingPathComponent("chat-save-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        self.folder = folder
        let safe = filename.replacingOccurrences(of: "/", with: "-")
        let url = folder.appendingPathComponent(["", ".", ".."].contains(safe) ? "file" : safe)
        try data.write(to: url, options: .completeFileProtection)
        return url
    }

    private func clearStaged() {
        export = nil
        if let folder { try? FileManager.default.removeItem(at: folder) }
        folder = nil
    }
}

/// The system's own save screen. It needs no permission, the person picks the
/// place in it, and it asks before replacing a file of the same name.
struct ChatFileExporter: UIViewControllerRepresentable {
    let url: URL
    let onFinish: (Bool) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(onFinish: onFinish) }

    func makeUIViewController(context: Context) -> UIDocumentPickerViewController {
        let picker = UIDocumentPickerViewController(forExporting: [url], asCopy: true)
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ controller: UIDocumentPickerViewController, context: Context) {}

    final class Coordinator: NSObject, UIDocumentPickerDelegate {
        private let onFinish: (Bool) -> Void

        init(onFinish: @escaping (Bool) -> Void) { self.onFinish = onFinish }

        func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
            onFinish(!urls.isEmpty)
        }

        func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
            onFinish(false)
        }
    }
}
