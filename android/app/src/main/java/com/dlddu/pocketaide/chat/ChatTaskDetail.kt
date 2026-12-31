package com.dlddu.pocketaide.chat

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.approvals.ApprovalConfirmDialog
import com.dlddu.pocketaide.approvals.ApprovalDecision
import com.dlddu.pocketaide.approvals.ApprovalFormatting
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.PlainTextField

// docs/design-system/tokens.md §6.2 — the wide layout's right pane, showing one
// task instead of the list. No mockup exists for this pane (the panel it belongs
// to has none either, user decision 2026-11-18), so every value is a token.
private val DETAIL_AREA = Area.AiChat
private val BACK_BUTTON_SIZE = 28.dp
private val BACK_ICON_SIZE = 16.dp
private val SPINNER_SIZE = 14.dp
private val SPINNER_STROKE = 2.dp
private val RULE = 1.dp
private const val MUTED_OPACITY = 0.55f
private const val DISABLED_OPACITY = 0.4f
private const val QUOTE_OPACITY = 0.06f
private const val REQUEST_MAX_LINES = 6

/**
 * One work task, and the ways to ask about it.
 *
 * Everything above the request field is read straight from the task row the
 * panel last polled — the status, what the task is for, how it will be known to
 * be done, and what the session is asking — each marked 미기록 when the records
 * carry none. The pane adds no judgement of its own and states nothing the
 * records do not.
 *
 * When the session has sentences on offer, the turn that offered them says its
 * own piece directly above them (see [ChoiceTurn]): the request that went, the
 * explanation of what came back, and the question the sentences answer. Those
 * come from that turn, on the same task row as the choices, which is why they
 * are on screen before anybody opens the exchanges and why they can never be
 * some other turn's words.
 *
 * The task's exchanges *are* its history: the separate ledger history that
 * used to sit at the bottom is gone with the ledger it read (platform AC-N10),
 * because a past management event was never a turn and showing one as a turn
 * would put words in a person's mouth.
 *
 * Those exchanges are the last thing on the pane and start closed. A task that
 * has run for a while has a long one, and a person opening a task is almost
 * always there to answer what is being asked — so what is being asked and the
 * ways to answer it come first, and nothing of the exchanges is asked of the
 * session until somebody opens them. Everything the pane shows while they are
 * closed comes from the task list the panel already polls.
 *
 * Everything below the field stores one request, which becomes this task's next
 * turn. The suggestions fill the field rather than store, so what a button
 * promises is the text the user reads before it is kept. Storing adds nothing
 * to the conversation and starts no turn of the session's own — it works while
 * a reply is being written — and the parent picks it up when it next reads the
 * task's open turns, which leaves every tool approval and the human merge gate
 * exactly where they were.
 *
 * The screen says *saved and waiting*, never *done*: a turn is dealt with when
 * it ends, which only the parent writes.
 */
@Composable
fun ChatTaskDetailPane(
    task: ChatTask,
    draft: String,
    onDraftChange: (String) -> Unit,
    onChoicePicked: (ChatTaskChoice) -> Unit,
    request: ChatTaskReviewAnswerUiState,
    onStore: () -> Unit,
    turns: ChatTaskTurnsUiState,
    turnsOpen: Boolean,
    onToggleTurns: () -> Unit,
    onLoadTurns: () -> Unit,
    onRetryTurns: () -> Unit,
    onLoadMoreTurns: () -> Unit,
    materials: ChatTaskMaterialsUiState,
    onLoadMaterials: () -> Unit,
    onRetryMaterials: () -> Unit,
    onOpenArtifact: (ChatTaskArtifact) -> Unit,
    manualApproval: ChatTaskManualApprovalUiState,
    onLoadManualApproval: () -> Unit,
    onRetryManualApproval: () -> Unit,
    onRequestManualApproval: (ChatManualApprovalTarget, String) -> Unit,
    onDecideManualApproval: (ChatManualApprovalTarget, ChatManualApprovalRequest, ApprovalDecision) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    // The outcome belongs to the task it was sent about; another task's result
    // must not appear under this one.
    val mine = request.taskId == task.id
    // Reading what this pane shows belongs to the task being open, not to the
    // blocks that draw it: those blocks are not composed until the answers are
    // here, so an effect inside one would be waiting for a composition that is
    // waiting for the read. This is the one place the reads start — on opening
    // the task, and again when the panel's own poll says this task's exchanges
    // moved.
    //
    // Both reads start together and neither waits for the other. They are two
    // requests because they ask two different things — the records for what the
    // work produced, GitHub for what those pull requests still need from a
    // person — and the second is the slower of the two.
    LaunchedEffect(task.id, ChatTaskHistorySignal.of(task)) { onLoadMaterials() }
    LaunchedEffect(task.id, ChatTaskHistorySignal.of(task)) { onLoadManualApproval() }
    // Whether this task's reads have been answered — read, or refused with a
    // reason. Until then the whole pane is one loading state: the title, the
    // ledger fields, the materials and what the pull requests are waiting on all
    // come out of this one opening, and drawing some of them while the rest is
    // still in the air is what made a section look like a second screen loading
    // inside the first.
    //
    // The manual approval read is in the gate rather than beside it (user
    // decision 2026-12-21): a section with its own spinner under one that has
    // none is the very thing AC10's revision removed. The cost is that the pane
    // now waits on GitHub too — that read is a handful of API calls per pull
    // request — and that cost was accepted with the decision.
    //
    // Only the *first* answer gates it. A re-read keeps `hasLoaded` (and what is
    // already drawn), so a turn arriving never takes a pane somebody is reading
    // back to this state. An answer for another task is not an answer for this
    // one: switching tasks comes back here rather than leaving the previous
    // task's pull requests under this title.
    val materialsAnswered = materials.taskId == task.id &&
        (materials.hasLoaded || materials.error != null)
    val approvalAnswered = manualApproval.taskId == task.id &&
        (manualApproval.hasLoaded || manualApproval.readError != null)
    val answered = materialsAnswered && approvalAnswered
    Column(
        modifier
            .fillMaxSize()
            .background(DesignTokens.Colors.surface(DETAIL_AREA))
            .testTag("chat.tasks.detail"),
    ) {
        DetailHeader(task, onBack, identityShown = answered)
        if (!answered) {
            // The way back is the one thing that does not wait: a pane that is
            // still reading must not be a pane nobody can leave.
            Box(Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(
                    color = DesignTokens.Colors.ink(DETAIL_AREA).copy(alpha = MUTED_OPACITY),
                    strokeWidth = SPINNER_STROKE,
                    modifier = Modifier.size(SPINNER_SIZE).testTag("chat.tasks.detail.loading"),
                )
            }
        } else {
            Column(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.lg),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
            ) {
                // What the task is for and how it will be known to be done. Both
                // come from the task row the panel polls rather than from the
                // exchanges — no exchange is read to draw them, and they stay as
                // fresh as the panel's own reads. The older ledger shape had no
                // column for either, so a carried-over task says "not recorded"
                // rather than showing a blank.
                Field("무엇을 · 왜", task.description, "chat.tasks.detail.description")
                Field("완료 기준", task.completionCriteria, "chat.tasks.detail.criteria")
                task.observation?.let { observation ->
                    observation.requestedAt?.let { Field("요청 접수", it, "chat.tasks.detail.round.requested") }
                    Field("관측 시각", observation.observedAt, "chat.tasks.detail.round.observed")
                    Field("관측 당시 담당", observation.owner, "chat.tasks.detail.round.owner")
                    Field("처리 결과 · 대기 이유", observation.evidence, "chat.tasks.detail.round.evidence")
                    Field("다음 확인 조건", observation.next, "chat.tasks.detail.round.next")
                }
                // The materials for reviewing this task, which arrived with the
                // rest of this pane rather than after it. They are up here because
                // a task in review is opened to decide something, and the exchanges
                // that hold the same facts at length stay closed at the bottom.
                ReviewMaterials(
                    state = materials,
                    onRetry = onRetryMaterials,
                    onOpenArtifact = onOpenArtifact,
                )
                // What those pull requests are waiting on from a person, directly
                // under them, and arriving with the rest of this pane rather than
                // after it. It is here rather than further down because a task in
                // review is often in review for exactly this reason, and the one
                // thing to do about it should not be below a closed section.
                ManualApproval(
                    state = manualApproval,
                    onRetry = onRetryManualApproval,
                    onRequest = onRequestManualApproval,
                    onDecide = onDecideManualApproval,
                )
                // The turn whose sentences are on offer, when there are any. It is
                // read from the task row beside the choices themselves, so it is
                // that turn's words and not whichever turn happens to be open or
                // last.
                val offering = task.choiceTurn?.takeIf { task.choices.isNotEmpty() && it.hasAny }
                // What the session is asking, which is the nearest thing the
                // agreed records have to the ledger's free-text reason and next
                // action — those were the parent's own bookkeeping and never part
                // of what a person reads.
                //
                // It moves next to the choices when the offering turn asked one,
                // because that is the question those sentences answer and one
                // question read twice in two places is a person wondering which of
                // them is being asked. When the offering turn asked none — and on
                // a task with no choices at all — this stays exactly where it was.
                if (offering?.question.isNullOrBlank()) {
                    Field("묻는 것", task.waiting?.question.orEmpty(), "chat.tasks.detail.question")
                }
                task.waiting?.let { Waiting(it) }
                Box(Modifier.fillMaxWidth().height(RULE).background(DesignTokens.Colors.rule(DETAIL_AREA)))
                if (ChatTaskStatus.isFinished(task.status)) {
                    // Finished work takes no answer, so there is nothing to pick
                    // and no box to type in — only where the next step lives.
                    Note(
                        CHAT_TASK_CLOSED_NOTE,
                        DesignTokens.Colors.ink(DETAIL_AREA).copy(alpha = MUTED_OPACITY),
                        "chat.tasks.detail.closed",
                    )
                } else if (!chatTaskTakesReviewAnswer(task.status)) {
                    // Live work nobody asked anything of: there is no question to
                    // answer here, and what the person wants to add belongs in the
                    // chat, where the manager can act on it.
                    Note(
                        CHAT_TASK_NOT_IN_REVIEW_NOTE,
                        DesignTokens.Colors.ink(DETAIL_AREA).copy(alpha = MUTED_OPACITY),
                        "chat.tasks.detail.notInReview",
                    )
                } else {
                    offering?.let { ChoiceTurn(it) }
                    Choices(task.choices, onChoicePicked)
                    RequestField(
                        draft = draft,
                        onDraftChange = onDraftChange,
                        request = if (mine) request else ChatTaskReviewAnswerUiState(),
                        onStore = onStore,
                    )
                }
                Box(Modifier.fillMaxWidth().height(RULE).background(DesignTokens.Colors.rule(DETAIL_AREA)))
                // Last, and closed until asked for: a long exchange must not push
                // what is being asked off the screen, and a closed one is read
                // from nowhere.
                Turns(
                    task = task,
                    open = turnsOpen,
                    onToggle = onToggleTurns,
                    turns = turns,
                    onLoad = onLoadTurns,
                    onRetry = onRetryTurns,
                    onLoadMore = onLoadMoreTurns,
                )
            }
        }
    }
}

