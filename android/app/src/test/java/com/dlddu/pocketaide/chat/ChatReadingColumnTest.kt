package com.dlddu.pocketaide.chat

import org.junit.Assert.assertEquals
import org.junit.Test

class ChatReadingColumnTest {
    private val narrow = ReadingBlocks(width = 400, tops = listOf(0, 1010, 1060), heights = listOf(1000, 40, 600))
    private val wide = ReadingBlocks(width = 800, tops = listOf(0, 510, 560), heights = listOf(500, 40, 300))

    @Test
    fun theSamePlaceIsFoundAtAnotherWidth() {
        assertEquals("긴 글의 한가운데", 250, wide.scrollFor(narrow.placeAt(500)))
        assertEquals("줄 수가 그대로인 블록", 520, wide.scrollFor(narrow.placeAt(1020)))
        assertEquals("마지막 블록의 절반", 710, wide.scrollFor(narrow.placeAt(1360)))
    }

    @Test
    fun comingBackToTheFirstWidthLandsExactlyWhereItWas() {
        for (scroll in 0..1660) {
            assertEquals(scroll, narrow.scrollFor(narrow.placeAt(scroll)))
        }
    }

    @Test
    fun theTopStaysTheTop() {
        assertEquals(0, wide.scrollFor(narrow.placeAt(0)))
    }

    @Test
    fun aBodyWithNothingInItStandsAtTheTop() {
        val empty = ReadingBlocks(width = 400, tops = emptyList(), heights = emptyList())
        assertEquals(0, empty.scrollFor(empty.placeAt(0)))
        assertEquals(0, empty.scrollFor(ReadingPlace(block = 3, fraction = 0.5f, width = 800)))
    }
}
