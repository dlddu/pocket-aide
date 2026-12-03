package com.dlddu.pocketaide.chat

import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.unit.Dp
import com.dlddu.pocketaide.api.ApiClient
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import java.security.MessageDigest
import java.security.SecureRandom

// Diagnostics for one reported fault: a tap or a long press on a long AI
// bubble does nothing, while the same gesture on a short one works. Telling
// those apart needs to know which layer of the screen saw the pointer, how far
// it travelled, and whether a handler ran — and none of the conversation.
//
// So nothing here carries message text, an address, the clipboard or a
// credential. Every field is either a word from a list the backend owns or a
// bucket; the one free-looking field, `target`, is a digest the device computes
// with a salt that never leaves the process, so two trials can be told to be
// about the same address without the address being recorded anywhere.

/** One thing the chat screen noticed. Mirrors backend chat.DiagnosticEvent. */
@Serializable
data class ChatDiagnosticEvent(
    val at: Long,
    val kind: String,
    val surface: String,
    @kotlinx.serialization.SerialName("bubble_height") val bubbleHeight: String? = null,
    val travel: String? = null,
    val duration: String? = null,
    val reason: String? = null,
    val streaming: Boolean? = null,
    val scrolling: Boolean? = null,
    val ok: Boolean? = null,
    val target: String? = null,
)

@Serializable
internal data class ChatDiagnosticsPayload(val events: List<ChatDiagnosticEvent>)

@Serializable
internal data class ChatDiagnosticsReceipt(val kept: Int = 0, val dropped: Int = 0)

object ChatDiagnosticKind {
    const val POINTER_DOWN = "pointer_down"
    const val POINTER_UP = "pointer_up"
    const val POINTER_CANCEL = "pointer_cancel"
    const val SELECTION_SHOWN = "selection_shown"
    const val SELECTION_GONE = "selection_gone"
    const val LINK_HANDLER = "link_handler"
    const val SYSTEM_OPEN = "system_open"
    const val COPY_HANDLER = "copy_handler"
}

object ChatDiagnosticSurface {
    const val LIST = "list"
    const val BUBBLE = "bubble"
    const val TEXT = "text"
    const val LINK = "link"
    const val CHIP = "chip"
}

/**
 * How tall the bubble under the finger is, against the list's own viewport —
 * the single thing that is supposed to differ between the working and the
 * failing case.
 */
fun chatBubbleHeightBucket(bubble: Dp, viewport: Dp): String = when {
    viewport.value <= 0f -> "none"
    bubble <= viewport -> "le_1vp"
    bubble <= viewport * 2 -> "1_2vp"
    else -> "gt_2vp"
}

/**
 * How far the pointer moved while it was down. The thresholds are the ones
 * that decide a gesture's fate: the touch slop a scroll needs to steal it, and
 * the distance past which Compose cancels a tap on a target this size
 * (`max(48dp, height)/2` from the press point).
 */
fun chatTravelBucket(travel: Dp): String = when {
    travel.value <= 8f -> "le_8dp"
    travel.value <= 24f -> "8_24dp"
    else -> "gt_24dp"
}

/** How long it was down — a long press has to outlast the first bucket. */
fun chatDurationBucket(millis: Long): String = when {
    millis <= 200 -> "le_200ms"
    millis <= 600 -> "200_600ms"
    else -> "gt_600ms"
}

/** What the screen records into. */
interface ChatDiagnosticsRecorder {
    fun record(event: ChatDiagnosticEvent)

    /** A salted digest of [uri], so the address itself is never recorded. */
    fun digest(uri: String): String
}

/** Records nothing — the default, so a screen without a recorder still runs. */
object NoChatDiagnostics : ChatDiagnosticsRecorder {
    override fun record(event: ChatDiagnosticEvent) = Unit
    override fun digest(uri: String): String = ""
}

/**
 * Holds events until there are enough to be worth one request, then sends
 * them. A failure drops the batch rather than retrying: these are notes about
 * a gesture, and a lost note is not worth a second request on a screen that is
 * already being polled.
 */
class ApiChatDiagnostics(
    private val api: ApiClient,
    private val scope: CoroutineScope,
    private val clock: () -> Long = System::currentTimeMillis,
    private val batchSize: Int = FLUSH_AT,
) : ChatDiagnosticsRecorder {
    private val pending = ArrayDeque<ChatDiagnosticEvent>()
    private val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }

    override fun record(event: ChatDiagnosticEvent) {
        val batch: List<ChatDiagnosticEvent>
        synchronized(pending) {
            pending.addLast(event)
            while (pending.size > HOLD_AT) pending.removeFirst()
            if (pending.size < batchSize) return
            batch = pending.toList()
            pending.clear()
        }
        send(batch)
    }

    /** Sends whatever is held, so the last gesture of a trial is not stuck. */
    fun flush() {
        val batch: List<ChatDiagnosticEvent>
        synchronized(pending) {
            if (pending.isEmpty()) return
            batch = pending.toList()
            pending.clear()
        }
        send(batch)
    }

    override fun digest(uri: String): String {
        val md = MessageDigest.getInstance("SHA-256")
        md.update(salt)
        md.update(uri.toByteArray(Charsets.UTF_8))
        return md.digest().take(4).joinToString("") { "%02x".format(it) }
    }

    fun now(): Long = clock()

    private fun send(batch: List<ChatDiagnosticEvent>) {
        scope.launch {
            try {
                api.postChatDiagnostics(batch)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // Dropped on purpose — see the class comment.
            }
        }
    }

    companion object {
        // One gesture is three or four events, so a handful of gestures go in
        // one request; holding more than this would keep notes the trial has
        // moved past.
        const val FLUSH_AT = 8
        const val HOLD_AT = 64
    }
}

/** The recorder in scope, so the screen's own functions keep their signatures. */
val LocalChatDiagnostics = staticCompositionLocalOf<ChatDiagnosticsRecorder> { NoChatDiagnostics }

/** The message list's viewport height, for the bubble-height bucket. */
val LocalChatViewportHeight = staticCompositionLocalOf { Dp.Unspecified }

suspend fun ApiClient.postChatDiagnostics(events: List<ChatDiagnosticEvent>) {
    post(
        "/api/chat/diagnostics",
        ChatDiagnosticsPayload(events),
        ChatDiagnosticsPayload.serializer(),
        ChatDiagnosticsReceipt.serializer(),
    )
}

/** Forgets what this user's screen recorded, so a trial starts from nothing. */
suspend fun ApiClient.clearChatDiagnostics() = delete("/api/chat/diagnostics")