/**
 * The pane's top: the way back, and — once the pane has something to show —
 * whose task this is.
 *
 * [identityShown] is false only while the pane is still reading, and it is what
 * keeps the title from standing above a screen that is still filling in. The
 * way back is never behind it: a pane nobody can leave is worse than a pane
 * with no title yet.
 */
@Composable
private fun DetailHeader(task: ChatTask, onBack: () -> Unit, identityShown: Boolean) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.md),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
            Box(
                Modifier
                    .size(BACK_BUTTON_SIZE)
                    .clip(RoundedCornerShape(DesignTokens.Radius.chip))
                    .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), RoundedCornerShape(DesignTokens.Radius.chip))
                    .clickable(role = Role.Button, onClick = onBack)
                    .semantics { contentDescription = "작업 목록으로" }
                    .testTag("chat.tasks.detail.back"),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    Icons.Outlined.KeyboardArrowLeft,
                    contentDescription = null,
                    tint = ink,
                    modifier = Modifier.size(BACK_ICON_SIZE),
                )
            }
            Text(
                "작업 목록",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
            )
        }
        if (identityShown) {
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    task.title.ifBlank { task.id },
                    style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold),
                    color = ink,
                    modifier = Modifier.weight(1f).testTag("chat.tasks.detail.title"),
                )
                StatusBadge(task.status, tag = "chat.tasks.detail.status.${task.status}")
            }
            // The id is what the follow-up names, so it is on screen rather
            // than hidden inside the message.
            //
            // The copy sits on this row rather than beside the title: the title
            // row already carries the status, and a title is allowed to wrap
            // over as many lines as it needs — a button in that row would be
            // pushed around by the very text it copies.
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    "작업 ID ${task.id}",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.weight(1f).testTag("chat.tasks.detail.id"),
                )
                CopyTitle(task)
            }
        }
    }
    Box(Modifier.fillMaxWidth().height(DesignTokens.Split.rule).background(DesignTokens.Colors.rule(DETAIL_AREA)))
}

/**
 * The title, into the system clipboard.
 *
 * What goes is [ChatTask.title] as the task row holds it, never the text as it
 * was laid out: the same title is drawn in a narrow pane and in the list beside
 * it, where it wraps or is cut to fit, and copying what is visible would hand
 * somebody a shortened title while telling them they have the whole one.
 *
 * A task whose title was never written has no button. The id stands in the
 * title's place on screen, but it is a stand-in for reading, not a title — a
 * 「제목 복사」 that yielded the id would pass off something unrecorded as
 * recorded, and the id is already on this very row under its own name.
 *
 * The label becomes 「복사됨」 once tapped, as the approval key sheet's does:
 * nothing else on screen moves when a copy succeeds, so the one word that
 * changes is the only place the tap is acknowledged. Moving to another task —
 * or this title changing under the pane — makes that word untrue, so it is
 * remembered against both and goes back on its own.
 */
@Composable
private fun CopyTitle(task: ChatTask) {
    if (task.title.isBlank()) return
    val clipboard = LocalClipboardManager.current
    var copied by remember(task.id, task.title) { mutableStateOf(false) }
    val accent = DesignTokens.Colors.accent(DETAIL_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        if (copied) "복사됨" else "제목 복사",
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = accent,
        modifier = Modifier
            .clip(shape)
            .border(RULE, accent, shape)
            .clickable(role = Role.Button) {
                clipboard.setText(AnnotatedString(task.title))
                copied = true
            }
            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
            .testTag("chat.tasks.detail.copyTitle"),
    )
}

