package com.dlddu.pocketaide.chat

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.PlainTextField
import com.dlddu.pocketaide.designsystem.components.Sheet
import com.dlddu.pocketaide.designsystem.components.SheetPrimaryButton

// docs/design-system/tokens.md §6.2 — the chat tab's area, like every other
// sheet this screen opens.
private val STOP_AREA = Area.AiChat
private val SPINNER_SIZE = 18.dp
private val SPINNER_STROKE = 2.dp
// 1dp 헤어라인은 이 탭의 다른 패널들과 같은 파일 지역 상수다(ChatTaskPanel 의
// CHIP_BORDER). 모서리는 토큰을 쓴다 — 이 줄들은 사람이 골라 누르는 카드다.
private val ROW_BORDER = 1.dp
private const val MUTED_OPACITY = 0.55f
private const val CONTENT_MAX_LINES = 3
private const val DRAFT_MAX_LINES = 4

/**
 * The picker a person opens to wind down **one** request of this conversation
 * (PRD-1 AC12).
 *
 * Two steps, and the first is the whole point: pick the request, *then* write
 * the words. A sheet that took the words first would have to guess which
 * request they were for, which is exactly the thing this path exists to stop
 * doing.
 *
 * Three readings stay apart here, and in each the reassuring one is wrong:
 *
 *  - **전달했어요 ≠ 멈췄어요.** A delivery is the running turn having been handed
 *    the words. Whether it winds down is that turn's own business, and the only
 *    thing that reports an ending is the request's own state.
 *  - **못 전했어요 ≠ 요청이 사라졌어요.** A refusal says where that request
 *    stands — finished, queued, or belonging to a session run that never came
 *    back — and the words go nowhere else.
 *  - **지목할 수 없어요 ≠ 끝났어요.** A request this server has no receipt for
 *    cannot be named at all, which is its own sentence.
 */
