package com.dlddu.pocketaide.chat

import android.provider.Settings
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens

/**
 * 채팅 탭의 세 화면이 놓인 **한 줄의 레일** 위에서 창이 서 있는 자리.
 *
 * 레일의 순서는 고정이다 — 대화 · 작업 목록 · 작업 상세. 단계가 나아가면 창이
 * 오른쪽으로 밀리고(왼쪽 칸이 빠지고 오른쪽 칸이 들어온다), 뒤로 가면 반대로
 * 되돌아온다. 그래서 대화와 상세는 두 칸 떨어져 있어 같은 화면에 서지 않는다.
 *
 * [DetailOnly] 는 칸이 아니라 단계다 — 넓은 창에서 목록까지 밀어내고 상세 칸
 * 하나만 남긴다. 좁은 창의 상세는 이미 창 전체라 둘이 같은 자리다([ChatRail.settled]).
 */
enum class ChatRailStage { Chat, List, Detail, DetailOnly }

/**
 * 레일의 자리 계산. 화면을 그리지 않는 순수 함수라서 단위 테스트로 본다 —
 * 폭·이동량·보이는 칸이 어긋나면 에뮬레이터 없이도 잡힌다.
 */
object ChatRail {
    /**
     * 그 폭에서 실제로 서는 단계. 상세만 보던 창이 좁아지면 그냥 상세다 — 그러지
     * 않으면 좁은 창에서 뒤로를 한 번 눌러도 화면이 그대로인 헛걸음이 생긴다.
     */
    fun settled(stage: ChatRailStage, wide: Boolean): ChatRailStage =
        if (!wide && stage == ChatRailStage.DetailOnly) ChatRailStage.Detail else stage

    /** 한 단계 뒤. 첫 칸에서는 더 갈 곳이 없어 null 이다(뒤로 가기를 넘긴다). */
    fun back(stage: ChatRailStage, wide: Boolean): ChatRailStage? = when (settled(stage, wide)) {
        ChatRailStage.Chat -> null
        ChatRailStage.List -> ChatRailStage.Chat
        ChatRailStage.Detail -> ChatRailStage.List
        ChatRailStage.DetailOnly -> ChatRailStage.Detail
    }

    /** 한 단계 앞. 마지막에서는 null 이다. */
    fun forward(stage: ChatRailStage, wide: Boolean): ChatRailStage? = when (settled(stage, wide)) {
        ChatRailStage.Chat -> ChatRailStage.List
        ChatRailStage.List -> ChatRailStage.Detail
        ChatRailStage.Detail -> if (wide) ChatRailStage.DetailOnly else null
        ChatRailStage.DetailOnly -> null
    }

    /**
     * 그 단계에서 **창 안에 실제로 보이는** 칸들.
     *
     * 좁은 창은 언제나 한 칸이다. 넓은 창은 양 끝 단계만 한 칸이고 그 사이는 두
     * 칸이되, 대화와 상세가 함께 서는 조합은 없다 — 두 칸 떨어져 있기 때문이다.
     */
    fun visible(stage: ChatRailStage, wide: Boolean): Set<ChatRailStage> =
        if (!wide) {
            setOf(settled(stage, wide))
        } else {
            when (stage) {
                ChatRailStage.Chat -> setOf(ChatRailStage.Chat)
                ChatRailStage.List -> setOf(ChatRailStage.Chat, ChatRailStage.List)
                ChatRailStage.Detail -> setOf(ChatRailStage.List, ChatRailStage.Detail)
                ChatRailStage.DetailOnly -> setOf(ChatRailStage.Detail)
            }
        }

    /**
     * 한 칸의 폭. 넓은 창에서 대화는 ① 에서만, 상세는 ④ 에서만 창 전체를 쓰고
     * 나머지는 절반이다. 목록은 ④ 에서 밀려나도 절반 폭 그대로라 다시 재지 않는다.
     * 비율은 `split.ratio` 1:1 그대로다(2:3 은 쓰지 않는다 — 토큰 개정이 선결).
     */
    fun paneWidth(pane: ChatRailStage, stage: ChatRailStage, wide: Boolean, window: Dp): Dp = when {
        !wide -> window
        pane == ChatRailStage.Chat && stage == ChatRailStage.Chat -> window
        pane == ChatRailStage.Detail && stage == ChatRailStage.DetailOnly -> window
        else -> window / 2
    }

    /**
     * 레일 전체를 왼쪽으로 미는 양(음수). 좁은 창은 한 칸씩, 넓은 창은 ③ 부터
     * 절반씩 밀린다 — ② 는 대화와 목록이 창을 꽉 채우므로 밀 필요가 없다.
     */
    fun offset(stage: ChatRailStage, wide: Boolean, window: Dp): Dp = when {
        // 첫 칸은 밀지 않는다. 곱셈으로 0 을 만들면 -0dp 가 나오는데, Dp 는 Float
        // 을 감싼 값 클래스라 같음 비교가 비트 단위다 — -0dp 와 0dp 가 서로
        // 다르다고 나온다.
        stage == ChatRailStage.Chat -> 0.dp
        !wide -> -(window * settled(stage, wide).ordinal.toFloat())
        stage == ChatRailStage.Detail -> -(window / 2)
        stage == ChatRailStage.DetailOnly -> -window
        else -> 0.dp
    }

    /**
     * 전환 길이. OS 가 움직임을 줄이라고 하면 0 이고, 그 설정이 앱의 값보다
     * 언제나 우선한다(tokens.md §9). 0 이어도 도착 상태와 포커스는 같다.
     */
    fun durationMillis(
        reduceMotion: Boolean,
        base: Int = DesignTokens.Motion.slideDurationMillis,
    ): Int = if (reduceMotion) 0 else base
}