/** One ledger field. An unrecorded one says so — it is never left blank, and never filled in. */
@Composable
private fun Field(label: String, value: String, tag: String) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val recorded = value.isNotBlank()
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
        Text(
            label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        Text(
            if (recorded) value else "기록에 적혀 있지 않아요.",
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = ink,
            modifier = Modifier
                .then(if (recorded) Modifier else Modifier.alpha(MUTED_OPACITY))
                .testTag(tag),
        )
    }
}

/**
 * What there is to review on this task, in one place near the top of the pane
 * (PRD-AI채팅 AC10, 검토 자료).
 *
 * Three different things, each under its own heading and each read from where
 * it is actually recorded:
 *
 *  - **연결된 PR** — what the work produced, across the task's whole history
 *    rather than its latest exchange. A task whose newest turn is "수정해 주세요"
 *    is exactly the case this exists for: the pull requests under review were
 *    produced three turns ago, and a screen that showed only the latest turn
 *    would show none of them. The same pull request named on several turns is
 *    one row here, because it is one pull request.
 *  - **이미 고른 것** — the sentences the session offered that came back as the
 *    next turn's request. That is a decision the records hold.
 *  - **아직 묻고 있는 것** — what the *latest* turn is asking. An earlier
 *    question that has turns after it is history, and is not offered here as
 *    something to decide.
 *
 * What it will not do is show a fourth: an alternative's advantages and
 * drawbacks. The agreed turn has no field for them, so this says they are not
 * recorded rather than reading them out of something else — a parent's
 * explanation is its account of a result, not a decision somebody took, and the
 * words on a choice button are a sentence to send, not a trade-off. Saying
 * nothing at all would read as "there were no trade-offs", which is a different
 * claim and not one the records make.
 *
 * None of it costs the task list anything. It is one read for the one task
 * somebody opened, triggered by the same signal the exchanges use, so the list
 * — and a panel of any number of rows — reads no history at all. The read is
 * started by [ChatTaskDetailPane] rather than by this block, which is not
 * composed until that read has answered.
 */
@Composable
private fun ReviewMaterials(
    state: ChatTaskMaterialsUiState,
    onRetry: () -> Unit,
    onOpenArtifact: (ChatTaskArtifact) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    // These are this task's own: the pane composes this block only once its
    // gate has an answer for the task on screen, so there is no second check
    // here for the instant a switch leaves the previous task's answer in state.
    val materials = state.materials
    Column(
        Modifier.fillMaxWidth().testTag("chat.tasks.detail.materials"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
    ) {
        Text(
            "검토 자료",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold),
            color = ink.copy(alpha = MUTED_OPACITY),
            modifier = Modifier.testTag("chat.tasks.detail.materials.label"),
        )
        when {
            state.error != null -> {
                // Why it could not be read, which is never "this task produced
                // nothing" — the records are still on the slot.
                Note(state.error.message, DesignTokens.StatusColors.failure(), "chat.tasks.detail.materials.error")
                val shape = RoundedCornerShape(DesignTokens.Radius.chip)
                Text(
                    "다시 시도",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                    color = DesignTokens.Colors.accent(DETAIL_AREA),
                    modifier = Modifier
                        .clip(shape)
                        .border(RULE, DesignTokens.Colors.accent(DETAIL_AREA), shape)
                        .clickable(role = Role.Button, onClick = onRetry)
                        .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
                        .testTag("chat.tasks.detail.materials.retry"),
                )
            }

            else -> {
                Artifacts(materials.artifacts, onOpenArtifact)
                Tradeoffs(materials.tradeoffs)
                Decisions(materials.decisions)
                OpenPoints(materials.open)
                if (materials.truncated) {
                    Note(
                        "기록이 길어 일부만 모았어요. 전체는 아래 「주고받은 내용」에 있어요.",
                        ink.copy(alpha = MUTED_OPACITY),
                        "chat.tasks.detail.materials.truncated",
                    )
                }
            }
        }
    }
    Box(Modifier.fillMaxWidth().height(RULE).background(DesignTokens.Colors.rule(DETAIL_AREA)))
}

/**
 * The pull requests and other artifacts the work produced, newest first.
 *
 * A row shows the recorded title when one is recorded and the identifier when
 * none is — never a title made up from a number, because the same number is a
 * different pull request in every repository. Only a row that *is* an address is
 * a card, and tapping it opens that address. Everything else the records hold —
 * an explanation, a task id, a condition — is drawn as the words it is, with the
 * addresses inside it as links, so nothing looks tappable that is not.
 */
@Composable
private fun Artifacts(artifacts: List<ChatTaskArtifact>, onOpen: (ChatTaskArtifact) -> Unit) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Text(
            "연결된 PR · 산출물",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (artifacts.isEmpty()) {
            Text(
                "이 작업 기록에 적힌 산출물이 없어요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.alpha(MUTED_OPACITY).testTag("chat.tasks.detail.materials.noArtifacts"),
            )
            return@Column
        }
        artifacts.forEachIndexed { index, artifact ->
            val tag = "chat.tasks.detail.materials.artifact.$index"
            if (artifact.openable) {
                ArtifactCard(artifact, tag, onOpen = { onOpen(artifact) })
            } else {
                Box(Modifier.fillMaxWidth().padding(vertical = DesignTokens.Spacing.xs).testTag(tag)) {
                    Text(
                        withLinks(
                            artifact.ref,
                            chatTaskArtifactLinks(artifact.ref),
                            DesignTokens.Colors.accent(DETAIL_AREA),
                        ),
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = ink,
                        modifier = Modifier.testTag("$tag.label"),
                    )
                }
            }
        }
    }
}

@Composable
private fun ArtifactCard(artifact: ChatTaskArtifact, tag: String, onOpen: () -> Unit) {
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(DETAIL_AREA))
            .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), shape)
            .clickable(role = Role.Button, onClick = onOpen)
            .padding(DesignTokens.Spacing.md)
            .testTag(tag),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            artifact.label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = DesignTokens.Colors.accent(DETAIL_AREA),
            modifier = Modifier.testTag("$tag.label"),
        )
        if (artifact.label != artifact.ref) {
            Text(
                if (artifact.titled && artifact.repo.isNotBlank() && artifact.number > 0) {
                    "${artifact.repo}#${artifact.number}"
                } else {
                    artifact.ref
                },
                style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                color = DesignTokens.Colors.ink(DETAIL_AREA).copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("$tag.ref"),
            )
        }
    }
}