@Composable
fun ChatStopSheet(
    state: ChatRequestsUiState,
    stop: ChatStopUiState,
    pickedMessageId: Long,
    onPick: (Long) -> Unit,
    draft: String,
    onDraftChange: (String) -> Unit,
    onSend: () -> Unit,
    onRetry: () -> Unit,
    onClose: () -> Unit,
) {
    if (!state.open) return
    val ink = DesignTokens.Colors.ink(STOP_AREA)
    Sheet(area = STOP_AREA, onClose = onClose) {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(DesignTokens.Spacing.md)
                .testTag("chat.stop"),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
        ) {
            Text(
                "진행 중인 요청 그만두기",
                style = DesignTokens.Typography.style(DesignTokens.Typography.titleMd),
                color = ink,
                modifier = Modifier.testTag("chat.stop.title"),
            )
            when {
                state.isLoading -> CircularProgressIndicator(
                    strokeWidth = SPINNER_STROKE,
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.size(SPINNER_SIZE).testTag("chat.stop.loading"),
                )

                state.error != null -> {
                    Text(
                        state.error.message,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = DesignTokens.StatusColors.failure(),
                        modifier = Modifier.testTag("chat.stop.error"),
                    )
                    // A session with no such path stays that way; the other two
                    // are this read failing, which a retry can fix.
                    if (state.error != ChatRequestsError.UNSUPPORTED) {
                        TextButton(onClick = onRetry, modifier = Modifier.testTag("chat.stop.retry")) {
                            Text("다시 시도")
                        }
                    }
                }

                state.list != null -> {
                    val list = state.list
                    Text(
                        chatRequestsNote(list),
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = ink.copy(alpha = MUTED_OPACITY),
                        modifier = Modifier.testTag("chat.stop.note"),
                    )
                    list.requests.forEachIndexed { index, request ->
                        RequestRow(
                            request = request,
                            picked = request.messageId == pickedMessageId,
                            index = index,
                            onPick = { onPick(request.messageId) },
                        )
                    }
                    // The words are asked for only once a request is named, and
                    // only when that request can actually be told: a composer
                    // under a finished row would collect a sentence with
                    // nowhere to go.
                    val picked = list.requests.firstOrNull { it.messageId == pickedMessageId }
                    if (picked != null && picked.stoppable) {
                        val fieldShape = RoundedCornerShape(DesignTokens.Radius.cardLarge)
                        Box(
                            Modifier
                                .fillMaxWidth()
                                .clip(fieldShape)
                                .background(DesignTokens.Colors.card(STOP_AREA))
                                .border(ROW_BORDER, DesignTokens.Colors.rule(STOP_AREA), fieldShape)
                                .padding(
                                    horizontal = DesignTokens.Spacing.md,
                                    vertical = DesignTokens.Spacing.sm,
                                ),
                        ) {
                            PlainTextField(
                                value = draft,
                                onValueChange = onDraftChange,
                                placeholder = "이 요청에만 전할 말을 적어요",
                                textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
                                textColor = ink,
                                placeholderColor = ink.copy(alpha = MUTED_OPACITY),
                                maxLines = DRAFT_MAX_LINES,
                                keyboardOptions = KeyboardOptions(
                                    capitalization = KeyboardCapitalization.Sentences,
                                ),
                                modifier = Modifier.fillMaxWidth().testTag("chat.stop.input"),
                            )
                        }
                        SheetPrimaryButton(
                            area = STOP_AREA,
                            label = if (stop.isSending) "전하는 중…" else "이 요청에만 전하기",
                            enabled = !stop.isSending && draft.isNotBlank(),
                            tag = "chat.stop.send",
                            onClick = onSend,
                        )
                    }
                }
            }
            // The outcome of the last intent, below whatever the picker now
            // shows. A refusal is drawn here rather than as an error, because it
            // is an answer about one request and carries that request's state.
            stop.outcome?.let { outcome ->
                Text(
                    chatStopOutcomeText(outcome),
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                    color = if (outcome.delivery == ChatStopDelivery.REFUSED) {
                        DesignTokens.StatusColors.failure()
                    } else {
                        ink
                    },
                    modifier = Modifier.testTag("chat.stop.outcome"),
                )
            }
            stop.error?.let { error ->
                Text(
                    error.message,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                    color = DesignTokens.StatusColors.failure(),
                    modifier = Modifier.testTag("chat.stop.send.error"),
                )
            }
            TextButton(onClick = onClose, modifier = Modifier.testTag("chat.stop.close")) {
                Text("닫기")
            }
        }
    }
}

/**
 * One request's row.
 *
 * A row that cannot be told is not tappable, and [ChatInFlightRequest.stoppable]
 * is what decides that — the server derives it once, so a state this build has
 * never heard of is not offered as stoppable.
 */
@Composable
private fun RequestRow(
    request: ChatInFlightRequest,
    picked: Boolean,
    index: Int,
    onPick: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(STOP_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Column(
        Modifier
            .fillMaxWidth()
            .border(
                ROW_BORDER,
                if (picked) ink else DesignTokens.Colors.rule(STOP_AREA),
                shape,
            )
            .clickable(enabled = request.stoppable, role = Role.RadioButton, onClick = onPick)
            .padding(DesignTokens.Spacing.sm)
            .testTag("chat.stop.request.$index"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            request.content,
            style = DesignTokens.Typography.style(
                DesignTokens.Typography.body,
                if (picked) FontWeight.Bold else FontWeight.Normal,
            ),
            color = ink,
            maxLines = CONTENT_MAX_LINES,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.testTag("chat.stop.request.$index.content"),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
            Text(
                chatRequestStateText(request),
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = if (request.state == ChatRequestState.RUNNING) {
                    ink
                } else {
                    ink.copy(alpha = MUTED_OPACITY)
                },
                modifier = Modifier.weight(1f, fill = false).testTag("chat.stop.request.$index.state"),
            )
            if (request.seq > 0) {
                Text(
                    "${request.seq}번째 턴",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.stop.request.$index.seq"),
                )
            }
        }
    }
}
