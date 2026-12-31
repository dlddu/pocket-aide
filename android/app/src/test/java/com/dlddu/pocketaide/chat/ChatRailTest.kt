package com.dlddu.pocketaide.chat

import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

// 레일의 자리 계산만 본다 — 그림을 그리지 않으므로 에뮬레이터가 필요 없다.
// 폭·이동량·보이는 칸이 서로 어긋나면(시안에서 실제로 20px 이 새어 보였다)
// 여기서 먼저 잡힌다.
class ChatRailTest {
    private val window = 820.dp

    @Test
    fun theRailStepsOneColumnAtATime() {
        for (wide in listOf(true, false)) {
            assertNull("첫 칸에서는 더 뒤가 없다", ChatRail.back(ChatRailStage.Chat, wide))
            assertEquals(ChatRailStage.Chat, ChatRail.back(ChatRailStage.List, wide))
            assertEquals(ChatRailStage.List, ChatRail.back(ChatRailStage.Detail, wide))

            assertEquals(ChatRailStage.List, ChatRail.forward(ChatRailStage.Chat, wide))
            assertEquals(ChatRailStage.Detail, ChatRail.forward(ChatRailStage.List, wide))
        }
    }

    @Test
    fun onlyAWideWindowHasAStepPastTheSplit() {
        assertEquals(ChatRailStage.DetailOnly, ChatRail.forward(ChatRailStage.Detail, wide = true))
        assertEquals(ChatRailStage.Detail, ChatRail.back(ChatRailStage.DetailOnly, wide = true))
        assertNull(ChatRail.forward(ChatRailStage.DetailOnly, wide = true))

        assertNull(ChatRail.forward(ChatRailStage.Detail, wide = false))
        assertEquals(ChatRailStage.List, ChatRail.back(ChatRailStage.DetailOnly, wide = false))
    }

    @Test
    fun theLastStageGivesTheDetailTheWholeWideWindow() {
        assertEquals(setOf(ChatRailStage.Detail), ChatRail.visible(ChatRailStage.DetailOnly, wide = true))
        assertEquals(
            window,
            ChatRail.paneWidth(ChatRailStage.Detail, ChatRailStage.DetailOnly, wide = true, window = window),
        )
        assertEquals("4단계 작업 상세만 · 보이는 칸 작업 상세", chatRailAnnouncement(ChatRailStage.DetailOnly, true))
        assertEquals("3단계 작업 상세 · 보이는 칸 작업 상세", chatRailAnnouncement(ChatRailStage.DetailOnly, false))
    }

    @Test
    fun aWideWindowShowsOneThenTwoColumns() {
        assertEquals(setOf(ChatRailStage.Chat), ChatRail.visible(ChatRailStage.Chat, wide = true))
        assertEquals(
            setOf(ChatRailStage.Chat, ChatRailStage.List),
            ChatRail.visible(ChatRailStage.List, wide = true),
        )
        assertEquals(
            setOf(ChatRailStage.List, ChatRailStage.Detail),
            ChatRail.visible(ChatRailStage.Detail, wide = true),
        )
    }

    @Test
    fun aNarrowWindowShowsExactlyOneColumn() {
        for (stage in ChatRailStage.entries) {
            val pane = ChatRail.settled(stage, wide = false)
            assertEquals("좁은 창은 한 칸만", setOf(pane), ChatRail.visible(stage, wide = false))
        }
    }

    // 반려된 조합은 어느 단계·어느 폭에서도 나오지 않아야 한다.
    @Test
    fun theConversationAndADetailNeverStandTogether() {
        for (wide in listOf(true, false)) {
            for (stage in ChatRailStage.entries) {
                val shown = ChatRail.visible(stage, wide)
                val both = ChatRailStage.Chat in shown && ChatRailStage.Detail in shown
                assertEquals("대화와 상세가 같이 서면 안 된다 (stage=$stage wide=$wide)", false, both)
            }
        }
    }