/**
 * What this task's pull requests are waiting on from a person, and the one
 * thing this screen can do about it (PRD-AI채팅 AC10, 수동 승인 요청).
 *
 * A task in review is often in review because its pull request's base branch
 * requires a status nothing automatic will ever write — in this repository
 * `review/manual-approval` (docs/review-policy.md). The person reading the task
 * is the person who can approve it, and the button here saves them leaving the
 * app to find the commit.
 *
 * Asking files a request in the same approval inbox an agent's
 * `github_commit_status_request` lands in (PRD-12 AC18). A request waiting
 * there is listed under its commit and can be approved or rejected here, after
 * a confirmation that names the commit; that is the inbox's own decision
 * (AC20). Nothing here merges or goes around a branch rule.
 *
 * Every pull request the task produced gets its own card, with its own commit
 * on it. A task that changed the backend and the app produced two, and "which
 * one am I approving" is not a question a screen should leave open. The head is
 * printed in full for the same reason: a status is written to one commit, and a
 * seven-character prefix names whatever it resolves to later.
 *
 * What it will not draw is a button it cannot honour. A context the rules do not
 * require is not here at all; one the head already carries says so; one already
 * asked for says that instead — each with the reason, because a grey button with
 * no account of itself is a person wondering whether the app is broken.
 *
 * It has no loading state of its own. The read is started by
 * [ChatTaskDetailPane] and this block is not composed until that read has
 * answered, so there is no spinner here and no second check for the instant a
 * task switch leaves the previous task's answer in state — the pane's gate
 * already decided both.
 */
@Composable
private fun ManualApproval(
    state: ChatTaskManualApprovalUiState,
    onRetry: () -> Unit,
    onRequest: (ChatManualApprovalTarget, String) -> Unit,
    onDecide: (ChatManualApprovalTarget, ChatManualApprovalRequest, ApprovalDecision) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    // What the person is confirming, as it was drawn when they pressed.
    var confirming by remember(state.taskId) { mutableStateOf<ManualApprovalConfirmation?>(null) }
    Column(
        Modifier.fillMaxWidth().testTag("chat.tasks.detail.manualApproval"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
    ) {
        Text(
            "수동 승인",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold),
            color = ink.copy(alpha = MUTED_OPACITY),
            modifier = Modifier.testTag("chat.tasks.detail.manualApproval.label"),
        )
        // Above the cards, so it survives a moved head and a failed re-read.
        state.decided?.let { decided ->
            Note(
                "${decided.target} · ${decided.message}",
                if (decided.failed) DesignTokens.StatusColors.failure() else ink,
                "chat.tasks.detail.manualApproval.decided",
            )
        }
        when {
            state.readError != null -> {
                Note(
                    state.readError.message,
                    DesignTokens.StatusColors.failure(),
                    "chat.tasks.detail.manualApproval.error",
                )
                RetryChip(onRetry, "chat.tasks.detail.manualApproval.retry")
            }

            // The server has no GitHub App credentials, so it cannot say what
            // any pull request needs. That is not "nothing needs approving",
            // and drawing an empty section would say the second.
            !state.approval.readable -> Note(
                state.approval.error.ifBlank { ChatManualApprovalError.UNAVAILABLE.message },
                ink.copy(alpha = MUTED_OPACITY),
                "chat.tasks.detail.manualApproval.unreadable",
            )

            state.approval.targets.isEmpty() -> Note(
                "이 작업 기록에 적힌 PR 이 없어요.",
                ink.copy(alpha = MUTED_OPACITY),
                "chat.tasks.detail.manualApproval.noTargets",
            )

            else -> {
                state.approval.targets.forEachIndexed { index, target ->
                    ManualApprovalTarget(index, target, state, onRequest) { request, decision ->
                        confirming = ManualApprovalConfirmation(target, request, decision)
                    }
                }
                if (state.isLoading) {
                    Note(
                        "최신 상태를 확인하고 있어요.",
                        ink.copy(alpha = MUTED_OPACITY),
                        "chat.tasks.detail.manualApproval.refreshing",
                    )
                } else {
                    RetryChip(onRetry, "chat.tasks.detail.manualApproval.refresh", "승인 상태 새로고침")
                }
                if (state.approval.truncated) {
                    Note(
                        "기록이 길어 일부 PR 만 확인했어요.",
                        ink.copy(alpha = MUTED_OPACITY),
                        "chat.tasks.detail.manualApproval.truncated",
                    )
                }
                Note(
                    chatManualApprovalHint(),
                    ink.copy(alpha = MUTED_OPACITY),
                    "chat.tasks.detail.manualApproval.hint",
                )
            }
        }
    }
    Box(Modifier.fillMaxWidth().height(RULE).background(DesignTokens.Colors.rule(DETAIL_AREA)))
    confirming?.let { (target, request, decision) ->
        ApprovalConfirmDialog(
            title = chatManualApprovalConfirmTitle(decision),
            message = chatManualApprovalConfirmMessage(decision, target, request),
            confirmLabel = if (decision == ApprovalDecision.APPROVE) "승인" else "거절",
            destructive = false,
            onConfirm = { onDecide(target, request, decision) },
            onDismiss = { confirming = null },
        )
    }
}

private data class ManualApprovalConfirmation(
    val target: ChatManualApprovalTarget,
    val request: ChatManualApprovalRequest,
    val decision: ApprovalDecision,
)

/**
 * One pull request: which one it is, which commit is its head right now, and
 * what that head still needs from a person.
 *
 * The head is the card's whole point, so it is printed in full under the
 * identifier. A pull request whose base branch requires nothing of a person says
 * so rather than showing an empty card — "this one needs no approval" is an
 * answer, and silence would read as a screen that failed.
 */
@Composable
private fun ManualApprovalTarget(
    index: Int,
    target: ChatManualApprovalTarget,
    state: ChatTaskManualApprovalUiState,
    onRequest: (ChatManualApprovalTarget, String) -> Unit,
    onAskDecision: (ChatManualApprovalRequest, ApprovalDecision) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    val tag = "chat.tasks.detail.manualApproval.target.$index"
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(DETAIL_AREA))
            .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), shape)
            .padding(DesignTokens.Spacing.md)
            .testTag(tag),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        Text(
            target.label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.Bold),
            color = ink,
            modifier = Modifier.testTag("$tag.label"),
        )
        if (target.title.isNotBlank()) {
            Text(
                target.title,
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("$tag.title"),
            )
        }
        if (target.error.isNotBlank()) {
            // This one pull request could not be read. The others on the task
            // are still drawn — one unreadable repository must not blank them.
            Note(target.error, DesignTokens.StatusColors.failure(), "$tag.error")
            return@Column
        }
        // The commit the approval would be about, in full. A reader comparing
        // this with GitHub has to be able to compare the whole thing.
        Field("현재 head", target.headSha, "$tag.head")
        if (target.baseRef.isNotBlank()) {
            Field("기준 브랜치", target.baseRef, "$tag.base")
        }
        if (target.contexts.isEmpty()) {
            Note(
                "이 PR 은 사람 승인을 요구하지 않아요.",
                ink.copy(alpha = MUTED_OPACITY),
                "$tag.noContexts",
            )
            return@Column
        }
        target.contexts.forEachIndexed { at, context ->
            ManualApprovalContext("$tag.context.$at", target, context, state, onRequest, onAskDecision)
        }
    }
}

/**
 * One required human approval on this head: the button, or the reason there is
 * none, and what came of the last press.
 *
 * The press is disabled while one is in flight anywhere in the section, because
 * a person pressing twice means one request and the second press is the first
 * one again. The backend refuses a second pending request for the same commit
 * and context whatever the screen does, which is what holds across a reconnect;
 * this only saves the round trip and the flicker.
 */
