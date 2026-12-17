package com.dlddu.pocketaide.chat

import android.provider.Settings
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.clearAndSetSemantics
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
 */
enum class ChatRailStage { Chat, List, Detail }

/**
 * 레일의 자리 계산. 화면을 그리지 않는 순수 함수라서 단위 테스트로 본다 —
 * 폭·이동량·보이는 칸이 어긋나면 에뮬레이터 없이도 잡힌다.
 */
object ChatRail {
    /** 한 칸 뒤. 첫 칸에서는 더 갈 곳이 없어 null 이다(뒤로 가기를 넘긴다). */
    fun back(stage: ChatRailStage): ChatRailStage? = when (stage) {
        ChatRailStage.Chat -> null
        ChatRailStage.List -> ChatRailStage.Chat
        ChatRailStage.Detail -> ChatRailStage.List
    }

    /** 한 칸 앞. 마지막 칸에서는 null 이다. */
    fun forward(stage: ChatRailStage): ChatRailStage? = when (stage) {
        ChatRailStage.Chat -> ChatRailStage.List
        ChatRailStage.List -> ChatRailStage.Detail
        ChatRailStage.Detail -> null
    }

    /**
     * 그 단계에서 **창 안에 실제로 보이는** 칸들.
     *
     * 좁은 창은 언제나 한 칸이다. 넓은 창은 두 칸이되, 대화와 상세가 함께 서는
     * 조합은 없다 — 레일에서 두 칸 떨어져 있기 때문이다.
     */
    fun visible(stage: ChatRailStage, wide: Boolean): Set<ChatRailStage> =
        if (!wide) {
            setOf(stage)
        } else {
            when (stage) {
                ChatRailStage.Chat -> setOf(ChatRailStage.Chat)
                ChatRailStage.List -> setOf(ChatRailStage.Chat, ChatRailStage.List)
                ChatRailStage.Detail -> setOf(ChatRailStage.List, ChatRailStage.Detail)
            }
        }

    /**
     * 한 칸의 폭. 넓은 창에서 대화는 ① 에서만 창 전체를 쓰고 그 뒤로는 절반이다.
     * 비율은 `split.ratio` 1:1 그대로다(2:3 은 쓰지 않는다 — 토큰 개정이 선결).
     */
    fun paneWidth(pane: ChatRailStage, stage: ChatRailStage, wide: Boolean, window: Dp): Dp = when {
        !wide -> window
        pane == ChatRailStage.Chat && stage == ChatRailStage.Chat -> window
        else -> window / 2
    }

    /**
     * 레일 전체를 왼쪽으로 미는 양(음수). 좁은 창은 한 칸씩, 넓은 창은 ③ 에서만
     * 절반 칸 밀린다 — ② 는 대화와 목록이 창을 꽉 채우므로 밀 필요가 없다.
     */
    fun offset(stage: ChatRailStage, wide: Boolean, window: Dp): Dp = when {
        // 첫 칸은 밀지 않는다. 곱셈으로 0 을 만들면 -0dp 가 나오는데, Dp 는 Float
        // 을 감싼 값 클래스라 같음 비교가 비트 단위다 — -0dp 와 0dp 가 서로
        // 다르다고 나온다.
        stage == ChatRailStage.Chat -> 0.dp
        !wide -> -(window * stage.ordinal.toFloat())
        stage == ChatRailStage.Detail -> -(window / 2)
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
    val step = stage.ordinal + 1
    return "${step}단계 ${chatRailName(stage)} · 보이는 칸 $names"
}

private fun chatRailName(stage: ChatRailStage): String = when (stage) {
    ChatRailStage.Chat -> "대화"
    ChatRailStage.List -> "작업 목록"
    ChatRailStage.Detail -> "작업 상세"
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

    Box(Modifier.fillMaxSize().clipToBounds().testTag("chat.rail")) {
        Row(Modifier.fillMaxHeight().offset(x = slide)) {
            RailPane(chatWidth, ChatRailStage.Chat in shown, chat)
            RailPane(listWidth, ChatRailStage.List in shown, list)
            RailPane(detailWidth, ChatRailStage.Detail in shown, detail)
        }
    }
}

/**
 * 한 칸. 칸 사이 구분선은 칸의 **폭 안쪽**에 둔다 — 밖에 두면 칸 폭의 합이
 * 창보다 1dp 씩 커져 직전 칸이 가장자리에 새어 보인다.
 *
 * 폭은 `requiredWidth` 로 못박는다. `Row` 는 무게 없는 칸을 **남은 자리**만큼의
 * 최대 폭으로 재므로, 그냥 `width` 를 쓰면 앞 칸들이 창을 다 쓴 뒤의 칸은 0dp 로
 * 눌려 사라진다 — 레일은 창보다 넓은 것이 당연하니 들어온 제약을 무시해야 한다.
 */
@Composable
private fun RailPane(width: Dp, onScreen: Boolean, content: @Composable () -> Unit) {
    Row(
        Modifier
            .requiredWidth(width)
            .fillMaxHeight()
            .then(if (onScreen) Modifier else Modifier.clearAndSetSemantics { }),
    ) {
        // 전환 도중에도 음수 폭이 되지 않게 — Modifier.width 는 음수를 거부한다.
        Box(Modifier.fillMaxHeight().width((width - DesignTokens.Split.rule).coerceAtLeast(0.dp))) { content() }
        Box(
            Modifier
                .fillMaxHeight()
                .width(DesignTokens.Split.rule)
                .background(DesignTokens.Colors.rule(Area.AiChat)),
        )
    }
}
