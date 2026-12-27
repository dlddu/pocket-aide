package com.dlddu.pocketaide.chat

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

// The buckets and the zone are the whole of what this instrumentation says, so
// a wrong boundary here is a diagnosis that points at the wrong place.
class ChatDiagnosticsTest {
    // One AI bubble at (100, 200)-(400, 500): text on top, a rule, then the
    // copy chip in the bottom-left — the arrangement the fault report is about.
    private val aiBubble = ChatBubbleZones(
        bubble = Rect(100f, 200f, 400f, 500f),
        text = Rect(116f, 216f, 384f, 440f),
        rule = Rect(116f, 450f, 384f, 451f),
        chip = Rect(116f, 460f, 180f, 484f),
    )

    private fun zone(x: Float, y: Float, zones: List<ChatBubbleZones> = listOf(aiBubble)) =
        chatZoneAt(zones, Offset(x, y), nearPx = 8f, farPx = 24f)

    @Test
    fun `a press on a part of the bubble is that part`() {
        assertEquals(ChatDiagnosticZone.TEXT, zone(200f, 300f))
        assertEquals(ChatDiagnosticZone.RULE, zone(200f, 450.5f))
        assertEquals(ChatDiagnosticZone.CHIP, zone(130f, 470f))
    }

    // A press that reaches the bubble but none of its parts is the bubble's
    // padding — the near miss that looks identical to a dead copy button.
    @Test
    fun `a press inside the bubble but on nothing is inside`() {
        assertEquals(ChatDiagnosticZone.INSIDE, zone(300f, 470f))
        assertEquals(ChatDiagnosticZone.INSIDE, zone(105f, 205f))
    }

    // Below the bubble the distance is what matters: within the touch slop the
    // press was aimed at the chip, past the cancel threshold it was not.
    @Test
    fun `a press under the bubble is bucketed by how far under`() {
        assertEquals(ChatDiagnosticZone.BELOW_8DP, zone(200f, 504f))
        assertEquals(ChatDiagnosticZone.BELOW_8DP, zone(200f, 508f))
        assertEquals(ChatDiagnosticZone.BELOW_24DP, zone(200f, 509f))
        assertEquals(ChatDiagnosticZone.BELOW_24DP, zone(200f, 524f))
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(200f, 525f))
    }

    // Beside or above a bubble is not "just under" one: only a press in the
    // bubble's own column is measured against its bottom edge.
    @Test
    fun `a press beside or above the bubble is outside`() {
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(50f, 504f))
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(450f, 504f))
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(200f, 150f))
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(200f, 300f, zones = emptyList()))
    }

    // With bubbles above and below, the press belongs to the one it is on, and
    // the gap between two is measured against the one above it.
    @Test
    fun `containment beats proximity and the nearest edge above wins`() {
        val below = ChatBubbleZones(bubble = Rect(100f, 520f, 400f, 700f), text = Rect(116f, 536f, 384f, 684f))
        val both = listOf(aiBubble, below)
        assertEquals(ChatDiagnosticZone.TEXT, zone(200f, 600f, both))
        assertEquals(ChatDiagnosticZone.BELOW_8DP, zone(200f, 505f, both))
        assertEquals(ChatDiagnosticZone.OUTSIDE, zone(200f, 800f, both))
    }

    // The registry answers from whatever is registered now: a bubble that left
    // the screen must not keep claiming presses where it used to be.
    @Test
    fun `the registry forgets a bubble that is gone`() {
        val registry = ChatBubbleZoneRegistry()
        val handle = ChatBubbleZoneHandle(registry)
        handle.bubble(aiBubble.bubble)
        handle.text(aiBubble.text!!)
        assertEquals(ChatDiagnosticZone.TEXT, registry.zoneAt(Offset(200f, 300f), 8f, 24f))
        handle.forget()
        assertEquals(ChatDiagnosticZone.OUTSIDE, registry.zoneAt(Offset(200f, 300f), 8f, 24f))
    }

    // A bubble of the user's own has no rule and no chip, so no press on it can
    // be reported as one — the control case has to stay a control case.
    @Test
    fun `a bubble without a rule or a chip never reports them`() {
        val mine = listOf(ChatBubbleZones(bubble = Rect(0f, 0f, 100f, 100f), text = Rect(10f, 10f, 90f, 90f)))
        assertEquals(ChatDiagnosticZone.TEXT, zone(50f, 50f, mine))
        assertEquals(ChatDiagnosticZone.INSIDE, zone(5f, 5f, mine))
    }

    // A tap below the last line maps to the final character in a text layout,
    // so testing the glyph boxes rather than the offset is what keeps a press
    // in the empty space under a link from being read as a press on it.
    @Test
    fun `a link is hit only where its own glyphs are`() {
        val boxes = (0..9).associateWith { Rect(it * 10f, 0f, it * 10f + 10f, 20f) }
        val ranges = listOf(3..6)
        val hit = { x: Float, y: Float ->
            chatLinkHitAt(ranges, length = 10, position = Offset(x, y)) { boxes.getValue(it) }
        }
        assertEquals(3..6, hit(35f, 10f))
        assertEquals(3..6, hit(65f, 10f))
        assertNull(hit(25f, 10f))
        assertNull(hit(75f, 10f))
        assertNull(hit(35f, 30f))
    }

    // A range that runs past the laid-out text is not read off the end: a
    // layout can be a frame behind the string it came from.
    @Test
    fun `a link range past the end of the layout is not read off the end`() {
        val hit = chatLinkHitAt(listOf(8..20), length = 10, position = Offset(85f, 10f)) {
            Rect(it * 10f, 0f, it * 10f + 10f, 20f)
        }
        assertEquals(8..20, hit)
        assertNull(chatLinkHitAt(listOf(12..20), length = 10, position = Offset(125f, 10f)) { Rect.Zero })
    }

    @Test
    fun `the bubble height bucket is measured against the viewport`() {
        assertEquals("le_1vp", chatBubbleHeightBucket(300.dp, 600.dp))
        assertEquals("le_1vp", chatBubbleHeightBucket(600.dp, 600.dp))
        assertEquals("1_2vp", chatBubbleHeightBucket(900.dp, 600.dp))
        assertEquals("gt_2vp", chatBubbleHeightBucket(1300.dp, 600.dp))
        assertEquals("none", chatBubbleHeightBucket(300.dp, 0.dp))
    }

    @Test
    fun `travel and duration buckets sit on the thresholds that decide a gesture`() {
        assertEquals("le_8dp", chatTravelBucket(8.dp))
        assertEquals("8_24dp", chatTravelBucket(9.dp))
        assertEquals("gt_24dp", chatTravelBucket(25.dp))
        assertEquals("le_200ms", chatDurationBucket(200))
        assertEquals("200_600ms", chatDurationBucket(600))
        assertEquals("gt_600ms", chatDurationBucket(601))
    }
}