@Composable
private fun ManualApprovalContext(
    tag: String,
    target: ChatManualApprovalTarget,
    context: ChatManualApprovalContext,
    state: ChatTaskManualApprovalUiState,
    onRequest: (ChatManualApprovalTarget, String) -> Unit,
    onAskDecision: (ChatManualApprovalRequest, ApprovalDecision) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val key = ChatManualApprovalKey(target.repo, target.number, target.headSha, context.context)
    val inFlight = state.requesting == key
    val busy = state.isBusy
    val filed = state.outcomeOf(key)
    val error = state.errorOf(key)
    Column(
        Modifier.fillMaxWidth().testTag(tag),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            context.context,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = ink,
            modifier = Modifier.testTag("$tag.name"),
        )
        if (context.requestable) {
            val shape = RoundedCornerShape(DesignTokens.Radius.chip)
            Row(
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .alpha(if (busy) DISABLED_OPACITY else 1f)
                        .clip(shape)
                        .background(DesignTokens.Colors.accent(DETAIL_AREA))
                        .clickable(enabled = !busy, role = Role.Button) {
                            onRequest(target, context.context)
                        }
                        // The commit is in the description, so somebody
                        // listening hears which one they are asking about
                        // rather than only that there is a button.
                        .semantics {
                            contentDescription =
                                "${target.label} ${target.shortHead} 커밋에 ${context.context} 수동 승인 요청"
                        }
                        .padding(horizontal = DesignTokens.Spacing.lg, vertical = DesignTokens.Spacing.sm)
                        .testTag("$tag.request"),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        // A failed press is a retry of the same request, not a
                        // second one, and the word says which it is.
                        if (error?.retryable == true) "다시 요청" else "수동 승인 요청",
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
                        color = DesignTokens.Colors.card(DETAIL_AREA),
                    )
                }
                if (inFlight) {
                    CircularProgressIndicator(
                        color = ink.copy(alpha = MUTED_OPACITY),
                        strokeWidth = SPINNER_STROKE,
                        modifier = Modifier.size(SPINNER_SIZE).testTag("$tag.requesting"),
                    )
                }
            }
        } else {
            Note(
                chatManualApprovalReasonNote(context.reason),
                ink.copy(alpha = MUTED_OPACITY),
                "$tag.reason",
            )
        }
        val requests = context.requests
        when {
            // A backend that lists no requests still names the waiting one.
            requests == null -> context.pending?.let { pending ->
                Note(
                    "대기 중인 요청 · ${pending.shortSha} 커밋",
                    DesignTokens.StatusColors.inProgress(),
                    "$tag.pending",
                )
            }

            requests.isEmpty() -> Note(
                "이 커밋에 올린 승인 요청이 승인함에 없어요.",
                ink.copy(alpha = MUTED_OPACITY),
                "$tag.noRequests",
            )

            else -> requests.forEachIndexed { at, request ->
                ManualApprovalRequestRow("$tag.request.$at", target, context.state, request, state, onAskDecision)
            }
        }
        // Requests for the same approval on an earlier commit. They are shown
        // as that commit's: a push moved the head, and approving the commit
        // named there would not satisfy this one.
        context.stale.forEachIndexed { at, pending ->
            Note(
                "이전 커밋 ${pending.shortSha} 의 대기 중인 요청 · 이 head 에는 적용되지 않아요",
                ink.copy(alpha = MUTED_OPACITY),
                "$tag.stale.$at",
            )
        }
        when {
            error != null -> Note(error.message, DesignTokens.StatusColors.failure(), "$tag.requestError")
            filed != null -> Note(
                chatManualApprovalFiledNote(filed.duplicate),
                ink.copy(alpha = MUTED_OPACITY),
                "$tag.filed",
            )
        }
    }
}

/** One request in the inbox about this head: where it stands, and the decision while it can be made. */
@Composable
private fun ManualApprovalRequestRow(
    tag: String,
    target: ChatManualApprovalTarget,
    headState: String,
    request: ChatManualApprovalRequest,
    state: ChatTaskManualApprovalUiState,
    onAskDecision: (ChatManualApprovalRequest, ApprovalDecision) -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val pending = request.status == "PENDING"
    Column(
        Modifier.fillMaxWidth().testTag(tag),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            chatManualApprovalRequestStatus(request, headState),
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
            color = when {
                pending -> DesignTokens.StatusColors.inProgress()
                request.status == "APPROVED" && headState == "success" -> DesignTokens.StatusColors.success()
                else -> ink
            },
            modifier = Modifier.testTag("$tag.status"),
        )
        val now = System.currentTimeMillis()
        Note(
            listOf(
                "요청 ${request.shortId}",
                request.requester,
                ApprovalFormatting.requestTime(request.createdAt, now),
                request.processedAt?.let { "처리 ${ApprovalFormatting.requestTime(it, now)}" }.orEmpty(),
            ).filter { it.isNotBlank() }.joinToString(" · "),
            ink.copy(alpha = MUTED_OPACITY),
            "$tag.about",
        )
        if (request.reason.isNotBlank()) {
            Note("요청자가 적은 이유 · ${request.reason}", ink, "$tag.reason")
        }
        if (pending && request.lastError.isNotBlank()) {
            Note(
                "GitHub 에 기록하지 못했어요 · ${request.lastError}",
                DesignTokens.StatusColors.failure(),
                "$tag.lastError",
            )
        }
        if (pending && !request.decidable) {
            Note(chatManualApprovalBlockedNote(request.blocked), ink.copy(alpha = MUTED_OPACITY), "$tag.blocked")
        }
        if (pending && request.decidable) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                listOf(ApprovalDecision.REJECT, ApprovalDecision.APPROVE).forEach { decision ->
                    DecisionButton(
                        decision = decision,
                        enabled = !state.isBusy,
                        description = "${target.label} ${target.shortHead} 커밋의 요청 ${request.shortId}",
                        tag = "$tag.${decision.wire}",
                    ) { onAskDecision(request, decision) }
                }
                if (state.deciding == request.id) {
                    CircularProgressIndicator(
                        color = ink.copy(alpha = MUTED_OPACITY),
                        strokeWidth = SPINNER_STROKE,
                        modifier = Modifier.size(SPINNER_SIZE).testTag("$tag.deciding"),
                    )
                }
            }
        }
    }
}

@Composable
private fun DecisionButton(
    decision: ApprovalDecision,
    enabled: Boolean,
    description: String,
    tag: String,
    onClick: () -> Unit,
) {
    val approve = decision == ApprovalDecision.APPROVE
    val label = if (approve) "승인" else "거절"
    val accent = DesignTokens.Colors.accent(DETAIL_AREA)
    val card = DesignTokens.Colors.card(DETAIL_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
        color = if (approve) card else accent,
        modifier = Modifier
            .alpha(if (enabled) 1f else DISABLED_OPACITY)
            .clip(shape)
            .background(if (approve) accent else card)
            .border(RULE, accent, shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = "$description $label" }
            .padding(horizontal = DesignTokens.Spacing.lg, vertical = DesignTokens.Spacing.sm)
            .testTag(tag),
    )
}

/** The one-tap re-read this pane offers. */
@Composable
private fun RetryChip(onRetry: () -> Unit, tag: String, label: String = "다시 시도") {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = DesignTokens.Colors.accent(DETAIL_AREA),
        modifier = Modifier
            .clip(shape)
            .border(RULE, DesignTokens.Colors.accent(DETAIL_AREA), shape)
            .clickable(role = Role.Button, onClick = onRetry)
            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
            .testTag(tag),
    )
}

