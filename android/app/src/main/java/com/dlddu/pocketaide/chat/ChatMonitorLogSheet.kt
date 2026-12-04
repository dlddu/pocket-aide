package com.dlddu.pocketaide.chat

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.Sheet

// docs/design-system/tokens.md §6.2 — the chat tab's area, like the panel that
// opens this.
private val LOG_AREA = Area.AiChat
private val SPINNER_SIZE = 18.dp
private val SPINNER_STROKE = 2.dp
private const val MUTED_OPACITY = 0.55f

/**
 * One turn of the monitor, as a person opened it from the panel.
 *
 * A sheet in both layouts, because this is a step out of whatever was being
 * looked at rather than a place of its own — closing it puts the person back
 * where they were, with the panel's reading position and the composer's draft
 * untouched.
 *
 * What it shows is the monitor's own account of that turn and how it ended. It
 * does not restate the task: the task is the panel's row and the task detail's
 * job, and a second account of one turn beside the first would leave a person
 * with no way to tell which is right when they differ.
 */
@Composable
fun ChatMonitorLogSheet(
    state: ChatMonitorLogUiState,
    onClose: () -> Unit,
    onRetry: () -> Unit,
) {
    if (state.receipt == null) return
    val ink = DesignTokens.Colors.ink(LOG_AREA)
    Sheet(area = LOG_AREA, onClose = onClose) {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(DesignTokens.Spacing.md)
                .testTag("chat.monitor.log"),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
        ) {
            Text(
                monitorLogTitle(state),
                style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd),
                color = ink,
                modifier = Modifier.testTag("chat.monitor.log.title"),
            )
            when {
                state.isLoading -> CircularProgressIndicator(
                    strokeWidth = SPINNER_STROKE,
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.size(SPINNER_SIZE).testTag("chat.monitor.log.loading"),
                )

                state.error != null -> {
                    Text(
                        state.error.message,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = DesignTokens.StatusColors.failure(),
                        modifier = Modifier.testTag("chat.monitor.log.error"),
                    )
                    // A record that is gone stays gone; retrying would only ask
                    // the same question again. The other three are this read
                    // failing, which a retry can fix.
                    if (state.error != ChatMonitorLogError.GONE) {
                        TextButton(
                            onClick = onRetry,
                            modifier = Modifier.testTag("chat.monitor.log.retry"),
                        ) { Text("다시 시도") }
                    }
                }

                state.log != null -> {
                    val log = state.log
                    Text(
                        monitorLogStateText(log),
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = if (log.failed) {
                            DesignTokens.StatusColors.failure()
                        } else {
                            ink.copy(alpha = MUTED_OPACITY)
                        },
                        modifier = Modifier.testTag("chat.monitor.log.state"),
                    )
                    // What the monitor did, before what it finally said. The
                    // note above the rows is what keeps an unrecorded turn from
                    // reading as a quiet one.
                    Text(
                        monitorStepsNote(log),
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = ink.copy(alpha = MUTED_OPACITY),
                        modifier = Modifier.testTag("chat.monitor.log.steps.note"),
                    )
                    log.steps.forEachIndexed { index, step ->
                        val said = monitorStepText(step)
                        if (said.isNotEmpty()) {
                            Text(
                                said,
                                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                                color = when {
                                    step.kind == ChatMonitorStepKind.TOOL &&
                                        step.status == ChatMonitorToolStatus.FAILED ->
                                        DesignTokens.StatusColors.failure()
                                    // A tool row is drawn quieter than the
                                    // monitor's own words: the words are what a
                                    // person reads, the tool is context.
                                    step.kind == ChatMonitorStepKind.TOOL ->
                                        ink.copy(alpha = MUTED_OPACITY)
                                    else -> ink
                                },
                                modifier = Modifier.testTag("chat.monitor.log.step.$index"),
                            )
                        }
                    }
                    Text(
                        log.answer.ifBlank { "이 회차에서 모니터가 남긴 말이 아직 없어요." },
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = if (log.answer.isBlank()) ink.copy(alpha = MUTED_OPACITY) else ink,
                        modifier = Modifier.testTag("chat.monitor.log.answer"),
                    )
                }
            }
            TextButton(onClick = onClose, modifier = Modifier.testTag("chat.monitor.log.close")) {
                Text("닫기")
            }
        }
    }
}

/** The sheet's title: which turn this is, by the number the panel showed. */
fun monitorLogTitle(state: ChatMonitorLogUiState): String {
    val turn = state.log?.turn ?: 0
    return if (turn > 0) "모니터 ${turn}번째 회차" else "모니터 회차 기록"
}

/**
 * How the turn stands, in one line.
 *
 * A turn that has not ended says so — showing a running turn's words without
 * that would present a snapshot as the monitor's final word.
 */
fun monitorLogStateText(log: ChatMonitorLog): String = when {
    log.failed -> "잘 끝나지 못했어요 (${log.status})"
    log.ended -> "끝났어요"
    log.partial -> "아직 하고 있어요 — 지금까지 남긴 말이에요"
    else -> "진행 중이에요"
}
