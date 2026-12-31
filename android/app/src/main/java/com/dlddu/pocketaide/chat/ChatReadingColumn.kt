package com.dlddu.pocketaide.chat

import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.unit.Dp
import kotlin.math.roundToInt

/** 읽던 자리 — 픽셀이 아니라 「몇 번째 블록의 어디쯤」이다. [width] 는 그 자리를 잰 폭. */
internal data class ReadingPlace(val block: Int = 0, val fraction: Float = 0f, val width: Int = 0) {
    companion object {
        val Saver = listSaver<ReadingPlace, Any>(
            save = { listOf(it.block, it.fraction, it.width) },
            restore = { ReadingPlace(it[0] as Int, it[1] as Float, it[2] as Int) },
        )
    }
}

/** 한 폭에서 세로로 쌓인 블록들의 위쪽 끝과 높이(px). */
internal data class ReadingBlocks(val width: Int, val tops: List<Int>, val heights: List<Int>) {
    fun placeAt(scroll: Int): ReadingPlace {
        val block = tops.indexOfLast { it <= scroll }.coerceAtLeast(0)
        val height = heights.getOrElse(block) { 0 }
        val into = scroll - tops.getOrElse(block) { 0 }
        return ReadingPlace(block, if (height > 0) into.toFloat() / height else 0f, width)
    }

    fun scrollFor(place: ReadingPlace): Int {
        if (tops.isEmpty()) return 0
        val block = place.block.coerceIn(tops.indices)
        return tops[block] + (place.fraction * heights[block]).roundToInt()
    }
}

/**
 * 폭이 바뀌어도 읽던 자리를 지키는 세로 스크롤 본문.
 *
 * `ScrollState` 는 픽셀만 기억하는데, 폭이 두 배가 되면 줄바꿈이 달라져 같은
 * 픽셀이 다른 문장을 가리킨다. 넓은 폭에서 끝에 걸려 잘린 값은 되돌아와도
 * 돌아오지 않는다. 그래서 사람이 스크롤했을 때만 자리를 새로 적고, 폭이 바뀌면
 * 적어 둔 그 자리로 옮긴다.
 */
@Composable
internal fun ChatReadingColumn(
    spacing: Dp,
    contentPadding: PaddingValues,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val scroll = rememberScrollState()
    var place by rememberSaveable(stateSaver = ReadingPlace.Saver) { mutableStateOf(ReadingPlace()) }
    var blocks by remember { mutableStateOf<ReadingBlocks?>(null) }

    LaunchedEffect(scroll) {
        // 폭에 맞춰 우리가 옮겨 둔 값. 이 값에 그대로 있으면 사람은 움직이지
        // 않은 것이므로, 끝에 걸려 덜 간 자리로 [place] 를 덮어쓰지 않는다.
        var movedTo: Int? = null
        snapshotFlow { blocks to scroll.value }.collect { (now, at) ->
            if (now == null) return@collect
            if (place.width != 0 && now.width != place.width) {
                // `scrollTo` 는 사람의 드래그와 겹치면 취소 예외로 이 수집을 끝낸다.
                scroll.dispatchRawDelta((now.scrollFor(place) - at).toFloat())
                movedTo = scroll.value
                place = place.copy(width = now.width)
            } else if (at != movedTo) {
                movedTo = null
                place = now.placeAt(at)
            }
        }
    }

    Layout(
        content = content,
        modifier = modifier.verticalScroll(scroll).padding(contentPadding),
    ) { measurables, constraints ->
        val gap = spacing.roundToPx()
        val placeables = measurables.map { it.measure(constraints.copy(minWidth = 0, minHeight = 0)) }
        val tops = placeables.runningFold(0) { top, item -> top + item.height + gap }.dropLast(1)
        val height = placeables.sumOf { it.height } + gap * (placeables.size - 1).coerceAtLeast(0)
        blocks = ReadingBlocks(constraints.maxWidth, tops, placeables.map { it.height })
        layout(constraints.maxWidth, height.coerceAtLeast(constraints.minHeight)) {
            placeables.forEachIndexed { i, item -> item.placeRelative(0, tops[i]) }
        }
    }
}
