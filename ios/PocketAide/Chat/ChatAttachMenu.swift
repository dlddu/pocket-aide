import DesignSystem
import PhotosUI
import PocketAideAPI
import SwiftUI
import UniformTypeIdentifiers

/// The three ways to pick a file, for the composer and for a topic being registered.
struct ChatAttachMenu: View {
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