    @Test
    fun theConversationKeepsTheWholeWindowOnlyAtTheFirstStage() {
        assertEquals(
            window,
            ChatRail.paneWidth(ChatRailStage.Chat, ChatRailStage.Chat, wide = true, window = window),
        )
        assertEquals(
            window / 2,
            ChatRail.paneWidth(ChatRailStage.Chat, ChatRailStage.List, wide = true, window = window),
        )
        assertEquals(
            window / 2,
            ChatRail.paneWidth(ChatRailStage.Detail, ChatRailStage.Detail, wide = true, window = window),
        )
    }

    // 좁은 창에서는 어느 칸이든 창을 꽉 채운다 — 두 칸으로 나뉘지 않는다.
    @Test
    fun aNarrowWindowGivesEveryColumnTheWholeWidth() {
        val narrow = 393.dp
        for (pane in ChatRailStage.entries) {
            for (stage in ChatRailStage.entries) {
                assertEquals(narrow, ChatRail.paneWidth(pane, stage, wide = false, window = narrow))
            }
        }
    }

    // 보이는 칸의 폭 합이 창과 같아야 한다. 어긋나면 직전 칸이 가장자리에 샌다.
    @Test
    fun theVisibleColumnsFillTheWindowExactly() {
        for (wide in listOf(true, false)) {
            val w = if (wide) window else 393.dp
            for (stage in ChatRailStage.entries) {
                val sum = ChatRail.visible(stage, wide)
                    .map { ChatRail.paneWidth(it, stage, wide, w) }
                    .reduce { a, b -> a + b }
                assertEquals("보이는 칸의 합 (stage=$stage wide=$wide)", w, sum)
            }
        }
    }

    @Test
    fun theRailSlidesLeftAsTheStageAdvances() {
        assertEquals(0.dp, ChatRail.offset(ChatRailStage.Chat, wide = true, window = window))
        assertEquals(0.dp, ChatRail.offset(ChatRailStage.List, wide = true, window = window))
        assertEquals(-(window / 2), ChatRail.offset(ChatRailStage.Detail, wide = true, window = window))
        assertEquals(-window, ChatRail.offset(ChatRailStage.DetailOnly, wide = true, window = window))

        val narrow = 393.dp
        // 0dp 여야 한다 — -0dp 가 아니다. Dp 의 같음은 비트 단위라 둘이 다르다.
        assertEquals(0.dp, ChatRail.offset(ChatRailStage.Chat, wide = false, window = narrow))
        assertEquals(-narrow, ChatRail.offset(ChatRailStage.List, wide = false, window = narrow))
        assertEquals(-(narrow * 2f), ChatRail.offset(ChatRailStage.Detail, wide = false, window = narrow))
        assertEquals(-(narrow * 2f), ChatRail.offset(ChatRailStage.DetailOnly, wide = false, window = narrow))
    }

    // 창의 왼쪽 가장자리에 와야 하는 칸이 실제로 거기 오는지 — 앞 칸들의 폭 합에
    // 이동량을 더하면 0 이어야 한다.
    @Test
    fun theLeftmostVisibleColumnLandsOnTheWindowEdge() {
        for (wide in listOf(true, false)) {
            val w = if (wide) window else 393.dp
            for (stage in ChatRailStage.entries) {
                val first = ChatRail.visible(stage, wide).minBy { it.ordinal }
                val before = ChatRailStage.entries
                    .filter { it.ordinal < first.ordinal }
                    .map { ChatRail.paneWidth(it, stage, wide, w) }
                    .fold(0.dp) { a, b -> a + b }
                assertEquals(
                    "왼쪽 가장자리에 서는 칸 (stage=$stage wide=$wide)",
                    0.dp,
                    before + ChatRail.offset(stage, wide, w),
                )
            }
        }
    }

    // OS 설정이 앱의 값보다 언제나 우선한다 (tokens.md §9).
    @Test
    fun removingAnimationsMakesTheSlideInstant() {
        assertEquals(0, ChatRail.durationMillis(reduceMotion = true, base = 240))
        assertEquals(240, ChatRail.durationMillis(reduceMotion = false, base = 240))
    }
}
