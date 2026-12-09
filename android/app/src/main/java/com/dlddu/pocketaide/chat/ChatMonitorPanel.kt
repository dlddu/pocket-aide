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
private const val DOT_OPACITY = 0.14f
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
 * five cases are decided in one place. [error] marks the reading as stale
 * rather than replacing it — the last answer is still the last thing known to
 * be true.
 */
fun monitorSummaryText(summary: ChatMonitorSummary?, error: ChatMonitorError?): String {
    val stale = if (error != null) " · 방금 읽기는 실패했어요" else ""
    return when (summary) {
        null -> error?.message ?: ""
        ChatMonitorSummary.NotPaired -> "이 대화에는 분리된 모니터가 없어요" + stale
        ChatMonitorSummary.Unobserved -> "모니터가 상태를 알려 주지 않아요 — 쉬는 중인지는 알 수 없어요" + stale
        is ChatMonitorSummary.Standing -> {
            val head = if (summary.working) "모니터 실행 중" else "모니터 대기 중"
            val parts = mutableListOf(head)
            if (summary.running > 0) parts += "처리 중 ${summary.running}건"
            if (summary.waiting > 0) parts += "대기 ${summary.waiting}건"
            if (summary.attention > 0) parts += "확인 필요 ${summary.attention}건"
            if (summary.ended > 0) parts += "회차 끝남 ${summary.ended}건"
            if (parts.size == 1) parts += "맡긴 요청 없음"
            parts.joinToString(" · ") + stale
        }
    }
}

@Composable
private fun StateDot(summary: ChatMonitorSummary?) {
    val colour: Color = when (summary) {
        is ChatMonitorSummary.Standing -> when {
            summary.attention > 0 -> DesignTokens.StatusColors.failure()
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
 * The monitor panel: what it is doing, what is still owed to it, and what it has
 * done in this run.
 *
 * Every row that has a turn of the monitor behind it opens that turn's log —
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
    onOpenTask: (String) -> Unit,
    onRetry: () -> Unit,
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
                item { LaneNote(view, state.error) }
                item { SectionLabel("맡긴 요청", view.requests.size, view.truncated, "chat.monitor.requests.label") }
                if (view.requests.isEmpty()) {
                    item { Muted("지금 모니터에 맡겨 둔 요청이 없어요.", "chat.monitor.requests.empty") }
                }
                items(view.requests, key = { it.turnId }) { request ->
                    RequestRow(request, view.turnOf(request), onOpenLog, onOpenTask)
                }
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

/** One request handed to the monitor, and what became of it. */
@Composable
private fun RequestRow(
    request: ChatMonitorRequest,
    turn: ChatMonitorTurn?,
    onOpenLog: (String) -> Unit,
    onOpenTask: (String) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(MONITOR_AREA)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(ROW_RADIUS))
            .background(ink.copy(alpha = DOT_OPACITY * 0.4f))
            .padding(DesignTokens.Spacing.sm)
            .testTag("chat.monitor.request.${request.turnId}"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            monitorRequestText(request),
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = when {
                request.lost || request.unobserved -> DesignTokens.StatusColors.failure()
                else -> ink
            },
            modifier = Modifier.testTag("chat.monitor.request.${request.turnId}.state"),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
            TextButton(
                onClick = { onOpenTask(request.taskId) },
                modifier = Modifier.testTag("chat.monitor.request.${request.turnId}.task"),
            ) {
                Text("담당 작업 보기")
            }
            // Only a request whose prompt actually became a turn of the monitor
            // has a log. Offering the tap without one would open an empty sheet
            // — or worse, somebody else's turn.
            if (turn != null) {
                TextButton(
                    onClick = { onOpenLog(turn.receipt) },
                    modifier = Modifier.testTag("chat.monitor.request.${request.turnId}.log"),
                ) {
                    Text("회차 기록 보기")
                }
            }
        }
    }
}

/**
 * What one handed-over request's row says.
 *
 * Separate from the composable so the wording of the three readings can be
 * tested directly: these are the sentences that must not turn a lost prompt or
 * an unasked row into progress.
 */
fun monitorRequestText(request: ChatMonitorRequest): String {
    val task = request.taskId.ifBlank { "작업" }
    val retry = if (request.attempts > 1) " · ${request.attempts}번째 시도" else ""
    return when {
        request.lost ->
            "$task · 모니터가 다시 시작해서 넘긴 말이 사라졌어요 — 요청은 그대로 남아 다음에 다시 전해져요$retry"
        request.unobserved ->
            "$task · 모니터에 물어보지 못해 지금 어떤 상태인지 알 수 없어요$retry"
        request.outcome == ChatMonitorOutcome.WAITING ->
            "$task · 아직 모니터가 가져가지 않았어요$retry"
        // Checked before the turn number: a turn that has ended still carries
        // its number, and "처리하고 있어요" for it was the wrong sentence.
        request.turnEnded -> {
            val which = if (request.turn > 0) "${request.turn}번째 회차에서" else "한 회차에서"
            "$task · 모니터가 $which 받아 갔고 그 회차는 끝났어요 — 이 줄은 다음 요청을 보낼 때 정리돼요$retry"
        }
        request.turn > 0 ->
            "$task · 모니터가 ${request.turn}번째 회차로 처리하고 있어요$retry"
        else ->
            "$task · 모니터가 받아 뒀어요$retry"
    }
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
private fun Muted(text: String, tag: String) {
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
        color = DesignTokens.Colors.ink(MONITOR_AREA).copy(alpha = MUTED_OPACITY),
        modifier = Modifier.fillMaxWidth().testTag(tag),
    )
}

@Composable
private fun Centre(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { content() }
}

/** The outcome words the platform sends. Keep in step with `ChatMonitor`'s backend. */
object ChatMonitorOutcome {
    const val WAITING = "waiting"

    /**
     * The lane's own words for a receipt whose turn is no longer live in the
     * current run. Kept in step with dlddu/session-platform
     * `data-plane/cmd/agent/turn_ticket.go` (done, absent, expired); any other
     * word still reads as the monitor holding the prompt.
     */
    val TURN_ENDED = setOf("done", "absent", "expired")
}
