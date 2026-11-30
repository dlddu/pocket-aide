package com.dlddu.pocketaide.chat

import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.TextToolbar
import androidx.compose.ui.platform.TextToolbarStatus
import androidx.compose.ui.platform.UriHandler
import androidx.compose.ui.unit.Dp

/**
 * Watches a pointer without taking it.
 *
 * Every event is read on [PointerEventPass.Initial] and nothing is consumed,
 * so the gesture reaches whatever would normally handle it — the scroll, the
 * selection, the link, the chip — exactly as before. The probe only writes
 * down what it saw.
 *
 * Put one of these on each layer the touch has to cross (the list, the bubble,
 * the selectable text). The fault being chased is that a gesture on a long
 * bubble does nothing, and the layer where the `pointer_down` chain stops is
 * the answer: a down on the list and the bubble but not the text means the
 * touch never reached the text; a down on all three followed by
 * `pointer_cancel` with `gt_24dp` means it reached it and was cancelled.
 *
 * `pointer_cancel` is inferred from another node consuming the gesture, which
 * is what a scroll taking over looks like from here. It is a reading of the
 * stream, not a report from the handler that gave up.
 */
fun Modifier.chatDiagnosticPointer(
    surface: String,
    bubbleHeight: () -> String? = { null },
    scrolling: () -> Boolean? = { null },
    streaming: () -> Boolean? = { null },
): Modifier = composed {
    val diagnostics = LocalChatDiagnostics.current
    val density = LocalDensity.current
    pointerInput(surface) {
        awaitPointerEventScope {
            while (true) {
                var event = awaitPointerEvent(PointerEventPass.Initial)
                val start = event.changes.firstOrNull { it.pressed } ?: continue
                val startedAt = System.currentTimeMillis()
                val from = start.position
                var travelPx = 0f
                var taken = false
                diagnostics.record(
                    ChatDiagnosticEvent(
                        at = startedAt,
                        kind = ChatDiagnosticKind.POINTER_DOWN,
                        surface = surface,
                        bubbleHeight = bubbleHeight(),
                        scrolling = scrolling(),
                        streaming = streaming(),
                    ),
                )
                while (event.changes.any { it.pressed }) {
                    event = awaitPointerEvent(PointerEventPass.Initial)
                    val change = event.changes.firstOrNull() ?: break
                    travelPx = maxOf(travelPx, (change.position - from).getDistance())
                    if (change.isConsumed) taken = true
                }
                val travel = with(density) { travelPx.toDp() }
                diagnostics.record(
                    ChatDiagnosticEvent(
                        at = System.currentTimeMillis(),
                        kind = if (taken) ChatDiagnosticKind.POINTER_CANCEL else ChatDiagnosticKind.POINTER_UP,
                        surface = surface,
                        bubbleHeight = bubbleHeight(),
                        travel = chatTravelBucket(travel),
                        duration = chatDurationBucket(System.currentTimeMillis() - startedAt),
                    ),
                )
            }
        }
    }
}

/**
 * Notes that the selection toolbar appeared or went away.
 *
 * This is how "can the text be selected at all?" is observed without reaching
 * into the selection's internals and without touching what was selected: the
 * toolbar is what Compose shows once a selection exists, so its appearance is
 * the selection starting. The rectangle it is placed in and the callbacks are
 * passed straight through untouched — nothing about the selected text is read
 * or recorded.
 */
class RecordingTextToolbar(
    private val delegate: TextToolbar,
    private val diagnostics: ChatDiagnosticsRecorder,
    private val bubbleHeight: () -> String?,
) : TextToolbar {
    override val status: TextToolbarStatus get() = delegate.status

    override fun showMenu(
        rect: Rect,
        onCopyRequested: (() -> Unit)?,
        onPasteRequested: (() -> Unit)?,
        onCutRequested: (() -> Unit)?,
        onSelectAllRequested: (() -> Unit)?,
    ) {
        recordShown()
        delegate.showMenu(rect, onCopyRequested, onPasteRequested, onCutRequested, onSelectAllRequested)
    }

    // The six-argument overload has a default body that drops the autofill
    // option on its way to the five-argument one, so it is overridden too —
    // a probe must not take the autofill entry out of the toolbar.
    override fun showMenu(
        rect: Rect,
        onCopyRequested: (() -> Unit)?,
        onPasteRequested: (() -> Unit)?,
        onCutRequested: (() -> Unit)?,
        onSelectAllRequested: (() -> Unit)?,
        onAutofillRequested: (() -> Unit)?,
    ) {
        recordShown()
        delegate.showMenu(
            rect,
            onCopyRequested,
            onPasteRequested,
            onCutRequested,
            onSelectAllRequested,
            onAutofillRequested,
        )
    }

    private fun recordShown() {
        diagnostics.record(
            ChatDiagnosticEvent(
                at = System.currentTimeMillis(),
                kind = ChatDiagnosticKind.SELECTION_SHOWN,
                surface = ChatDiagnosticSurface.TEXT,
                bubbleHeight = bubbleHeight(),
            ),
        )
    }

    override fun hide() {
        diagnostics.record(
            ChatDiagnosticEvent(
                at = System.currentTimeMillis(),
                kind = ChatDiagnosticKind.SELECTION_GONE,
                surface = ChatDiagnosticSurface.TEXT,
            ),
        )
        delegate.hide()
    }
}

/**
 * Separates "the link's handler ran" from "the system opened it".
 *
 * Those are two different failures wearing the same face — a tap that never
 * reaches the link looks exactly like one that reaches it and then cannot find
 * a browser — and the report cannot tell them apart. The address is recorded
 * only as a salted digest, so the same address can be recognised across trials
 * without being stored.
 */
class RecordingUriHandler(
    private val delegate: UriHandler,
    private val diagnostics: ChatDiagnosticsRecorder,
) : UriHandler {
    override fun openUri(uri: String) {
        val target = diagnostics.digest(uri)
        diagnostics.record(
            ChatDiagnosticEvent(
                at = System.currentTimeMillis(),
                kind = ChatDiagnosticKind.LINK_HANDLER,
                surface = ChatDiagnosticSurface.LINK,
                target = target,
                ok = true,
            ),
        )
        try {
            delegate.openUri(uri)
            diagnostics.record(
                ChatDiagnosticEvent(
                    at = System.currentTimeMillis(),
                    kind = ChatDiagnosticKind.SYSTEM_OPEN,
                    surface = ChatDiagnosticSurface.LINK,
                    target = target,
                    ok = true,
                ),
            )
        } catch (e: Exception) {
            diagnostics.record(
                ChatDiagnosticEvent(
                    at = System.currentTimeMillis(),
                    kind = ChatDiagnosticKind.SYSTEM_OPEN,
                    surface = ChatDiagnosticSurface.LINK,
                    target = target,
                    ok = false,
                    // AndroidUriHandler turns the system having nothing to open
                    // the address with into an IllegalArgumentException wrapping
                    // ActivityNotFoundException, so the cause is what names it.
                    reason = when {
                        e is android.content.ActivityNotFoundException ||
                            e.cause is android.content.ActivityNotFoundException -> "activity_not_found"
                        e is SecurityException -> "security"
                        else -> "other"
                    },
                ),
            )
            throw e
        }
    }
}

/** The bucket for a bubble of [height] inside a viewport of [viewport]. */
internal fun chatBubbleBucketOrNull(height: Dp, viewport: Dp): String? {
    if (height == Dp.Unspecified || viewport == Dp.Unspecified) return null
    return chatBubbleHeightBucket(height, viewport)
}
