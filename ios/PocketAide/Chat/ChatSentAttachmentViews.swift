import DesignSystem
import ImageIO
import PocketAideAPI
import SwiftUI
import UIKit

// docs/design-system/components.md §5 `SentPhoto` · §9 `PhotoViewer`.

/// Decodes a photo no larger than `maxPixel` on its longer side, turned the way it was taken.
func decodeSentPhoto(_ data: Data, maxPixel: Int) -> UIImage? {
    guard let source = CGImageSourceCreateWithData(data as CFData, nil),
          let image = CGImageSourceCreateThumbnailAtIndex(source, 0, [
              kCGImageSourceCreateThumbnailFromImageAlways: true,
              kCGImageSourceCreateThumbnailWithTransform: true,
              kCGImageSourceThumbnailMaxPixelSize: maxPixel,
          ] as CFDictionary) else { return nil }
    return UIImage(cgImage: image)
}

private enum PhotoPhase {
    case loading
    case shown(UIImage)
    case failed(SentOriginalError)

    static func load(maxPixel: Int, read: () async throws -> Data) async -> PhotoPhase? {
        do {
            let data = try await read()
            let image = await Task.detached { decodeSentPhoto(data, maxPixel: maxPixel) }.value
            return image.map(PhotoPhase.shown) ?? .failed(.unreadable)
        } catch {
            return Task.isCancelled ? nil : .failed(SentOriginalError(error))
        }
    }
}

struct ChatChipLabel: View {
    let text: String

    var body: some View {
        Text(text)
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
            .foregroundStyle(DesignTokens.Color.ink(.aiChat).opacity(0.75))
            .padding(.horizontal, DesignTokens.Spacing.md)
            .padding(.vertical, DesignTokens.Spacing.xs)
            .background(Capsule().fill(DesignTokens.Color.card(.aiChat)))
            .overlay(Capsule().stroke(DesignTokens.Color.rule(.aiChat), lineWidth: 1))
    }
}

private struct PhotoFailure: View {
    let error: SentOriginalError
    let area: DesignTokens.Area
    let onRetry: () -> Void

    var body: some View {
        VStack(spacing: DesignTokens.Spacing.xs) {
            Text(error.message)
                .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
                .foregroundStyle(DesignTokens.Color.ink(area))
                .multilineTextAlignment(.center)
            if error.canRetry {
                Button(action: onRetry) { ChatChipLabel(text: "다시 시도") }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("chat.photo.retry")
            }
        }
        .padding(DesignTokens.Spacing.sm)
    }
}

/// One sent file: the photo itself when it is one, what the file is, and saving it to the device.
struct ChatSentAttachmentView: View {
    let key: SentOriginalKey
    let attachment: SentAttachment
    @ObservedObject var saver: ChatSentFileSaver
    let read: () async throws -> Data
    let onOpenPhoto: () -> Void

    // What ran out after the history was read.
    @State private var ranOut: SentOriginalError?

    private var phase: ChatSentFileSaver.Phase? { saver.key == key ? saver.phase : nil }

    private var unavailable: SentOriginalError? {
        if let known = attachment.unavailable ?? ranOut { return known }
        if case .failed(let error)? = phase, error.isFinal { return error }
        return nil
    }

    private var label: String {
        "\(attachment.filename) · \(attachment.kind.uppercased()) · \(formatAttachmentSize(attachment.bytes))"
    }

    var body: some View {
        VStack(alignment: .trailing, spacing: DesignTokens.Spacing.xs) {
            if attachment.isPhoto, unavailable == nil {
                ChatSentPhoto(
                    filename: attachment.filename,
                    read: read,
                    onOpen: onOpenPhoto,
                    onUnavailable: { ranOut = $0 }
                )
            }
            ChatChipLabel(text: label)
                .accessibilityLabel("보낸 첨부: \(label)")
                .accessibilityIdentifier("chat.message.attachment")
            if let unavailable {
                note(unavailable.message, color: DesignTokens.Color.ink(.aiChat))
                    .accessibilityIdentifier("chat.sent.unavailable")
            } else {
                saveRow
            }
        }
    }

    @ViewBuilder
    private var saveRow: some View {
        switch phase {
        case .reading:
            HStack(spacing: DesignTokens.Spacing.sm) {
                ProgressView()
                note("받는 중…", color: DesignTokens.Color.ink(.aiChat))
                Button { saver.cancel() } label: { ChatChipLabel(text: "취소") }
                    .buttonStyle(.plain)
            }
        case .saved:
            note("기기에 저장했어요", color: DesignTokens.StatusColor.success)
        case .failed(let error):
            note(error.message, color: DesignTokens.StatusColor.failure)
            saveButton("다시 시도")
        case .choosing, nil:
            saveButton("기기에 저장")
        }
    }