/**
 * The alternatives somebody weighed, each with the advantages and drawbacks
 * *they wrote* — the one place on this screen where two options can be compared
 * side by side.
 *
 * Each row is one alternative under its own name, with 「장점」 and 「단점」 as
 * their own labelled lines. They are told apart by those labels rather than by
 * colour: the pane labels every other field the same way, and the status colours
 * this design system has mean a run passed or failed, which is not what an
 * advantage is.
 *
 * A side the author did not write says **단점 미기록** for that side. That is
 * not the same as "no drawbacks", and leaving the line blank would read as the
 * second — a claim the records do not make. The source turn is on every row, so
 * a reader can open that exchange and read the whole thing.
 *
 * When nothing was marked at all, this says so and says *why*, because silence
 * here reads as "there were no trade-offs".
 */
@Composable
private fun Tradeoffs(tradeoffs: List<ChatTaskTradeoff>) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Text(
            "대안별 장단점",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (tradeoffs.isEmpty()) {
            Text(
                "기록에 대안별 장점·단점이 적혀 있지 않아요. " +
                    "선택지 문구나 설명을 장단점으로 보여 주지는 않아요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.alpha(MUTED_OPACITY)
                    .testTag("chat.tasks.detail.materials.noTradeoffs"),
            )
            return@Column
        }
        tradeoffs.forEachIndexed { index, entry ->
            val shape = RoundedCornerShape(DesignTokens.Radius.card)
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(DesignTokens.Colors.card(DETAIL_AREA))
                    .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), shape)
                    .padding(DesignTokens.Spacing.md)
                    .testTag("chat.tasks.detail.materials.tradeoff.$index"),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
            ) {
                Text(
                    entry.alternative,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.Bold),
                    color = ink,
                    modifier = Modifier.testTag("chat.tasks.detail.materials.tradeoff.$index.alternative"),
                )
                TradeoffSide("장점", entry.pros, "chat.tasks.detail.materials.tradeoff.$index.pros")
                TradeoffSide("단점", entry.cons, "chat.tasks.detail.materials.tradeoff.$index.cons")
                Text(
                    "출처 · 턴 ${entry.turnId}${sourceSuffix(entry.source)}",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.tasks.detail.materials.tradeoff.$index.source"),
                )
            }
        }
    }
}

/**
 * One side of one alternative. A side with nothing recorded says so under its
 * own label — the reader learns that this side was not written, rather than
 * reading an empty space as "none".
 */
@Composable
private fun TradeoffSide(label: String, values: List<String>, tag: String) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
        Text(
            label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (values.isEmpty()) {
            Text(
                "$label 미기록",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.alpha(MUTED_OPACITY).testTag("$tag.missing"),
            )
            return@Column
        }
        values.forEachIndexed { at, value ->
            Text(
                "· $value",
                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                color = ink,
                modifier = Modifier.testTag("$tag.$at"),
            )
        }
    }
}

/**
 * What has been settled, as the author recorded it under a 「결정 사항」 marker.
 *
 * Only that. A parent's explanation, however much it reads like a conclusion,
 * is not in this list — and neither is a request that happens to repeat an
 * offered sentence, which is not evidence anybody pressed the button and not an
 * acceptance of anything.
 */
@Composable
private fun Decisions(decisions: List<ChatTaskDecision>) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Text(
            "이미 결정된 것",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (decisions.isEmpty()) {
            Text(
                "기록에 「결정 사항」으로 적힌 것이 없어요. 설명을 결정으로 보여 주지는 않아요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.alpha(MUTED_OPACITY).testTag("chat.tasks.detail.materials.noDecisions"),
            )
            return@Column
        }
        decisions.forEachIndexed { index, decision ->
            Column(
                Modifier.fillMaxWidth().testTag("chat.tasks.detail.materials.decision.$index"),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                Text(
                    decision.text,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                    color = ink,
                    modifier = Modifier.testTag("chat.tasks.detail.materials.decision.$index.text"),
                )
                Text(
                    "출처 · 턴 ${decision.turnId}${sourceSuffix(decision.source)}",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.tasks.detail.materials.decision.$index.source"),
                )
            }
        }
    }
}

/**
 * Which field of the source turn said it, when the records name one. An
 * unknown field adds nothing rather than guessing — the turn alone is still a
 * place a reader can go.
 */
private fun sourceSuffix(source: String): String = when (source) {
    "response" -> " · 세션의 답"
    "explanation" -> " · 설명"
    else -> ""
}

/**
 * What is still being asked, from the task's latest turn.
 *
 * The sentences are listed as what was offered, not as buttons: the buttons
 * that act are further down the pane beside the request field, and two sets of
 * them would be two places to answer the same question.
 */
@Composable
private fun OpenPoints(points: List<ChatTaskOpenPoint>) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Text(
            "아직 판단이 필요한 것",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (points.isEmpty()) {
            Text(
                "기록에 아직 묻고 있는 것이 없어요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.alpha(MUTED_OPACITY).testTag("chat.tasks.detail.materials.noOpen"),
            )
            return@Column
        }
        points.forEachIndexed { index, point ->
            Column(
                Modifier.fillMaxWidth().testTag("chat.tasks.detail.materials.open.$index"),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                if (point.question.isNotBlank()) {
                    Text(
                        point.question,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                        color = ink,
                        modifier = Modifier.testTag("chat.tasks.detail.materials.open.$index.question"),
                    )
                }
                point.choices.forEachIndexed { at, choice ->
                    Text(
                        "· ${choice.label}",
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = ink.copy(alpha = MUTED_OPACITY),
                        modifier = Modifier
                            .testTag("chat.tasks.detail.materials.open.$index.choice.$at"),
                    )
                }
            }
        }
    }
}

/**
 * The turn the offered sentences belong to, in its own frame directly above
 * them: what was sent, what came back as the parent tells it, and the question
 * those sentences answer — in that order, because that is the order it
 * happened in and the question is what the buttons under it are answers to.
 *
 * It is here because the sentences alone are not a conversation. A person
 * opening a task sees "전부 반영해 줘" and has to know what was asked, what came
 * of it and what is being asked now before any of the buttons means anything —
 * and the exchanges that hold all of it start closed, deliberately, at the
 * bottom of the pane.
 *
 * These are [ChatTask.choiceTurn]'s own words, read with the choices from the
 * same turn of the same task row. Not the last turn of a history page, not the
 * open turn below: those can be a different turn, and one turn's words over
 * another turn's choices would tell somebody they are answering something they
 * are not. A part the records do not have is left out rather than filled in
 * from a turn that does have it.
 *
 * It is framed and labelled as one turn's words so it is not read as three more
 * fields of the task itself.
 */
@Composable
private fun ChoiceTurn(turn: ChatTaskChoiceTurn) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.ink(DETAIL_AREA).copy(alpha = QUOTE_OPACITY))
            .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), shape)
            .padding(DesignTokens.Spacing.md)
            .testTag("chat.tasks.detail.choiceTurn"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        Text(
            "이 선택지를 올린 턴",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold),
            color = ink.copy(alpha = MUTED_OPACITY),
            modifier = Modifier.testTag("chat.tasks.detail.choiceTurn.label"),
        )
        TurnPart("보낸 요청", turn.request, "chat.tasks.detail.choiceTurn.request")
        TurnPart("설명", turn.explanation, "chat.tasks.detail.choiceTurn.explanation")
        TurnPart("질문", turn.question, "chat.tasks.detail.choiceTurn.question")
    }
}

