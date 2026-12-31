package com.dlddu.pocketaide.chat

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.media.ExifInterface
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.rememberTransformableState
import androidx.compose.foundation.gestures.transformable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import java.io.ByteArrayInputStream
import kotlin.math.max
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

// docs/design-system/components.md §5 `SentPhoto` · §9 `PhotoViewer`.
private val CHAT_AREA = Area.AiChat
private val VIEWER_AREA = Area.Voice
private val THUMBNAIL_SIZE = 160.dp
private val SPINNER_SIZE = 16.dp
private val SPINNER_STROKE = 2.dp
private val RULE_WIDTH = 1.dp
private const val THUMBNAIL_MAX_PX = 1024
private const val VIEWER_MAX_PX = 3072
private const val MAX_ZOOM = 5f
private const val DOUBLE_TAP_ZOOM = 2f

internal sealed interface SentPhotoState {
    data object Loading : SentPhotoState
    data class Shown(val image: ImageBitmap) : SentPhotoState
    data class Failed(val error: SentOriginalError) : SentPhotoState
}

/**
 * Decodes a photo no larger than [maxPx] on its longer side and turned the way
 * it was taken: BitmapFactory ignores the orientation a phone camera records.
 */
internal fun decodeSentPhoto(bytes: ByteArray, maxPx: Int): Bitmap? = try {
    val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, options)
    var sample = 1
    while (max(options.outWidth, options.outHeight) / sample > maxPx) sample *= 2
    options.inJustDecodeBounds = false
    options.inSampleSize = sample
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, options)?.let { turned(it, bytes) }
} catch (_: OutOfMemoryError) {
    null
}

private fun turned(bitmap: Bitmap, bytes: ByteArray): Bitmap {
    val orientation = runCatching {
        ExifInterface(ByteArrayInputStream(bytes))
            .getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)
    }.getOrDefault(ExifInterface.ORIENTATION_NORMAL)
    val matrix = Matrix()
    when (orientation) {
        ExifInterface.ORIENTATION_FLIP_HORIZONTAL -> matrix.setScale(-1f, 1f)
        ExifInterface.ORIENTATION_ROTATE_180 -> matrix.setRotate(180f)
        ExifInterface.ORIENTATION_FLIP_VERTICAL -> matrix.setScale(1f, -1f)
        ExifInterface.ORIENTATION_TRANSPOSE -> { matrix.setRotate(90f); matrix.postScale(-1f, 1f) }
        ExifInterface.ORIENTATION_ROTATE_90 -> matrix.setRotate(90f)
        ExifInterface.ORIENTATION_TRANSVERSE -> { matrix.setRotate(-90f); matrix.postScale(-1f, 1f) }
        ExifInterface.ORIENTATION_ROTATE_270 -> matrix.setRotate(-90f)
        else -> return bitmap
    }
    return Bitmap.createBitmap(bitmap, 0, 0, bitmap.width, bitmap.height, matrix, true)
}

@Composable
private fun rememberSentPhoto(
    originals: SentOriginals,
    key: SentOriginalKey,
    attachment: SentAttachment,
    maxPx: Int,
    attempt: Int,
): SentPhotoState {
    val state by produceState<SentPhotoState>(SentPhotoState.Loading, key, attachment.sha256, attempt) {
        value = SentPhotoState.Loading
        value = try {
            val bytes = originals.read(key, attachment)
            withContext(Dispatchers.Default) { decodeSentPhoto(bytes, maxPx) }
                ?.let { SentPhotoState.Shown(it.asImageBitmap()) }
                ?: SentPhotoState.Failed(SentOriginalError.UNREADABLE)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            SentPhotoState.Failed((e as? SentOriginalException)?.error ?: SentOriginalError.FAILED)
        }
    }
    return state
}

/**
 * A sent photo inside the conversation. The frame has one size whatever it
 * holds, so a photo that finishes loading does not move what is being read.
 */
