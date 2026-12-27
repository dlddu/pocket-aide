package com.dlddu.pocketaide.chat

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens

// docs/design-system/tokens.md §6.2 — the chat tab's own area. There is no
// mockup for this surface for the same reason the task panel has none (user
// decision, 2026-11-18: build it from the design system and the requirements),
// so every value here is a token.
private val MONITOR_AREA = Area.AiChat
private val SPINNER_SIZE = 18.dp
private val SPINNER_STROKE = 2.dp
private const val MUTED_OPACITY = 0.55f
private val ROW_RADIUS = 8.dp

/**
 * One line at the top of the chat tab: what the separate monitor is doing and
 * what is waiting for it.
 *
 * The line is a read and a door. It never says the monitor is idle on evidence
 * it does not have: a monitor that did not answer is drawn as unobserved, and a
 * session with no separate monitor is drawn as having none — neither of which
 * looks like "nothing to do".
 */
@Composable
fun ChatMonitorSummaryLine(
    state: ChatMonitorUiState,
    onOpen: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    val summary = state.summary
    // Before the first answer there is nothing to say. A line that guessed
    // would be a line that is sometimes wrong for no gain.
    if (summary == null) {
        if (state.isLoading) return
        if (state.error == null) return
    }
    Row(
        modifier
            .fillMaxWidth()
            .clickable(enabled = summary is ChatMonitorSummary.Standing, onClick = onOpen)
            .padding(
                horizontal = DesignTokens.Spacing.md,
                vertical = DesignTokens.Spacing.xs,
            )
            .testTag("chat.monitor.summary"),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        StateDot(summary)
        Text(
            monitorSummaryText(summary, state.error),
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = if (state.error != null) {
                DesignTokens.StatusColors.failure()
            } else {
                ink.copy(alpha = MUTED_OPACITY)
            },
            modifier = Modifier.weight(1f).testTag("chat.monitor.summary.text"),
        )
        if (summary is ChatMonitorSummary.Standing) {
            Text(
                "자세히",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.monitor.summary.open"),
            )
        }
    }
}

/**
 * The sentence the summary line says.
 *
 * It is a function so a test can read it without drawing a screen, and so the
 * cases are decided in one place. [error] marks the reading as stale
 * rather than replacing it — the last answer is still the last thing known to
 * be true.
 */
fun monitorSummaryText(summary: ChatMonitorSummary?, error: ChatMonitorError?): String {
    val stale = if (error != null) " · 방금 읽기는 실패했어요" else ""
    return when (summary) {
        null -> error?.message ?: ""
        ChatMonitorSummary.NotPaired -> "이 대화에는 분리된 모니터가 없어요" + stale
        ChatMonitorSummary.Unobserved -> "모니터가 상태를 알려 주지 않아요 — 쉬는 중인지는 알 수 없어요" + stale
        is ChatMonitorSummary.Standing ->
            (if (summary.working) "모니터 실행 중" else "모니터 대기 중") + stale
    }
}

@Composable
private fun StateDot(summary: ChatMonitorSummary?) {
    val colour: Color = when (summary) {
        is ChatMonitorSummary.Standing -> when {
            summary.working -> DesignTokens.StatusColors.inProgress()
            else -> DesignTokens.StatusColors.success()
        }
        // Unobserved and unpaired are not states of the monitor's work, so they
        // get the muted ink rather than a status colour that would read as one.
        else -> DesignTokens.Colors.ink(MONITOR_AREA).copy(alpha = MUTED_OPACITY)
    }
    Box(
        Modifier
            .size(DesignTokens.Spacing.xs + DesignTokens.Spacing.xs)
            .clip(RoundedCornerShape(percent = 50))
            .background(colour)
            .testTag("chat.monitor.summary.dot"),
    )
}

/**
 * The monitor panel: what it is doing and what it has done in this run.
 *
 * Every activity row opens that turn's log —
 * which is the one gesture here that reaches the monitor's own conversation. The
 * panel itself reads nothing from it.
 */
@Composable
fun ChatMonitorPanel(
    state: ChatMonitorUiState,
    // Held by the caller so the reading position survives the panel closing and
    // a log opening on top of it.
    listState: LazyListState,
    onOpenLog: (String) -> Unit,
    onRetry: () -> Unit,
    // Turns the monitor's regular round on or off (platform AC-P5). The panel
    // never decides the next state from what it is drawing — it names the state
    // it wants — so a stale screen cannot toggle the round the wrong way.
    onSetRound: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    Column(
        modifier
            .fillMaxSize()
            .background(DesignTokens.Colors.surface(MONITOR_AREA))
            .testTag("chat.monitor.panel"),
    ) {
        Text(
            "분리된 모니터",
            style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd),
            color = ink,
            modifier = Modifier.padding(DesignTokens.Spacing.md).testTag("chat.monitor.panel.title"),
        )
        val view = state.view
        when {
            view == null && state.isLoading -> Centre {
                CircularProgressIndicator(
                    strokeWidth = SPINNER_STROKE,
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.size(SPINNER_SIZE).testTag("chat.monitor.loading"),
                )
            }

            view == null -> Centre {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        state.error?.message ?: "모니터 상태를 아직 읽지 못했어요.",
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = DesignTokens.StatusColors.failure(),
                        modifier = Modifier.testTag("chat.monitor.error"),
                    )
                    TextButton(onClick = onRetry, modifier = Modifier.testTag("chat.monitor.retry")) {
                        Text("다시 시도")
                    }
                }
            }

            !view.paired -> Centre {
                Text(
                    "이 대화에는 분리된 모니터가 없어요. 요청은 이 대화가 직접 처리해요.",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.monitor.unpaired"),
                )
            }

            else -> LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize().testTag("chat.monitor.list"),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(
                    horizontal = DesignTokens.Spacing.md,
                    vertical = DesignTokens.Spacing.xs,
                ),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.cardGap),
            ) {
                item { RoundRow(view, state.roundBusy, state.roundError, onSetRound) }
                item { LaneNote(view, state.error) }
                item {
                    SectionLabel(
                        "이번 실행에서 한 일",
                        view.activity?.turns?.size ?: 0,
                        view.activity?.truncated == true,
                        "chat.monitor.activity.label",
                    )
                }
                item { ActivityNote(view.activity) }
                items(view.activity?.turns.orEmpty(), key = { it.receipt }) { turn ->
                    ActivityRow(turn, onOpenLog)
                }
            }
        }
    }
}

