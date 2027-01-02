package com.dlddu.pocketaide.chat

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.webkit.MimeTypeMap
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContract
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private val CHAT_AREA = Area.AiChat
private val SPINNER_SIZE = 16.dp
private val SPINNER_STROKE = 2.dp
private const val NO_MESSAGE = -1L

/** Null draws sent files as their record alone, which is all a list without a backend has. */
val LocalSentOriginals = staticCompositionLocalOf<SentOriginals?> { null }

internal data class SaveRequest(val filename: String, val mimeType: String)

/**
 * The type to ask the system's save screen for. It is the name's own type and
 * not the server's: when the two disagree the save screen appends a second
 * extension, and `notes.md` would be saved as `notes.md.txt`.
 */
internal fun saveMimeType(filename: String, typeOf: (String) -> String?): String =
    typeOf(filename.substringAfterLast('.', "").lowercase()) ?: "application/octet-stream"

/**
 * The system's own save screen. It needs no storage permission, it is where the
 * person picks the place, and it never replaces a file of the same name without
 * being told to.
 */
internal class CreateSentDocument : ActivityResultContract<SaveRequest, Uri?>() {
    override fun createIntent(context: Context, input: SaveRequest): Intent =
        Intent(Intent.ACTION_CREATE_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType(input.mimeType)
            .putExtra(Intent.EXTRA_TITLE, input.filename)

    override fun parseResult(resultCode: Int, intent: Intent?): Uri? =
        intent?.data.takeIf { resultCode == Activity.RESULT_OK }
}

private suspend fun writeDocument(context: Context, uri: Uri, bytes: ByteArray): Boolean =
    withContext(Dispatchers.IO) {
        runCatching {
            // Truncating, because the person may have picked an existing longer file to replace.
            val out = context.contentResolver.openOutputStream(uri, "wt") ?: return@runCatching false
            out.use { it.write(bytes) }
            true
        }.getOrDefault(false)
    }

private suspend fun discardDocument(context: Context, uri: Uri) {
    withContext(Dispatchers.IO) {
        runCatching { DocumentsContract.deleteDocument(context.contentResolver, uri) }
    }
}

private fun openDocument(context: Context, uri: Uri): Boolean = try {
    context.startActivity(
        Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, context.contentResolver.getType(uri))
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION),
    )
    true
} catch (_: ActivityNotFoundException) {
    false
} catch (_: SecurityException) {
    false
}

/** What a sent file's row can do; the list owns the one save and the one open photo. */
internal class SentAttachmentActions(
    val originals: SentOriginals,
    val save: SentSaveUiState?,
    val onOpenPhoto: (SentOriginalKey) -> Unit,
    val onOpenSaved: (Uri) -> Unit,
)

/**
 * Hosts what sent files need above the list's rows, which are thrown away as
 * they scroll out: the system's save screen and the full-screen photo.
 */
@Composable
internal fun rememberSentAttachmentActions(messages: List<ChatMessage>): SentAttachmentActions? {
    val originals = LocalSentOriginals.current ?: return null
    val context = LocalContext.current
    val save by originals.save.collectAsStateWithLifecycle()
    val shown by rememberUpdatedState(messages)

    // Saveable because the process can die behind the save screen, and the
    // answer still has to land on the file it was about.
    var savingMessage by rememberSaveable { mutableLongStateOf(NO_MESSAGE) }
    var savingPosition by rememberSaveable { mutableIntStateOf(0) }
    val picker = rememberLauncherForActivityResult(CreateSentDocument()) { uri ->
        val app = context.applicationContext
        originals.finishSave(
            key = SentOriginalKey(savingMessage, savingPosition),
            uri = uri?.toString(),
            write = { bytes -> uri != null && writeDocument(app, uri, bytes) },
            discard = { uri?.let { discardDocument(app, it) } },
        )
    }
    LaunchedEffect(save) {
        val due = save ?: return@LaunchedEffect
        if (due.phase != SentSavePhase.CHOOSING || !originals.takePrompt()) return@LaunchedEffect
        val filename = shown.sentAttachment(due.key)?.filename
        if (filename == null) {
            originals.failSave(due.key)
            return@LaunchedEffect
        }
        savingMessage = due.key.messageId
        savingPosition = due.key.position
        try {
            val types = MimeTypeMap.getSingleton()
            picker.launch(SaveRequest(filename, saveMimeType(filename, types::getMimeTypeFromExtension)))
        } catch (_: ActivityNotFoundException) {
            originals.failSave(due.key)
        }
    }

    var openMessage by rememberSaveable { mutableLongStateOf(NO_MESSAGE) }
    var openPosition by rememberSaveable { mutableIntStateOf(0) }
    val open = SentOriginalKey(openMessage, openPosition)
    messages.sentAttachment(open)?.let { attachment ->
        SentPhotoViewer(originals, open, attachment, onClose = { openMessage = NO_MESSAGE })
    }

    return SentAttachmentActions(
        originals = originals,
        save = save,
        onOpenPhoto = {
            openPosition = it.position
            openMessage = it.messageId
        },
        onOpenSaved = { if (!openDocument(context, it)) originals.reportNoViewer() },
    )
}