/** 단계가 바뀔 때 보조기술에 읽어 줄 한 줄. */
internal fun chatRailAnnouncement(stage: ChatRailStage, wide: Boolean): String {
    val names = ChatRail.visible(stage, wide)
        .sortedBy { it.ordinal }
        .joinToString(", ") { chatRailName(it) }
    val standing = ChatRail.settled(stage, wide)
    val step = standing.ordinal + 1
    return "${step}단계 ${chatRailName(standing)} · 보이는 칸 $names"
}

private fun chatRailName(stage: ChatRailStage): String = when (stage) {
    ChatRailStage.Chat -> "대화"
    ChatRailStage.List -> "작업 목록"
    ChatRailStage.Detail -> "작업 상세"
    ChatRailStage.DetailOnly -> "작업 상세만"
}

/**
 * OS 의 「애니메이션 제거」가 켜져 있는가. 접근성 설정에서 끄면 전역 애니메이션
 * 배율이 0 이 되는데, 안드로이드에서 `prefers-reduced-motion` 에 해당하는 신호가
 * 이것이다.
 */
@Composable
internal fun rememberReduceMotion(): Boolean {
    val resolver = LocalContext.current.contentResolver
    return remember(resolver) {
        Settings.Global.getFloat(resolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
    }
}

/**
 * 세 칸을 한 줄에 놓고 창을 미는 레일.
 *
 * 칸은 **셋 다 조립해 둔다** — 나가는 칸이 미끄러져 나가는 것이 보여야 하기
 * 때문이다. 대신 창 밖에 있는 칸은 보조기술에서 빼, 화면에 없는 것을 읽지
 * 않게 한다.
 */
@Composable
internal fun ChatRailPanes(
    stage: ChatRailStage,
    wide: Boolean,
    window: Dp,
    reduceMotion: Boolean,
    chat: @Composable () -> Unit,
    list: @Composable () -> Unit,
    detail: @Composable () -> Unit,
) {
    val millis = ChatRail.durationMillis(reduceMotion)
    val spec = tween<Dp>(durationMillis = millis, easing = DesignTokens.Motion.slideEasing)
    val shown = ChatRail.visible(stage, wide)

    val slide by animateDpAsState(
        targetValue = ChatRail.offset(stage, wide, window),
        animationSpec = spec,
        label = "chat.rail.offset",
    )
    val chatWidth by animateDpAsState(
        targetValue = ChatRail.paneWidth(ChatRailStage.Chat, stage, wide, window),
        animationSpec = spec,
        label = "chat.rail.chatWidth",
    )
    val listWidth by animateDpAsState(
        targetValue = ChatRail.paneWidth(ChatRailStage.List, stage, wide, window),
        animationSpec = spec,
        label = "chat.rail.listWidth",
    )
    val detailWidth by animateDpAsState(
        targetValue = ChatRail.paneWidth(ChatRailStage.Detail, stage, wide, window),
        animationSpec = spec,
        label = "chat.rail.detailWidth",
    )

    val widths = listOf(chatWidth, listWidth, detailWidth)
    val panes = listOf<@Composable () -> Unit>(
        { RailPane(ChatRailStage.Chat in shown, chat) },
        { RailPane(ChatRailStage.List in shown, list) },
        { RailPane(ChatRailStage.Detail in shown, detail) },
    )
    // 칸을 놓는 일은 직접 한다. `Row` 에 맡기면 창을 넘어서는 칸이 두 번 눌린다:
    // 자식의 폭이 **남은 자리**로 줄여 잡히고(0 이 되기도 한다), 그렇게 좁아진
    // 자리 위에 원래 크기의 내용이 **가운데 정렬**되어 반쯤 왼쪽으로 끌려온다.
    // 그러면 칸이 서로 겹쳐, 아래 칸을 누르려 해도 위 칸이 받아 버린다.
    // 여기서는 `ChatRail` 이 계산한 폭과 자리를 그대로 쓴다.
    Layout(
        contents = panes,
        modifier = Modifier.fillMaxSize().clipToBounds().testTag("chat.rail"),
    ) { measured, constraints ->
        // 레일이 서는 자리는 언제나 높이가 정해진 상자다(탭의 본문 칸).
        val height = constraints.maxHeight
        // 폭을 따로 반올림해 더하면 홀수 픽셀 창에서 합이 1px 어긋나 밀려난 칸의
        // 구분선이 가장자리에 샌다. 칸의 경계를 먼저 픽셀로 정하고 폭은 그 차로 둔다.
        val edges = widths.runningFold(slide) { edge, width -> edge + width }.map { it.roundToPx() }
        val placed = measured.mapIndexed { i, pane ->
            val width = (edges[i + 1] - edges[i]).coerceAtLeast(0)
            pane.map { it.measure(Constraints.fixed(width, height)) }
        }
        layout(constraints.maxWidth, height) {
            placed.forEachIndexed { i, pane ->
                pane.forEach { it.place(edges[i], 0) }
            }
        }
    }
}

/**
 * 한 칸. 폭은 레일이 정해 주므로(제약이 꽉 찬 채로 들어온다) 여기서는 나누기만
 * 한다. 칸 사이 구분선은 칸의 **폭 안쪽**에 둔다 — 밖에 두면 칸 폭의 합이 창보다
 * 1dp 씩 커져 직전 칸이 가장자리에 새어 보인다.
 */
@Composable
private fun RailPane(onScreen: Boolean, content: @Composable () -> Unit) {
    Row(if (onScreen) Modifier else Modifier.clearAndSetSemantics { }) {
        Box(Modifier.fillMaxHeight().weight(1f)) { content() }
        Box(
            Modifier
                .fillMaxHeight()
                .width(DesignTokens.Split.rule)
                .background(DesignTokens.Colors.rule(Area.AiChat)),
        )
    }
}