/**
 * What the session itself offers to say about this task.
 *
 * The app writes none of these: they are the sentences the session wrote
 * against this very task version, and a task that has moved offers none until
 * the session writes new ones. Tapping one fills the request box — it does not
 * store and does not send — so the words that go are the words that were read.
 */
@Composable
private fun Choices(choices: List<ChatTaskChoice>, onPicked: (ChatTaskChoice) -> Unit) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Text(
            "이 검토에 보낼 답변",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        if (choices.isEmpty()) {
            // Saying there are none is the honest answer: the app has no list
            // of its own to fall back on, and free text is still there.
            Text(
                "세션이 올려 둔 선택지가 없어요. 직접 써서 보낼 수 있어요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.tasks.detail.noChoices"),
            )
            return@Column
        }
        choices.forEach { choice ->
            val shape = RoundedCornerShape(DesignTokens.Radius.chip)
            Text(
                choice.label,
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = ink,
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(DesignTokens.Colors.card(DETAIL_AREA))
                    .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), shape)
                    .clickable(role = Role.Button) { onPicked(choice) }
                    .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.sm)
                    .testTag("chat.tasks.detail.choice"),
            )
        }
    }
}

/**
 * The open turn on this task: what was asked and whether anybody has picked it
 * up. The pane reports it and never decides that something is finished — a
 * turn is settled when it ends, which only the parent writes.
 *
 * This replaced a tally of stored request rows. A person's words are the
 * task's next turn now, so what is waiting is one turn rather than a count,
 * and there is no request lifecycle to report.
 */
@Composable
private fun Waiting(waiting: ChatTaskWaiting) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
        Text(
            // Says it is the state of the open turn, not the words of one. The
            // words now have a place of their own above the choices, and two
            // things under one label is a person reading a status as a request.
            "보낸 요청의 상태",
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        Text(
            if (waiting.running) "확인 중" else "확인 대기",
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = ink,
            modifier = Modifier.testTag("chat.tasks.detail.waitingRequests"),
        )
    }
}

/**
 * The request itself: free text and one store.
 *
 * Storing writes the words to this task as its next exchange and nothing else —
 * no message in the conversation — so it is available while a reply is being
 * written. A refusal keeps what was typed so the same words can be stored
 * again.
 *
 * [status] decides only what is promised before the tap: a task waiting for the
 * person is one the monitor stopped looking at, so registering is what gets it
 * going, and the hint says that instead of pointing at a pass that was not
 * coming.
 */
@Composable
private fun RequestField(
    draft: String,
    onDraftChange: (String) -> Unit,
    request: ChatTaskReviewAnswerUiState,
    onStore: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val fieldShape = RoundedCornerShape(DesignTokens.Radius.cardLarge)
    // Blocked only while one is in flight: a reply being written does not stop
    // a request from being stored.
    val canStore = draft.isNotBlank() && !request.isStoring
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
        Box(
            Modifier
                .fillMaxWidth()
                .clip(fieldShape)
                .background(DesignTokens.Colors.card(DETAIL_AREA))
                .border(RULE, DesignTokens.Colors.rule(DETAIL_AREA), fieldShape)
                .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.sm),
        ) {
            PlainTextField(
                value = draft,
                onValueChange = onDraftChange,
                placeholder = "직접 쓰거나 위에서 골라요",
                textStyle = DesignTokens.Typography.style(DesignTokens.Typography.body),
                textColor = ink,
                placeholderColor = ink.copy(alpha = MUTED_OPACITY),
                maxLines = REQUEST_MAX_LINES,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
                modifier = Modifier.fillMaxWidth().testTag("chat.tasks.detail.field"),
            )
        }
        val shape = RoundedCornerShape(DesignTokens.Radius.chip)
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .alpha(if (canStore) 1f else DISABLED_OPACITY)
                    .clip(shape)
                    .background(DesignTokens.Colors.accent(DETAIL_AREA))
                    .clickable(enabled = canStore, role = Role.Button, onClick = onStore)
                    .padding(horizontal = DesignTokens.Spacing.lg, vertical = DesignTokens.Spacing.sm)
                    .testTag("chat.tasks.detail.store"),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    // Says what the tap does, including that a failed one is a
                    // retry rather than a second request.
                    if (request.error != null) "다시 보내기" else "답변 보내기",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
                    color = DesignTokens.Colors.card(DETAIL_AREA),
                )
            }
            if (request.isStoring) {
                CircularProgressIndicator(
                    color = ink.copy(alpha = MUTED_OPACITY),
                    strokeWidth = SPINNER_STROKE,
                    modifier = Modifier.size(SPINNER_SIZE).testTag("chat.tasks.detail.storing"),
                )
            }
        }
        // Saved, refused, or nothing yet — three different sentences, and a
        // refusal never clears what was typed. "Saved" is deliberately not
        // "done", and "handed over" is not "done" either: only the exchange
        // ending is that, and this answer cannot know it.
        when {
            request.error != null -> Note(request.error.message, DesignTokens.StatusColors.failure(), "chat.tasks.detail.error")
            request.stored != null -> Note(
                chatTaskReviewAnswerNote(request.replayed),
                ink.copy(alpha = MUTED_OPACITY),
                "chat.tasks.detail.stored",
            )
            else -> Note(
                chatTaskReviewAnswerHint(),
                ink.copy(alpha = MUTED_OPACITY),
                "chat.tasks.detail.hint",
            )
        }
    }
}

@Composable
private fun Note(text: String, color: androidx.compose.ui.graphics.Color, tag: String) {
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
        color = color,
        modifier = Modifier.testTag(tag),
    )
}


/**
 * One task's turns, newest first — the work itself, and the last thing on the
 * pane. The latest exchange is at the top and "이전 내용 더 보기" adds older
 * ones below it.
 *
 * Each turn is shown as the exchange it was: the person's words, the
 * instruction that went to the session doing the work, that session's own
 * answer, and the parent's explanation of it, each labelled so none of them is
 * read as another. The parent's summary is never shown as the session's words.
 *
 * It starts closed, and closed means *not read*: the page is asked for when
 * somebody opens it and never before, so stepping into a task — or polling it,
 * or storing a request on it — asks the session for no exchange at all. The
 * header says how many there are without reading any, because the task row the
 * panel already polls carries the count.
 *
 * While it is open, the panel's own poll is what says something happened:
 * [onLoad] runs again when the task row's exchange signal moves, so a turn
 * that arrives while somebody is reading shows up. Opening it again after
 * nothing changed reads nothing — [ChatViewModel.loadTaskTurns] holds that
 * decision, so the pane asks once per thing worth asking about.
 */
