import AVFoundation
import SwiftUI
import UIKit

/// Taking a photo for the chat composer (PRD-AI채팅 AC1).
///
/// `UIImagePickerController` is what gives a camera with no additional
/// permission beyond the camera itself — no photo-library access is involved,
/// because the picture is handed straight back rather than saved to the roll.
///
/// The JPEG the capture is encoded to is the bytes that get sent. Nothing is
/// converted afterwards: the backend reads the format from these bytes, which
/// is what makes "the session receives the photo that was taken" true.
struct ChatCameraPicker: UIViewControllerRepresentable {
    /// Called with the captured JPEG, or nil when the capture was cancelled.
    let onCaptured: (Data?) -> Void
    /// Called when the person declined camera access — reported as itself
    /// rather than as a photo that could not be read.
    let onDenied: () -> Void

    @Environment(\.dismiss) private var dismiss

    func makeCoordinator() -> Coordinator {
        Coordinator(onCaptured: onCaptured, dismiss: { dismiss() })
    }

    func makeUIViewController(context: Context) -> UIViewController {
        guard UIImagePickerController.isSourceTypeAvailable(.camera) else {
            // A device with no camera is not a refusal; there is simply nothing
            // to present, so the sheet closes and nothing is attached.
            DispatchQueue.main.async {
                onCaptured(nil)
                dismiss()
            }
            return UIViewController()
        }
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            return cameraController(context)
        case .notDetermined:
            let holder = UIViewController()
            AVCaptureDevice.requestAccess(for: .video) { granted in
                DispatchQueue.main.async {
                    if granted {
                        let picker = cameraController(context)
                        picker.modalPresentationStyle = .fullScreen
                        holder.present(picker, animated: true)
                    } else {
                        onDenied()
                        dismiss()
                    }
                }
            }
            return holder
        default:
            DispatchQueue.main.async {
                onDenied()
                dismiss()
            }
            return UIViewController()
        }
    }

    func updateUIViewController(_ uiViewController: UIViewController, context: Context) {}

    private func cameraController(_ context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.delegate = context.coordinator
        return picker
    }

    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        private let onCaptured: (Data?) -> Void
        private let dismiss: () -> Void

        init(onCaptured: @escaping (Data?) -> Void, dismiss: @escaping () -> Void) {
            self.onCaptured = onCaptured
            self.dismiss = dismiss
        }

        func imagePickerController(
            _ picker: UIImagePickerController,
            didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]
        ) {
            let image = info[.originalImage] as? UIImage
            // 0.9 rather than 1.0: a camera JPEG at full quality is routinely
            // over the 10 MiB ceiling on a modern sensor, and this keeps an
            // ordinary photo inside it without resizing the picture.
            onCaptured(image?.jpegData(compressionQuality: 0.9))
            dismiss()
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
            onCaptured(nil)
            dismiss()
        }
    }
}