@Composable
internal fun SentPhoto(
    originals: SentOriginals,
    key: SentOriginalKey,
    attachment: SentAttachment,
    onOpen: () -> Unit,
    onUnavailable: (SentOriginalError) -> Unit,
) {
    var attempt by remember(key) { mutableIntStateOf(0) }
    val state = rememberSentPhoto(originals, key, attachment, THUMBNAIL_MAX_PX, attempt)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    val tag = "chat.sent.photo.${key.messageId}.${key.position}"
    Box(
        Modifier
            .size(THUMBNAIL_SIZE)
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), shape),
        contentAlignment = Alignment.Center,
    ) {
        when (state) {
            SentPhotoState.Loading -> CircularProgressIndicator(
                color = DesignTokens.Colors.ink(CHAT_AREA),
                strokeWidth = SPINNER_STROKE,
                modifier = Modifier.size(SPINNER_SIZE).testTag("$tag.loading"),
            )

            is SentPhotoState.Shown -> Image(
                bitmap = state.image,
                contentDescription = "사진 크게 보기: " + attachment.filename,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .fillMaxSize()
                    .clickable(role = Role.Button, onClick = onOpen)
                    .testTag(tag),
            )

            is SentPhotoState.Failed -> {
                LaunchedEffect(state.error) {
                    if (state.error.isFinal) onUnavailable(state.error)
                }
                PhotoFailure(state.error, CHAT_AREA, "$tag.retry") { attempt++ }
            }
        }
    }
}

@Composable
private fun PhotoFailure(error: SentOriginalError, area: Area, retryTag: String, onRetry: () -> Unit) {
    Column(
        Modifier.padding(DesignTokens.Spacing.sm),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            error.message,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = DesignTokens.Colors.ink(area),
            textAlign = TextAlign.Center,
        )
        if (error.canRetry) Chip("다시 시도", tag = retryTag, onClick = onRetry)
    }
}

/** One sent photo over the whole screen; closing it uncovers the conversation where it was. */
@Composable
internal fun SentPhotoViewer(
    originals: SentOriginals,
    key: SentOriginalKey,
    attachment: SentAttachment,
    onClose: () -> Unit,
) {
    var attempt by remember(key) { mutableIntStateOf(0) }
    val state = rememberSentPhoto(originals, key, attachment, VIEWER_MAX_PX, attempt)
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier
                .fillMaxSize()
                .background(DesignTokens.Colors.surface(VIEWER_AREA))
                .safeDrawingPadding()
                .testTag("chat.photo.viewer"),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(DesignTokens.Spacing.lg),
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    attachment.filename,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                    color = DesignTokens.Colors.ink(VIEWER_AREA),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Chip("닫기", tag = "chat.photo.close", onClick = onClose)
            }
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                when (state) {
                    SentPhotoState.Loading -> CircularProgressIndicator(
                        color = DesignTokens.Colors.ink(VIEWER_AREA),
                        strokeWidth = SPINNER_STROKE,
                        modifier = Modifier.size(SPINNER_SIZE),
                    )

                    is SentPhotoState.Shown -> ZoomablePhoto(state.image, attachment.filename)
                    is SentPhotoState.Failed ->
                        PhotoFailure(state.error, VIEWER_AREA, "chat.photo.retry") { attempt++ }
                }
            }
        }
    }
}

@Composable
private fun ZoomablePhoto(image: ImageBitmap, filename: String) {
    var frame by remember { mutableStateOf(IntSize.Zero) }
    var zoom by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }

    fun moveTo(nextZoom: Float, nextOffset: Offset) {
        zoom = nextZoom.coerceIn(1f, MAX_ZOOM)
        val reachX = frame.width * (zoom - 1f) / 2f
        val reachY = frame.height * (zoom - 1f) / 2f
        offset = Offset(nextOffset.x.coerceIn(-reachX, reachX), nextOffset.y.coerceIn(-reachY, reachY))
    }

    val gestures = rememberTransformableState { zoomChange, panChange, _ ->
        moveTo(zoom * zoomChange, offset + panChange)
    }
    Image(
        bitmap = image,
        contentDescription = filename,
        contentScale = ContentScale.Fit,
        modifier = Modifier
            .fillMaxSize()
            .clipToBounds()
            .onSizeChanged { frame = it }
            .pointerInput(Unit) {
                detectTapGestures(onDoubleTap = { moveTo(if (zoom > 1f) 1f else DOUBLE_TAP_ZOOM, Offset.Zero) })
            }
            .transformable(gestures)
            .graphicsLayer(scaleX = zoom, scaleY = zoom, translationX = offset.x, translationY = offset.y)
            .testTag("chat.photo.full"),
    )
}
