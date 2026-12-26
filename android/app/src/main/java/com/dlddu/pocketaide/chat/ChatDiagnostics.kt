package com.dlddu.pocketaide.chat

import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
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
    val zone: String? = null,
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
    const val MY_BUBBLE = "my_bubble"
    const val QUEUED_BUBBLE = "queued_bubble"
    const val AVATAR = "avatar"
    const val LIST_END_BUTTON = "list_end_button"
}

/**
 * Where the pointer landed, measured against the bubble it landed on or near.
 *
 * The first round of this instrumentation recorded which layer saw the pointer
 * but not where, so it could not tell a tap that hit the copy chip from one
 * that hit the rule a few pixels above it or the gap a few pixels below the
 * bubble — three different faults that all read as "the copy button did
 * nothing". Only the bucket is recorded, never the coordinate.
 */
object ChatDiagnosticZone {
    const val TEXT = "text"
    const val RULE = "rule"
    const val CHIP = "chip"

    /** Inside the bubble but on none of its parts — its padding. */
    const val INSIDE = "inside"

    /** Below the bubble's bottom edge, within the touch slop. */
    const val BELOW_8DP = "below_8dp"
    const val BELOW_24DP = "below_24dp"

    /** On no bubble and not just under one. */
    const val OUTSIDE = "outside"
}

/** The two distances [chatZoneAt] sorts a miss below a bubble into. */
val ChatZoneNear: Dp = 8.dp
val ChatZoneFar: Dp = 24.dp

/**
 * Where one bubble's parts are, in the window's coordinates.
 *
 * A message bubble of the user's own has no rule and no chip, so those stay
 * null and no gesture can be sorted into a part the bubble does not have.
 */
data class ChatBubbleZones(
    val bubble: Rect,
    val text: Rect? = null,
    val rule: Rect? = null,
    val chip: Rect? = null,
)

/**
 * Sorts [point] into a zone against whichever bubble it is on, or under.
 *
 * Containment wins over proximity: a point inside a bubble is that bubble's,
 * and only a point on no bubble at all is measured against the nearest bubble
 * edge above it. The two thresholds are the distances that decide a near miss —
 * the touch slop, and the distance past which the gesture was never aimed here.
 */
fun chatZoneAt(zones: List<ChatBubbleZones>, point: Offset, nearPx: Float, farPx: Float): String {
    for (z in zones) {
        if (z.text?.contains(point) == true) return ChatDiagnosticZone.TEXT
        if (z.rule?.contains(point) == true) return ChatDiagnosticZone.RULE
        if (z.chip?.contains(point) == true) return ChatDiagnosticZone.CHIP
        if (z.bubble.contains(point)) return ChatDiagnosticZone.INSIDE
    }
    var nearest = Float.MAX_VALUE
    for (z in zones) {
        if (point.x < z.bubble.left || point.x > z.bubble.right) continue
        val below = point.y - z.bubble.bottom
        if (below >= 0f && below < nearest) nearest = below
    }
    return when {
        nearest <= nearPx -> ChatDiagnosticZone.BELOW_8DP
        nearest <= farPx -> ChatDiagnosticZone.BELOW_24DP
        else -> ChatDiagnosticZone.OUTSIDE
    }
}

/**
 * The bubbles on screen and where their parts are.
 *
 * Every probe reads this at pointer time rather than at composition time, so a
 * list that scrolled between the two is not answered from a stale frame. The
 * keys are the bubbles' own handles and nothing about the message: this holds
 * geometry, never content.
 */
class ChatBubbleZoneRegistry {
    private val entries = LinkedHashMap<Any, ChatBubbleZones>()

    fun put(key: Any, zones: ChatBubbleZones) {
        synchronized(entries) { entries[key] = zones }
    }

    fun remove(key: Any) {
        synchronized(entries) { entries.remove(key) }
    }

    fun zoneAt(point: Offset, nearPx: Float, farPx: Float): String {
        val snapshot = synchronized(entries) { entries.values.toList() }
        return chatZoneAt(snapshot, point, nearPx, farPx)
    }
}

/**
 * One bubble's entry in the registry, filled part by part as the layout
 * reports each one, so a bubble is never half-registered under a stale rect.
 */
class ChatBubbleZoneHandle(private val registry: ChatBubbleZoneRegistry) {
    private var zones = ChatBubbleZones(Rect.Zero)

    fun bubble(rect: Rect) = push(zones.copy(bubble = rect))

    fun text(rect: Rect) = push(zones.copy(text = rect))

    fun rule(rect: Rect) = push(zones.copy(rule = rect))

    fun chip(rect: Rect) = push(zones.copy(chip = rect))

    fun forget() = registry.remove(this)

    private fun push(next: ChatBubbleZones) {
        zones = next
        registry.put(this, next)
    }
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
        // One gesture now crosses six probed surfaces and can be a dozen
        // events, so a batch is a gesture or two rather than a handful.
        // HOLD_AT stays under the server's per-batch cap: a flush that sent
        // more than that would have its tail dropped without saying so.
        const val FLUSH_AT = 16
        const val HOLD_AT = 64
    }
}

/** The recorder in scope, so the screen's own functions keep their signatures. */
val LocalChatDiagnostics = staticCompositionLocalOf<ChatDiagnosticsRecorder> { NoChatDiagnostics }

/** The message list's viewport height, for the bubble-height bucket. */
val LocalChatViewportHeight = staticCompositionLocalOf { Dp.Unspecified }

/** Where the bubbles are, for the zone bucket. */
val LocalChatBubbleZones = staticCompositionLocalOf { ChatBubbleZoneRegistry() }

suspend fun ApiClient.postChatDiagnostics(events: List<ChatDiagnosticEvent>) {
    post(
        "/api/chat/diagnostics",
        ChatDiagnosticsPayload(events),
        ChatDiagnosticsPayload.serializer(),
        ChatDiagnosticsReceipt.serializer(),
    )
}

/**
 * Forgets what this user's screen recorded, so a trial starts from nothing.
 *
 * The chat screen calls this as it opens. The first round of this
 * instrumentation did not, and a buffer that had been filling since the last
 * trial pushed the beginning of the new one out of the cap before anybody
 * read it — the part that says where the gesture started is the first to go.
 */
suspend fun ApiClient.clearChatDiagnostics() = delete("/api/chat/diagnostics")
