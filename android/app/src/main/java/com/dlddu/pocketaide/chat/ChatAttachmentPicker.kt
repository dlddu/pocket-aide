package com.dlddu.pocketaide.chat

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.core.content.FileProvider
import java.io.File

/**
 * Reading a picked photo, for all three ways of picking one (PRD-AI채팅 AC1).
 *
 * The three paths differ only in how a [Uri] is obtained — the camera writes to
 * one this app owns, the photo picker and the document picker hand one back —
 * so everything after that point is shared, and that is what lives here.
 *
 * Deliberately not here: any conversion. A HEIC from the camera roll stays a
 * HEIC and is refused by name of what its bytes are, because transcoding would
 * mean the session receives something other than the photo that was picked.
 */

/** What the picker read, or why it could not. */
data class PickedPhoto(val filename: String, val bytes: ByteArray?) {
    // ByteArray makes the generated equals reference-based, which would be a
    // trap for a data class; these are compared by identity in practice, so the
    // generated ones are replaced with the same thing written honestly.
    override fun equals(other: Any?): Boolean = this === other

    override fun hashCode(): Int = System.identityHashCode(this)
}

/** Formats a size the way the composer's chip shows it. */
fun formatAttachmentSize(bytes: Long): String = when {
    bytes >= 1024 * 1024 -> String.format("%.1f MB", bytes / (1024.0 * 1024.0))
    bytes >= 1024 -> "${bytes / 1024} KB"
    else -> "$bytes B"
}

/**
 * Reads a picked photo's bytes.
 *
 * The read is bounded at one byte past the per-file ceiling: a 400 MB video
 * picked by mistake is refused on its size rather than pulled into memory
 * first, and the extra byte is what tells "exactly at the limit" from "over".
 */
fun readPickedPhoto(context: Context, uri: Uri, fallbackName: String): PickedPhoto {
    val name = queryDisplayName(context, uri) ?: fallbackName
    return try {
        context.contentResolver.openInputStream(uri).use { stream ->
            if (stream == null) return PickedPhoto(name, null)
            val limit = CHAT_MAX_ATTACHMENT_BYTES + 1
            val bytes = stream.readAtMost(limit)
            PickedPhoto(name, bytes)
        }
    } catch (_: Exception) {
        // A revoked permission, a file that vanished, a provider that threw:
        // all the same to the person, who is told the photo could not be read.
        PickedPhoto(name, null)
    }
}

private fun java.io.InputStream.readAtMost(limit: Long): ByteArray {
    val out = java.io.ByteArrayOutputStream()
    val buffer = ByteArray(64 * 1024)
    var total = 0L
    while (true) {
        val read = read(buffer)
        if (read <= 0) break
        total += read
        out.write(buffer, 0, read)
        if (total > limit) break
    }
    return out.toByteArray()
}

private fun queryDisplayName(context: Context, uri: Uri): String? =
    runCatching {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
            val column = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
            if (column >= 0 && cursor.moveToFirst()) cursor.getString(column) else null
        }
    }.getOrNull()

/**
 * A file in this app's own cache for the camera to write into, exposed through
 * [FileProvider].
 *
 * The camera contract needs somewhere to put the picture, and this is the only
 * reason the app declares a provider at all: the file is this app's, so no
 * storage permission is involved, and it is in the cache so the system reclaims
 * it without the app having to.
 */
fun newCameraCaptureUri(context: Context): Pair<Uri, File> {
    val dir = File(context.cacheDir, "chat-captures").apply { mkdirs() }
    val file = File.createTempFile("capture-", ".jpg", dir)
    val uri = FileProvider.getUriForFile(context, context.packageName + ".fileprovider", file)
    return uri to file
}

/**
 * The file picker's filter: the photos and documents a chat message can carry.
 *
 * The text wildcard is one entry rather than a list of extensions because what
 * makes a file sendable is that its bytes are text — .md, .csv, .json, a log
 * and a source file are all the same thing to the server, which reads the bytes
 * and not the name. The server refuses anything these filters let through that
 * is not actually a photo or a readable document.
 *
 * Note for anyone editing this comment: Kotlin block comments nest, so a literal
 * slash-star inside one opens a comment that never closes. That is why the
 * wildcard is spelled out in words here rather than quoted.
 */
val CHAT_ATTACHMENT_MIME_TYPES = arrayOf(
    "image/jpeg",
    "image/png",
    "application/pdf",
    "text/*",
    // Some providers label these as their own types rather than the text wildcard.
    "application/json",
    "application/csv",
)