/**
 * The monitor's regular round, and the switch for it.
 *
 * The switch is offered only when the platform actually answered what the round
 * is. For the unobserved case it is withheld on purpose: offering "켜기" over a
 * round that might already be running would make the button a guess.
 */
@Composable
private fun RoundRow(
    view: ChatMonitor,
    busy: Boolean,
    error: ChatMonitorRoundError?,
    onSetRound: (Boolean) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    val state = view.roundState()
    Column(
        Modifier
            .fillMaxWidth()
            .padding(vertical = DesignTokens.Spacing.xs)
            .testTag("chat.monitor.round"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            monitorRoundText(state),
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = if (state is ChatMonitorRoundState.On) ink else ink.copy(alpha = MUTED_OPACITY),
            modifier = Modifier.testTag("chat.monitor.round.state"),
        )
        when (state) {
            is ChatMonitorRoundState.On -> TextButton(
                onClick = { onSetRound(false) },
                enabled = !busy,
                modifier = Modifier.testTag("chat.monitor.round.off"),
            ) { Text("정기 확인 끄기") }

            ChatMonitorRoundState.Off -> TextButton(
                onClick = { onSetRound(true) },
                enabled = !busy,
                modifier = Modifier.testTag("chat.monitor.round.on"),
            ) { Text("정기 확인 켜기") }

            // No monitor, or nobody could ask: there is no state to switch to.
            else -> Unit
        }
        if (error != null) {
            Text(
                error.message,
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = DesignTokens.StatusColors.failure(),
                modifier = Modifier.testTag("chat.monitor.round.error"),
            )
        }
    }
}

/** What the monitor says about itself, including its not saying anything. */
@Composable
private fun LaneNote(view: ChatMonitor, error: ChatMonitorError?) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    val lane = view.lane
    val text = when {
        lane == null || !lane.observed ->
            "모니터가 상태를 알려 주지 않아요 — 쉬는 중이라는 뜻은 아니에요." +
                (lane?.unobserved?.takeIf { it.isNotBlank() }?.let { "\n($it)" } ?: "")
        lane.working -> "지금 무언가를 하고 있어요. 이번 실행에서 ${lane.finished}번 마쳤어요."
        else -> "지금은 쉬고 있어요. 이번 실행에서 ${lane.finished}번 마쳤어요."
    }
    Text(
        if (error == null) text else "$text\n방금 읽기는 실패해서, 위 내용은 마지막으로 읽은 상태예요.",
        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
        color = if (lane?.observed == true) ink else ink.copy(alpha = MUTED_OPACITY),
        modifier = Modifier.fillMaxWidth().testTag("chat.monitor.lane"),
    )
}

/**
 * The one thing the activity list must say for itself: it covers this run of the
 * monitor and nothing before it. An empty list after a restart is not a quiet
 * monitor, and this is what keeps a person from reading it as one.
 */
@Composable
private fun ActivityNote(activity: ChatMonitorActivity?) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    val text = when {
        activity == null || !activity.observed ->
            "모니터가 최근에 한 일을 알려 주지 않았어요."
        activity.turns.isEmpty() ->
            "이번 실행에서는 아직 한 일이 없어요. 모니터가 다시 시작하면 그 전 기록은 남지 않아요."
        else ->
            "모니터가 다시 시작하면 이 목록은 비워져요 — 지금 실행에서 한 일만 보여요."
    }
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = ink.copy(alpha = MUTED_OPACITY),
        modifier = Modifier.fillMaxWidth().testTag("chat.monitor.activity.scope"),
    )
}

/** One turn of this run of the monitor. */
@Composable
private fun ActivityRow(turn: ChatMonitorTurn, onOpenLog: (String) -> Unit) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(ROW_RADIUS))
            .clickable { onOpenLog(turn.receipt) }
            .padding(DesignTokens.Spacing.sm)
            .testTag("chat.monitor.turn.${turn.turn}"),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            monitorTurnText(turn),
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = if (turn.failed) DesignTokens.StatusColors.failure() else ink,
            modifier = Modifier.weight(1f).testTag("chat.monitor.turn.${turn.turn}.state"),
        )
    }
}

/** What one activity row says. */
fun monitorTurnText(turn: ChatMonitorTurn): String {
    val head = "${turn.turn}번째 회차"
    return when {
        turn.failed -> "$head · 잘 끝나지 못했어요 (${turn.status})"
        turn.ended -> "$head · 끝났어요"
        else -> "$head · 하고 있어요"
    }
}

@Composable
private fun SectionLabel(label: String, count: Int, truncated: Boolean, tag: String) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    Text(
        if (truncated) "$label $count+ (일부만 보여요)" else "$label $count",
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = ink.copy(alpha = MUTED_OPACITY),
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = DesignTokens.Spacing.sm)
            .testTag(tag),
    )
}

@Composable
private fun Centre(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { content() }
}
