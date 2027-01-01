package com.dlddu.pocketaide.sessions

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.PlainTextField
import com.dlddu.pocketaide.designsystem.components.Sheet
import com.dlddu.pocketaide.designsystem.components.SheetCancelButton
import com.dlddu.pocketaide.designsystem.components.SheetDefaults
import com.dlddu.pocketaide.designsystem.components.SheetPrimaryButton

private const val STOP_REQUEST_MAX_LINES = 3
private const val STOP_TEXT_MAX_LINES = 4

@Composable
internal fun SessionArchiveDialog(isTurnActive: Boolean, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val ink = DesignTokens.Colors.ink(SESSIONS_AREA)
    val accent = DesignTokens.Colors.accent(SESSIONS_AREA)
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = DesignTokens.Colors.surface(SESSIONS_AREA),
        titleContentColor = ink,
        textContentColor = ink.copy(alpha = SessionStyle.LABEL_OPACITY),
        title = { Text("이 세션을 아카이브할까요?") },
        text = {
            val kept = "환경을 반납하고 작업 내용과 출력은 보관해요. 「복원」하면 이어서 쓸 수 있어요."
            Text(if (isTurnActive) "$kept 진행 중인 턴이 있으면 끝나기를 기다려서 몇 분 걸릴 수 있어요." else kept)
        },
        confirmButton = {
            TextButton(onClick = onConfirm, modifier = Modifier.testTag("sessions.detail.archive.confirm")) {
                Text("아카이브", color = accent)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.testTag("sessions.detail.archive.cancel")) {
                Text("취소", color = accent)
            }
        },
        modifier = Modifier.testTag("sessions.detail.archive.dialog"),
    )
}

@Composable
internal fun SessionActionBanners(state: SessionDetailUiState, onDismiss: () -> Unit, onResume: () -> Unit) {
    val ink = DesignTokens.Colors.ink(SESSIONS_AREA)
    if (state.archiveUnconfirmed) {
        ActionBanner(
            text = "아카이브 결과를 아직 받지 못했어요. 진행 중인 턴이 끝난 뒤 아카이브될 수 있어서, 확인될 때까지 출력 읽기를 멈췄어요.",
            color = ink,
            tag = "sessions.detail.archive.unconfirmed",
            action = "이어 보기",
            onAction = onResume,
        )
    }
    state.actionError?.let {
        val color = if (it == AgentSessionError.DISABLED) ink else DesignTokens.StatusColors.failure()
        ActionBanner(text = it.message, color = color, tag = "sessions.detail.action.error", action = "닫기", onAction = onDismiss)
    }
    state.notice?.let {
        ActionBanner(text = it, color = ink, tag = "sessions.detail.notice", action = "닫기", onAction = onDismiss)
    }
}

@Composable
private fun ActionBanner(text: String, color: Color, tag: String, action: String, onAction: () -> Unit) {
    val shape = RoundedCornerShape(SessionStyle.bannerRadius)
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = DesignTokens.Spacing.lg)
            .padding(bottom = DesignTokens.Spacing.sm)
            .clip(shape)
            .background(DesignTokens.Colors.soft(SESSIONS_AREA))
            .border(SessionStyle.borderWidth, DesignTokens.Colors.rule(SESSIONS_AREA), shape)
            .padding(horizontal = DesignTokens.Spacing.md, vertical = SessionStyle.bannerVertical),
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
        verticalAlignment = Alignment.Top,
    ) {
        Text(
            text,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = color,
            modifier = Modifier.weight(1f).testTag(tag),
        )
        Text(
            action,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold),
            color = DesignTokens.Colors.accent(SESSIONS_AREA),
            modifier = Modifier.clickable(role = Role.Button, onClick = onAction).testTag("$tag.action"),
        )
    }
}

@Composable
internal fun SessionStopSheet(state: SessionDetailUiState, onSend: (String, () -> Unit) -> Unit, onClose: () -> Unit) {
    val target = state.stopTarget ?: return
    val ink = DesignTokens.Colors.ink(SESSIONS_AREA)
    var draft by rememberSaveable(target.turn.ticket) { mutableStateOf("") }
    Sheet(area = SESSIONS_AREA, onClose = onClose) {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = SheetDefaults.horizontalPadding)
                .padding(bottom = DesignTokens.Spacing.lg),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
        ) {
            Text(
                "실행 중인 요청 그만두기",
                style = DesignTokens.Typography.style(SheetDefaults.titleSize, FontWeight.Bold),
                color = ink,
                modifier = Modifier.padding(top = SheetDefaults.titleTopPadding).testTag("sessions.stop.title"),
            )
            StopTargetCard(target, isRunning = state.isStopTargetRunning)
            if (state.isStopTargetRunning) {
                StopComposer(draft, isSending = state.isStopping, onChange = { draft = it }, onSend = { onSend(draft) { draft = "" } })
            }
            state.stopOutcome?.let {
                val color = if (it.isRefused) DesignTokens.StatusColors.failure() else ink
                StopMessage(it.message, color, "sessions.stop.outcome")
            }
            state.stopError?.let { StopMessage(it.message, DesignTokens.StatusColors.failure(), "sessions.stop.error") }
            SheetCancelButton(area = SESSIONS_AREA, tag = "sessions.stop.close", onClick = onClose, label = "닫기")
        }
    }
}

@Composable
private fun StopTargetCard(target: AgentSessionStopTarget, isRunning: Boolean) {
    val ink = DesignTokens.Colors.ink(SESSIONS_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(SESSIONS_AREA))
            .border(SessionStyle.borderWidth, DesignTokens.Colors.rule(SESSIONS_AREA), shape)
            .padding(DesignTokens.Spacing.md),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        if (target.request.isNotEmpty()) {
            Text(
                target.request,
                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                color = ink,
                maxLines = STOP_REQUEST_MAX_LINES,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.testTag("sessions.stop.request"),
            )
        }
        Text(
            "${target.turn.seq}번째 턴 · ${if (isRunning) "지금 실행 중" else "실행이 끝났어요"}",
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs),
            color = ink.copy(alpha = SessionStyle.MUTED_OPACITY),
            modifier = Modifier.testTag("sessions.stop.state"),
        )
    }
}

@Composable
private fun StopComposer(draft: String, isSending: Boolean, onChange: (String) -> Unit, onSend: () -> Unit) {
    val ink = DesignTokens.Colors.ink(SESSIONS_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Box(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(SESSIONS_AREA))
            .border(SessionStyle.borderWidth, DesignTokens.Colors.rule(SESSIONS_AREA), shape)
            .padding(DesignTokens.Spacing.md),
    ) {
        PlainTextField(
            value = draft,
            onValueChange = onChange,
            placeholder = "이 턴에만 전할 말을 적어요",
            textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
            textColor = ink,
            placeholderColor = ink.copy(alpha = SessionStyle.FAINT_OPACITY),
            maxLines = STOP_TEXT_MAX_LINES,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
            modifier = Modifier.fillMaxWidth().testTag("sessions.stop.field"),
        )
    }
    SheetPrimaryButton(
        area = SESSIONS_AREA,
        label = if (isSending) "전하는 중…" else "이 턴에만 전하기",
        enabled = !isSending && AgentSessionStopText.canSend(draft),
        tag = "sessions.stop.send",
        onClick = onSend,
    )
}

@Composable
private fun StopMessage(text: String, color: Color, tag: String) {
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = color,
        modifier = Modifier.testTag(tag),
    )
}