@Composable
private fun Turns(
    task: ChatTask,
    open: Boolean,
    onToggle: () -> Unit,
    turns: ChatTaskTurnsUiState,
    onLoad: () -> Unit,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(
        Modifier.fillMaxWidth().testTag("chat.tasks.detail.turns"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(role = Role.Button, onClick = onToggle)
                // The handle is one button, so its own description is what gets
                // announced and the number beside it would not be — the count
                // is said here too, or somebody listening would hear "펼치기"
                // and not how much there is to open. A task with no exchange
                // says no number, here as on screen.
                .semantics {
                    val what = if (task.turnsTotal > 0) "주고받은 내용 ${task.turnsTotal}개" else "주고받은 내용"
                    contentDescription = if (open) "$what 접기" else "$what 펼치기"
                }
                .testTag("chat.tasks.detail.turns.toggle"),
            horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "주고받은 내용",
                style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.weight(1f),
            )
            // The count is the task row's own, so it is on screen without any
            // exchange being read. A task with none says nothing here rather
            // than "0".
            if (task.turnsTotal > 0) {
                Text(
                    task.turnsTotal.toString(),
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.tasks.detail.turns.count"),
                )
            }
            Icon(
                if (open) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                contentDescription = null,
                tint = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.size(BACK_ICON_SIZE),
            )
        }
        // Nothing below the header exists while it is closed — no card is
        // composed, so nothing of the exchanges had to be read to draw one.
        if (open) {
            // Reading starts here and only here: on opening, and again when
            // the panel's poll says this task's exchanges moved. Closing the
            // section leaves this branch and cancels the effect, so nothing is
            // in flight behind a closed header.
            LaunchedEffect(task.id, ChatTaskHistorySignal.of(task)) { onLoad() }
            OpenTurns(task.id, turns, onRetry, onLoadMore)
        }
    }
}

/**
 * The exchanges once somebody has opened them: the page, or the one honest
 * answer about why there is none to draw.
 *
 * A page belongs to the task it was read for. Switching tasks quickly leaves
 * the previous task's page in state for an instant, and drawing it under this
 * title would put one task's work under another's name — so a page that is not
 * [taskID]'s is treated as one that has not arrived.
 */
@Composable
private fun OpenTurns(
    taskID: String,
    turns: ChatTaskTurnsUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val mine = turns.taskId == taskID
    Column(
        Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
    ) {
        when {
            !mine -> CircularProgressIndicator(
                color = ink.copy(alpha = MUTED_OPACITY),
                strokeWidth = SPINNER_STROKE,
                modifier = Modifier.size(SPINNER_SIZE).testTag("chat.tasks.detail.turns.loading"),
            )

            turns.error != null -> {
                Note(turns.error.message, DesignTokens.StatusColors.failure(), "chat.tasks.detail.turns.error")
                val shape = RoundedCornerShape(DesignTokens.Radius.chip)
                Text(
                    "다시 시도",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                    color = DesignTokens.Colors.accent(DETAIL_AREA),
                    modifier = Modifier
                        .clip(shape)
                        .border(RULE, DesignTokens.Colors.accent(DETAIL_AREA), shape)
                        .clickable(role = Role.Button, onClick = onRetry)
                        .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
                        .testTag("chat.tasks.detail.turns.retry"),
                )
            }

            turns.isLoading && turns.turns.isEmpty() -> CircularProgressIndicator(
                color = ink.copy(alpha = MUTED_OPACITY),
                strokeWidth = SPINNER_STROKE,
                modifier = Modifier.size(SPINNER_SIZE).testTag("chat.tasks.detail.turns.loading"),
            )

            turns.isEmpty -> Text(
                "아직 주고받은 내용이 없어요.",
                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.tasks.detail.turns.empty"),
            )

            else -> {
                // Newest first, which is the order the page arrives in: the
                // latest exchange is at the top of the section, and "이전 내용
                // 더 보기" underneath adds older ones below it. Each exchange
                // stays one card, so a request and the answer to it are read
                // together even though the cards themselves run backwards.
                turns.turns.forEach { TurnCard(it) }
                if (turns.hasMore) {
                    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
                    Text(
                        "이전 내용 더 보기",
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = DesignTokens.Colors.accent(DETAIL_AREA),
                        modifier = Modifier
                            .clip(shape)
                            .border(RULE, DesignTokens.Colors.accent(DETAIL_AREA), shape)
                            .clickable(role = Role.Button, onClick = onLoadMore)
                            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
                            .testTag("chat.tasks.detail.turns.more"),
                    )
                }
            }
        }
    }
}

/** One turn, with every part of it labelled for what it is. */
@Composable
private fun TurnCard(turn: ChatTaskTurn) {
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.card)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(DETAIL_AREA))
            .padding(DesignTokens.Spacing.md)
            .testTag("chat.tasks.detail.turn.${turn.id}"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                turnWhen(turn),
                style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                color = ink.copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.tasks.detail.turn.${turn.id}.when"),
            )
            if (turn.isCarriedOver) {
                // A carried-over exchange is not presented as something written
                // here: the older ledger is where it came from.
                Text(
                    "이전 기록",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.testTag("chat.tasks.detail.turn.${turn.id}.carried"),
                )
            }
        }
        TurnPart("보낸 요청", turn.request, "chat.tasks.detail.turn.${turn.id}.request")
        TurnPart("세션에 전달한 지시", turn.instruction, "chat.tasks.detail.turn.${turn.id}.instruction")
        TurnPart("세션의 답(원문)", turn.response, "chat.tasks.detail.turn.${turn.id}.response")
        TurnPart("설명", turn.explanation, "chat.tasks.detail.turn.${turn.id}.explanation")
        TurnPart("질문", turn.question, "chat.tasks.detail.turn.${turn.id}.question")
        if (turn.choices.isNotEmpty()) {
            Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
                turn.choices.forEachIndexed { index, choice ->
                    Text(
                        choice.label,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = ink,
                        modifier = Modifier.testTag("chat.tasks.detail.turn.${turn.id}.choice.$index"),
                    )
                }
            }
        }
        if (turn.artifacts.isNotEmpty()) {
            Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
                Text(
                    "산출물",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
                    color = ink.copy(alpha = MUTED_OPACITY),
                )
                turn.artifacts.forEachIndexed { index, artifact ->
                    Text(
                        artifact,
                        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                        color = ink,
                        modifier = Modifier.testTag("chat.tasks.detail.turn.${turn.id}.artifact.$index"),
                    )
                }
            }
        }
        if (turn.isOpen) {
            Note(
                "아직 답을 기다리고 있어요.",
                DesignTokens.StatusColors.inProgress(),
                "chat.tasks.detail.turn.${turn.id}.open",
            )
        }
    }
}

/**
 * One labelled part of a turn. A part the records do not have is left out
 * entirely rather than shown as an empty row: a turn is written as it happens,
 * so a turn with only a request is the ordinary case and not a gap.
 */
@Composable
private fun TurnPart(label: String, value: String?, tag: String) {
    if (value.isNullOrBlank()) return
    val ink = DesignTokens.Colors.ink(DETAIL_AREA)
    Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs)) {
        Text(
            label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        Text(
            value,
            style = DesignTokens.Typography.style(DesignTokens.Typography.body),
            color = ink,
            modifier = Modifier.testTag(tag),
        )
    }
}

/** When a turn happened, as far as the records say. */
private fun turnWhen(turn: ChatTaskTurn): String = when {
    turn.endedAt != null -> turn.endedAt
    turn.startedAt != null -> turn.startedAt
    turn.requestedAt.isNotBlank() -> turn.requestedAt
    else -> "시각 기록 없음"
}