    private func saveButton(_ title: String) -> some View {
        Button {
            saver.start(key, filename: attachment.filename, read: read)
        } label: {
            ChatChipLabel(text: title)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("\(title): \(attachment.filename)")
        .accessibilityIdentifier("chat.sent.save.\(key.messageID).\(key.position)")
    }

    private func note(_ text: String, color: Color) -> some View {
        Text(text)
            .font(DesignTokens.Typography.font(size: DesignTokens.Typography.captionSm))
            .foregroundStyle(color)
            .multilineTextAlignment(.trailing)
    }
}

/// A sent photo inside the conversation. The frame has one size whatever it
/// holds, so a photo that finishes loading does not move what is being read.
private struct ChatSentPhoto: View {
    let filename: String
    let read: () async throws -> Data
    let onOpen: () -> Void
    let onUnavailable: (SentOriginalError) -> Void

    @State private var phase = PhotoPhase.loading
    @State private var attempt = 0

    private static let side: CGFloat = 160
    private static let maxPixel = 1024

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: DesignTokens.Radius.card, style: .continuous)
        ZStack {
            DesignTokens.Color.card(.aiChat)
            switch phase {
            case .loading:
                ProgressView()
            case .shown(let image):
                Button(action: onOpen) {
                    Image(uiImage: image)
                        .resizable()
                        .scaledToFill()
                        .frame(width: Self.side, height: Self.side)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("사진 크게 보기: \(filename)")
                .accessibilityIdentifier("chat.sent.photo")
            case .failed(let error):
                PhotoFailure(error: error, area: .aiChat) {
                    phase = .loading
                    attempt += 1
                }
            }
        }
        .frame(width: Self.side, height: Self.side)
        .clipShape(shape)
        .overlay(shape.stroke(DesignTokens.Color.rule(.aiChat), lineWidth: 1))
        .task(id: attempt) {
            guard case .loading = phase,
                  let loaded = await PhotoPhase.load(maxPixel: Self.maxPixel, read: read) else { return }
            phase = loaded
            if case .failed(let error) = loaded, error.isFinal { onUnavailable(error) }
        }
    }
}

/// One sent photo over the whole screen; closing it uncovers the conversation where it was.
struct ChatPhotoViewer: View {
    let filename: String
    let read: () async throws -> Data

    @Environment(\.dismiss) private var dismiss
    @State private var phase = PhotoPhase.loading
    @State private var attempt = 0
    @State private var zoom: CGFloat = 1
    @State private var settledZoom: CGFloat = 1
    @State private var offset = CGSize.zero
    @State private var settledOffset = CGSize.zero

    private static let maxPixel = 3072
    private static let maxZoom: CGFloat = 5
    private static let doubleTapZoom: CGFloat = 2

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: DesignTokens.Spacing.md) {
                Text(filename)
                    .font(DesignTokens.Typography.font(size: DesignTokens.Typography.body))
                    .foregroundStyle(DesignTokens.Color.ink(.voice))
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 0)
                Button { dismiss() } label: { ChatChipLabel(text: "닫기") }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("chat.photo.close")
            }
            .padding(DesignTokens.Spacing.lg)
            GeometryReader { frame in
                content(in: frame.size)
                    .frame(width: frame.size.width, height: frame.size.height)
            }
            .clipped()
        }
        .background(DesignTokens.Color.surface(.voice).ignoresSafeArea())
        .task(id: attempt) {
            guard case .loading = phase,
                  let loaded = await PhotoPhase.load(maxPixel: Self.maxPixel, read: read) else { return }
            phase = loaded
        }
    }

    @ViewBuilder
    private func content(in size: CGSize) -> some View {
        switch phase {
        case .loading:
            ProgressView().tint(DesignTokens.Color.ink(.voice))
        case .shown(let image):
            Image(uiImage: image)
                .resizable()
                .scaledToFit()
                .frame(width: size.width, height: size.height)
                .scaleEffect(zoom)
                .offset(offset)
                .contentShape(Rectangle())
                .gesture(pinch(in: size).simultaneously(with: drag(in: size)))
                .onTapGesture(count: 2) {
                    move(zoom: zoom > 1 ? 1 : Self.doubleTapZoom, offset: .zero, in: size)
                    settle()
                }
                .accessibilityLabel(filename)
                .accessibilityIdentifier("chat.photo.full")
        case .failed(let error):
            PhotoFailure(error: error, area: .voice) {
                phase = .loading
                attempt += 1
            }
        }
    }

    private func pinch(in size: CGSize) -> some Gesture {
        MagnifyGesture()
            .onChanged { move(zoom: settledZoom * $0.magnification, offset: offset, in: size) }
            .onEnded { _ in settle() }
    }

    private func drag(in size: CGSize) -> some Gesture {
        DragGesture()
            .onChanged {
                let next = CGSize(
                    width: settledOffset.width + $0.translation.width,
                    height: settledOffset.height + $0.translation.height
                )
                move(zoom: zoom, offset: next, in: size)
            }
            .onEnded { _ in settle() }
    }

    private func move(zoom nextZoom: CGFloat, offset nextOffset: CGSize, in size: CGSize) {
        zoom = min(max(nextZoom, 1), Self.maxZoom)
        let reach = CGSize(width: size.width * (zoom - 1) / 2, height: size.height * (zoom - 1) / 2)
        offset = CGSize(
            width: min(max(nextOffset.width, -reach.width), reach.width),
            height: min(max(nextOffset.height, -reach.height), reach.height)
        )
    }

    private func settle() {
        settledZoom = zoom
        settledOffset = offset
    }
}