private fun List<ChatMessage>.sentAttachment(key: SentOriginalKey): SentAttachment? =
    firstOrNull { it.id == key.messageId }?.attachments?.getOrNull(key.position)

/** One sent file: the photo itself when it is one, what the file is, and saving it to the device. */
@Composable
internal fun SentAttachmentItem(key: SentOriginalKey, attachment: SentAttachment, actions: SentAttachmentActions?) {
    if (actions == null) {
        SentAttachmentChip(attachment)
        return
    }
    val save = actions.save?.takeIf { it.key == key }
    // What the history said when it was read, unless the file ran out since.
    var ranOut by remember(key, attachment) { mutableStateOf<SentOriginalError?>(null) }
    val unavailable = attachment.unavailable ?: ranOut ?: save?.error?.takeIf { it.isFinal }

    if (attachment.isPhoto && unavailable == null) {
        SentPhoto(
            originals = actions.originals,
            key = key,
            attachment = attachment,
            onOpen = { actions.onOpenPhoto(key) },
            onUnavailable = { ranOut = it },
        )
    }
    SentAttachmentChip(attachment)
    val tag = "chat.sent.save.${key.messageId}.${key.position}"
    if (unavailable != null) {
        Note(unavailable.message, DesignTokens.Colors.ink(CHAT_AREA), "chat.sent.unavailable")
    } else {
        SaveRow(key, attachment, save, actions, tag)
    }
}

@Composable
private fun SaveRow(
    key: SentOriginalKey,
    attachment: SentAttachment,
    save: SentSaveUiState?,
    actions: SentAttachmentActions,
    tag: String,
) {
    val start = { actions.originals.startSave(key, attachment) }
    save?.error?.let { Note(it.message, DesignTokens.StatusColors.failure(), "$tag.error") }
    Row(
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        when (save?.phase) {
            SentSavePhase.READING -> {
                Spinner()
                Note("받는 중…", DesignTokens.Colors.ink(CHAT_AREA), "$tag.reading")
                Chip("취소", tag = "$tag.cancel", onClick = actions.originals::cancelSave)
            }

            SentSavePhase.WRITING -> {
                Spinner()
                Note("저장하는 중…", DesignTokens.Colors.ink(CHAT_AREA), "$tag.writing")
            }

            SentSavePhase.SAVED -> {
                Note("기기에 저장했어요", DesignTokens.StatusColors.success(), "$tag.saved")
                Chip("열기", tag = "$tag.open", onClick = { save.savedUri?.let { actions.onOpenSaved(Uri.parse(it)) } })
            }

            SentSavePhase.FAILED -> Chip("다시 시도", tag = tag, onClick = start)
            SentSavePhase.CHOOSING, null -> Chip(
                "기기에 저장",
                tag = tag,
                modifier = Modifier.semantics { contentDescription = "기기에 저장: " + attachment.filename },
                onClick = start,
            )
        }
    }
}

@Composable
private fun Spinner() {
    CircularProgressIndicator(
        color = DesignTokens.Colors.ink(CHAT_AREA),
        strokeWidth = SPINNER_STROKE,
        modifier = Modifier.size(SPINNER_SIZE),
    )
}

@Composable
private fun Note(text: String, color: Color, tag: String) {
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = color,
        modifier = Modifier.testTag(tag),
    )
}
