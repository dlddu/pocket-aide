@file:OptIn(ExperimentalFoundationApi::class)

package com.dlddu.pocketaide.chat

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.ContentResolver
import android.content.Context
import android.net.Uri
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.content.ReceiveContentListener
import androidx.compose.foundation.content.TransferableContent
import androidx.compose.foundation.content.contentReceiver
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.Clipboard
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** Reads one pasted photo when the view model is ready to attach it. */
typealias PastedPhotoReader = suspend () -> PickedPhoto

/**
 * The composer's text field, which takes a copied photo as well as words
 * (PRD-AI채팅 AC1).
 *
 * It is not a `PlainTextField` because only the [TextFieldState] overload of
 * `BasicTextField` hands pasted and keyboard-committed images to
 * [contentReceiver]; the value-based one offers no paste at all unless the
 * clipboard holds text.
 *
 * [readClip] is called for a paste and for nothing else.
 */
@Composable
internal fun ChatComposerField(
    draft: String,
    onDraftChange: (String) -> Unit,
    onPastePhotos: (List<PastedPhotoReader>) -> Unit,
    onPasteRefused: (ChatAttachmentError) -> Unit,
    placeholder: String,
    textStyle: TextStyle,
    textColor: Color,
    placeholderColor: Color,
    maxLines: Int,
    keyboardOptions: KeyboardOptions,
    modifier: Modifier = Modifier,
    readClip: (ClipboardManager) -> ClipData? = { it.primaryClip },
) {
    val context = LocalContext.current.applicationContext
    val sync = remember { ComposerDraftSync(draft) }
    val report by rememberUpdatedState(onDraftChange)
    val photos by rememberUpdatedState(onPastePhotos)
    val refused by rememberUpdatedState(onPasteRefused)
    val read by rememberUpdatedState(readClip)

    LaunchedEffect(sync) {
        snapshotFlow { sync.field.text.toString() }.collect { sync.typed(it) { text -> report(text) } }
    }
    SideEffect { sync.told(draft) }

    val systemClipboard = LocalClipboard.current
    val clipboard = remember(systemClipboard) { PasteOnlyClipboard(systemClipboard) }
    val receiver = remember(clipboard, context) {
        ReceiveContentListener { content ->
            receivePaste(
                context = context,
                content = content,
                readClip = { runCatching { read(clipboard.nativeClipboard) }.getOrNull() },
                onPhotos = { photos(it) },
                onRefused = { refused(it) },
            )
        }
    }

    CompositionLocalProvider(LocalClipboard provides clipboard) {
        BasicTextField(
            state = sync.field,
            modifier = modifier.contentReceiver(receiver),
            textStyle = textStyle.copy(color = textColor),
            keyboardOptions = keyboardOptions,
            lineLimits = TextFieldLineLimits.MultiLine(maxHeightInLines = maxLines),
            cursorBrush = SolidColor(textColor),
            decorator = { inner ->
                Box {
                    if (sync.field.text.isEmpty()) {
                        Text(placeholder, style = textStyle, color = placeholderColor)
                    }
                    inner()
                }
            },
        )
    }
}

/**
 * Keeps the field and the view model's draft the same text.
 *
 * The field owns what is being typed and reports it; the draft comes back a
 * frame later. Writing every returned value into the field would undo a letter
 * typed in between and break a Hangul syllable still being composed, so a value
 * that is only the field's own report coming back is recognised and dropped,
 * and just a real outside change (a send clearing the words) is written.
 */
internal class ComposerDraftSync(initial: String) {
    val field = TextFieldState(initial)
    private var agreed = initial
    private val awaitingEcho = ArrayDeque<String>()

    fun typed(text: String, report: (String) -> Unit) {
        if (text == agreed) return
        agreed = text
        awaitingEcho.addLast(text)
        report(text)
    }

    fun told(draft: String) {
        if (draft == agreed) {
            awaitingEcho.clear()
            return
        }
        val echo = awaitingEcho.indexOf(draft)
        if (echo >= 0) {
            repeat(echo + 1) { awaitingEcho.removeFirst() }
            return
        }
        // Typed but not reported yet: the report about to go out is the newer
        // word, and overwriting it here would swallow it.
        if (field.text.toString() != agreed) return
        awaitingEcho.clear()
        agreed = draft
        field.setTextAndPlaceCursorAtEnd(draft)
    }
}

/**
 * A clipboard that says what kind of thing is on it without reading it.
 *
 * Compose asks for the whole entry just to decide whether the menu shows
 * 「붙여넣기」, which reads what the person copied elsewhere before they chose to
 * paste it (and raises Android 12's access notice). The description answers
 * that question, so the entry handed out carries only the description; the
 * contents are read by [receivePaste], which runs on a paste.
 */
private class PasteOnlyClipboard(private val system: Clipboard) : Clipboard by system {
    override suspend fun getClipEntry(): ClipEntry? =
        nativeClipboard.primaryClipDescription?.let { described ->
            ClipEntry(ClipData(ClipDescription(described), ClipData.Item(null as CharSequence?)))
        }
}

/**
 * Splits what was pasted into photos for the attachment tray and text for the
 * field. Returns what the field should still insert, or null for nothing.
 */
private fun receivePaste(
    context: Context,
    content: TransferableContent,
    readClip: () -> ClipData?,
    onPhotos: (List<PastedPhotoReader>) -> Unit,
    onRefused: (ChatAttachmentError) -> Unit,
): TransferableContent? {
    val fromKeyboard = content.source == TransferableContent.Source.Keyboard
    // A drop is not a paste; the field keeps handling dropped text by itself.
    if (!fromKeyboard && content.source != TransferableContent.Source.Clipboard) return content

    val handed = content.clipEntry.clipData
    val clip = if (fromKeyboard) handed else readClip()
    if (clip == null) {
        if (handed.description.hasMimeType("image/*")) onRefused(ChatAttachmentError.PASTE_UNREADABLE)
        return null
    }

    val items = (0 until clip.itemCount).map(clip::getItemAt)
    val files = items.mapNotNull { it.uri }.filter { it.scheme == ContentResolver.SCHEME_CONTENT }.distinct()
    val images = files.filter { clip.description.hasMimeType("image/*") || context.isImage(it) }
    val texts = items.filter { it.text != null }

    if (images.isNotEmpty()) {
        onPhotos(
            images.map { uri ->
                if (fromKeyboard) {
                    // The keyboard's grant ends when its content object is
                    // collected, so this cannot wait for the upload's turn.
                    val photo = readPickedPhoto(context, uri, context.fallbackPhotoName(uri))
                    suspend { photo }
                } else {
                    suspend {
                        withContext(Dispatchers.IO) { readPickedPhoto(context, uri, context.fallbackPhotoName(uri)) }
                    }
                }
            },
        )
    } else if (files.isNotEmpty() && texts.isEmpty()) {
        onRefused(ChatAttachmentError.PASTE_NOT_A_PHOTO)
        return null
    }

    if (texts.isEmpty()) return null
    // The field inserts the text of the entry it was given, and that one was
    // handed out empty by PasteOnlyClipboard.
    if (!fromKeyboard) texts.forEach { handed.addItem(ClipData.Item(it.text)) }
    return content
}

private fun Context.mimeTypeOf(uri: Uri): String? = runCatching { contentResolver.getType(uri) }.getOrNull()

private fun Context.isImage(uri: Uri): Boolean = mimeTypeOf(uri)?.startsWith("image/") == true

private fun Context.fallbackPhotoName(uri: Uri): String =
    if (mimeTypeOf(uri) == "image/png") "photo.png" else "photo.jpg"
