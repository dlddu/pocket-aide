package com.dlddu.pocketaide.chat

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.PlainTextField
import com.dlddu.pocketaide.designsystem.components.Sheet
import com.dlddu.pocketaide.designsystem.components.SheetPrimaryButton
import kotlin.math.roundToInt

private val AREA = Area.AiChat
private val RULE = 1.dp
private const val MUTED = 0.6f
private const val TASKS_OFFERED = 20

// Past this share of the window the bar scrolls, so large type leaves room for the messages.
private const val BAR_SHARE = 0.25f

@Composable
private fun Words(
    text: String,
    size: TextUnit = DesignTokens.Typography.body,
    weight: FontWeight = FontWeight.Normal,
    color: Color = DesignTokens.Colors.ink(AREA),
    modifier: Modifier = Modifier,
) = Text(text, style = DesignTokens.Typography.style(size, weight), color = color, modifier = modifier)

@Composable
private fun Muted(text: String, modifier: Modifier = Modifier) = Words(
    text,
    DesignTokens.Typography.captionSm,
    color = DesignTokens.Colors.ink(AREA).copy(alpha = MUTED),
    modifier = modifier,
)

private fun topicLine(topic: ChatTopic, reviews: Set<String>): String = listOfNotNull(
    topic.stateLabel,
    topic.pendingNotes.takeIf { it > 0 }?.let { "전달 전 메모 $it" },
    topic.investigation?.let(::investigationLabel),
    topic.tasks.size.takeIf { it > 0 }?.let { "작업 $it" },
    topic.reviewsWaiting(reviews).takeIf { it > 0 }?.let { "검토 기다림 $it" },
    "마무리 제안".takeIf { topic.proposesWrapUp && topic.isActive },
).joinToString(" · ")

private fun investigationLabel(investigation: ChatTopicInvestigation): String = when (investigation.state) {
    "queued" -> "조사 대기 중"
    "running" -> "조사 중"
    "failed" -> "조사 실패"
    else -> "조사 완료"
}

private fun ChatTopic.named(): String = title.ifBlank { "제목 만드는 중" }

/**
 * Where the conversation stands among its topics, over the messages. Nothing
 * at all for somebody who has none, so the general chat loses no room to it.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ChatTopicBar(state: ChatTopicsUiState, model: ChatTopicsModel, reviews: Set<String>, onDetail: () -> Unit) {
    val status = state.status ?: return
    if (state.topicId == 0L && state.topics.isEmpty() && state.notice == null && state.error == null) return
    Column(
        Modifier
            .fillMaxWidth()
            .testTag("chat.topic.bar")
            .heightIn(max = (LocalConfiguration.current.screenHeightDp * BAR_SHARE / LocalDensity.current.fontScale.coerceAtLeast(1f)).dp)
            .verticalScroll(rememberScrollState())
            .padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        state.topic?.let { topic ->
            Words(
                topic.named(),
                weight = FontWeight.Bold,
                modifier = Modifier.semantics { heading() }.testTag("chat.topic.title"),
            )
            Muted(topicLine(topic, reviews), Modifier.testTag("chat.topic.state"))
        }
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        ) {
            if (state.topicId != 0L) {
                Chip(
                    if (state.elsewhere > 0) "전체 대화 · 새 답 ${state.elsewhere}" else "전체 대화",
                    tag = "chat.topic.all",
                ) { model.open(0L) }
            }
            if (status.activeId != 0L && status.activeId != state.topicId) {
                Chip("지금 주제: " + status.activeTitle.ifBlank { "제목 만드는 중" }, tag = "chat.topic.active") {
                    model.open(status.activeId)
                }
            }
            val unread = if (state.unread.isEmpty()) "" else " · 새 답 ${state.unread.size}"
            Chip("주제 목록 · 대기 ${status.waiting} · 보류 ${status.held}$unread", tag = "chat.topic.list") {
                model.openShelf(ChatShelf.TOPICS)
            }
            state.topic?.let { topic ->
                TopicActions(topic, model)
                Chip("자세히", tag = "chat.topic.detail", onClick = onDetail)
            }
        }
        val topic = state.topic
        if (topic != null && topic.isActive && topic.proposesWrapUp) {
            Offer("AI가 이 주제를 마무리하자고 해요.", "chat.topic.proposal") {
                Chip("마무리", tag = "chat.topic.proposal.accept") { model.setState(topic.id, ChatTopic.DONE) }
                Chip("계속하기", tag = "chat.topic.proposal.dismiss") { model.dismissProposal(topic.id) }
            }
        }
        state.next?.takeIf { it.id != state.topicId }?.let { next ->
            Offer("다음 주제: ${next.named()}", "chat.topic.next") {
                Chip("시작", tag = "chat.topic.next.start") { model.requestActivate(next.id) }
            }
        }
        state.notice?.let { Notice(it, DesignTokens.Colors.ink(AREA), "chat.topic.notice", model::dismissNotice) }
        state.error?.let { Notice(it.message, DesignTokens.StatusColors.failure(), "chat.topic.error", model::dismissNotice) }
    }
}

@Composable
private fun Notice(text: String, color: Color, tag: String, onDismiss: () -> Unit) = Words(
    text,
    DesignTokens.Typography.captionSm,
    color = color,
    modifier = Modifier
        .fillMaxWidth()
        .clickable(onClickLabel = "닫기", onClick = onDismiss)
        .semantics { liveRegion = LiveRegionMode.Polite }
        .testTag(tag),
)

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Offer(text: String, tag: String, actions: @Composable () -> Unit) {
    FlowRow(
        Modifier.testTag(tag),
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Muted(text)
        actions()
    }
}

/** The one-tap moves open to [topic] from the state it is in. Starting one is never implied by looking. */
@Composable
private fun TopicActions(topic: ChatTopic, model: ChatTopicsModel) {
    if (!topic.isActive) {
        Chip(if (topic.state == ChatTopic.WAITING) "시작" else "다시 시작", tag = "chat.topic.start") {
            model.requestActivate(topic.id)
        }
    }
    if (topic.isActive || topic.state == ChatTopic.WAITING) {
        Chip("보류", tag = "chat.topic.hold") { model.setState(topic.id, ChatTopic.HELD) }
    }
    if (topic.state == ChatTopic.HELD || topic.isActive) {
        Chip("대기로", tag = "chat.topic.wait") { model.setState(topic.id, ChatTopic.WAITING) }
    }
    if (!topic.isDone) {
        Chip("마무리", tag = "chat.topic.done") { model.setState(topic.id, ChatTopic.DONE) }
    }
}

/** The topics in order, or the finished ones. Beside the conversation in a wide window, over it in a narrow one. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ChatTopicShelf(
    state: ChatTopicsUiState,
    model: ChatTopicsModel,
    reviews: Set<String>,
    beside: Boolean,
    modifier: Modifier,
) {
    BackHandler { model.openShelf(ChatShelf.NONE) }
    val archive = state.shelf == ChatShelf.ARCHIVE
    LazyColumn(
        modifier.testTag("chat.topic.shelf"),
        contentPadding = PaddingValues(DesignTokens.Spacing.lg),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        item(key = "head") {
            Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
                Words(
                    if (archive) "보관함" else "주제 목록",
                    DesignTokens.Typography.bodyLg,
                    FontWeight.Bold,
                    modifier = Modifier.semantics { heading() },
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
                    verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
                ) {
                    Chip("전체 대화", tag = "chat.shelf.all") { model.open(0L, closesShelf = !beside) }
                    if (archive) {
                        Chip("주제 목록", tag = "chat.shelf.topics") { model.openShelf(ChatShelf.TOPICS) }
                    } else {
                        Chip("보관함", tag = "chat.shelf.archive") { model.openShelf(ChatShelf.ARCHIVE) }
                        Chip("주제＋", tag = "chat.shelf.register") { model.openRegister() }
                    }
                    Chip("닫기", tag = "chat.shelf.close") { model.openShelf(ChatShelf.NONE) }
                }
                if (archive) {
                    Field(state.query, model::search, "제목·메모·요약에서 찾기", "chat.shelf.search")
                }
                state.error?.let { Notice(it.message, DesignTokens.StatusColors.failure(), "chat.shelf.error", model::dismissNotice) }
            }
        }
        val rows = if (archive) state.archive else state.open
        if (rows.isEmpty()) {
            item(key = "empty") {
                Muted(
                    when {
                        !state.hasLoaded -> "불러오는 중이에요."
                        archive && state.query.isNotBlank() -> "찾는 주제가 없어요."
                        archive -> "마무리한 주제가 여기에 모여요."
                        else -> "등록한 주제가 없어요."
                    },
                    Modifier.testTag("chat.shelf.empty"),
                )
            }
        }
        val waiting = state.waiting
        items(rows, key = { it.id }) { topic ->
            TopicRow(
                topic = topic,
                selected = topic.id == state.topicId,
                isNew = topic.id in state.unread,
                place = waiting.indexOfFirst { it.id == topic.id },
                count = waiting.size,
                reviews = reviews,
                model = model,
                onOpen = { model.open(topic.id, closesShelf = !beside) },
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TopicRow(
    topic: ChatTopic,
    selected: Boolean,
    isNew: Boolean,
    place: Int,
    count: Int,
    reviews: Set<String>,
    model: ChatTopicsModel,
    onOpen: () -> Unit,
) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    var dragged by remember { mutableFloatStateOf(0f) }
    var height by remember { mutableIntStateOf(1) }
    Column(
        Modifier
            .fillMaxWidth()
            .offset { IntOffset(0, dragged.roundToInt()) }
            .onSizeChanged { height = it.height.coerceAtLeast(1) }
            .clip(shape)
            .background(DesignTokens.Colors.card(AREA))
            .border(RULE, if (selected) DesignTokens.Colors.accent(AREA) else DesignTokens.Colors.rule(AREA), shape)
            .clickable(role = Role.Button, onClickLabel = "주제 보기", onClick = onOpen)
            .padding(DesignTokens.Spacing.md)
            .testTag("chat.topic.row.${topic.id}"),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Words(topic.named(), weight = FontWeight.Bold)
        Muted(topicLine(topic, reviews) + if (isNew) " · 새 답" else "")
        topic.summary?.agreed?.takeIf { topic.isDone && it.isNotBlank() }?.let { Muted(it) }
        if (place >= 0 && count > 1) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                // The two buttons do what the drag does, for a screen reader and for anyone who cannot drag.
                Muted(
                    "≡ 끌어서 순서 바꾸기",
                    Modifier
                        .pointerInput(topic.id, place, count) {
                            detectVerticalDragGestures(
                                onDragEnd = {
                                    val by = (dragged / height).roundToInt()
                                    dragged = 0f
                                    if (by != 0) model.move(topic.id, by)
                                },
                                onDragCancel = { dragged = 0f },
                            ) { change, amount ->
                                change.consume()
                                dragged += amount
                            }
                        }
                        .padding(vertical = DesignTokens.Spacing.xs)
                        .testTag("chat.topic.drag.${topic.id}"),
                )
                if (place > 0) Chip("위로", tag = "chat.topic.up.${topic.id}") { model.move(topic.id, -1) }
                if (place < count - 1) Chip("아래로", tag = "chat.topic.down.${topic.id}") { model.move(topic.id, 1) }
            }
        }
    }
}

@Composable
private fun Field(value: String, onChange: (String) -> Unit, placeholder: String, tag: String, minLines: Int = 1) {
    val ink = DesignTokens.Colors.ink(AREA)
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Box(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(DesignTokens.Colors.card(AREA))
            .border(RULE, DesignTokens.Colors.rule(AREA), shape)
            .padding(DesignTokens.Spacing.md),
    ) {
        PlainTextField(
            value = value,
            onValueChange = onChange,
            placeholder = placeholder,
            textStyle = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
            textColor = ink,
            placeholderColor = ink.copy(alpha = MUTED),
            minLines = minLines,
            modifier = Modifier.fillMaxWidth().testTag(tag),
        )
    }
}

/** Registering a topic, over the conversation and apart from its composer. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ChatTopicRegisterSheet(state: ChatTopicsUiState, model: ChatTopicsModel) {
    val form = state.register ?: return
    val pickers = rememberAttachPickers(model::attachToRegister, model::refuseRegisterAttachment)
    Sheet(area = AREA, onClose = model::cancelRegister) {
        Column(
            Modifier.padding(DesignTokens.Spacing.lg).testTag("chat.register"),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
        ) {
            Words("주제 등록", DesignTokens.Typography.bodyLg, FontWeight.Bold, modifier = Modifier.semantics { heading() })
            Muted("시작하기 전까지 AI에게 전달하지 않아요.")
            Field(form.title, { text -> model.editRegister { it.copy(title = text) } }, "제목 (비우면 자동으로 지어요)", "chat.register.title")
            Field(form.note, { text -> model.editRegister { it.copy(note = text) } }, "메모", "chat.register.note", minLines = 3)
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                form.attachments.forEach { file -> AttachmentChip(file) { model.dropRegisterAttachment(file.id) } }
                AttachButton("카메라", "chat.register.camera", !state.isSaving, pickers.camera)
                AttachButton("갤러리", "chat.register.gallery", !state.isSaving, pickers.gallery)
                AttachButton("파일", "chat.register.files", !state.isSaving, pickers.files)
            }
            Choice("다음 순서로 (맨 앞에 등록)", form.front, "chat.register.front") { on -> model.editRegister { it.copy(front = on) } }
            Choice("사전 조사 (읽기만 해요)", form.investigate, "chat.register.investigate") { on ->
                model.editRegister { it.copy(investigate = on) }
            }
            state.registerError?.let {
                Words(
                    it,
                    DesignTokens.Typography.captionSm,
                    color = DesignTokens.StatusColors.failure(),
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }.testTag("chat.register.error"),
                )
            }
            SheetPrimaryButton(AREA, if (state.isSaving) "저장 중" else "등록", !state.isSaving && !form.isEmpty && form.attachments.none { it.gone }, "chat.register.save") {
                model.register()
            }
            Chip("취소", tag = "chat.register.cancel", onClick = model::cancelRegister)
        }
    }
}

@Composable
private fun Choice(label: String, on: Boolean, tag: String, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().toggleable(value = on, role = Role.Checkbox, onValueChange = onChange).testTag(tag),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
    ) {
        Checkbox(checked = on, onCheckedChange = null)
        Words(label)
    }
}

/** Only the person decides what becomes of the topic another one takes over from. */
@Composable
internal fun ChatTopicSwitchDialog(switching: ChatTopicSwitch, model: ChatTopicsModel) {
    AlertDialog(
        onDismissRequest = model::cancelSwitch,
        containerColor = DesignTokens.Colors.surface(AREA),
        modifier = Modifier.testTag("chat.switch"),
        title = { Words("진행 중인 주제를 어떻게 할까요?", DesignTokens.Typography.bodyLg, FontWeight.Bold) },
        text = {
            Words(
                "「${switching.activeTitle.ifBlank { "지금 주제" }}」을 정하면 " +
                    "「${switching.title.ifBlank { "고른 주제" }}」을 시작해요.",
            )
        },
        confirmButton = {
            Column(horizontalAlignment = Alignment.End) {
                listOf(
                    "마무리하고 시작" to ChatTopic.DONE,
                    "보류하고 시작" to ChatTopic.HELD,
                    "대기로 돌리고 시작" to ChatTopic.WAITING,
                ).forEach { (label, resolution) ->
                    TextButton(
                        onClick = { model.switchTopic(resolution) },
                        modifier = Modifier.testTag("chat.switch.$resolution"),
                    ) { Words(label, color = DesignTokens.Colors.accent(AREA)) }
                }
                TextButton(onClick = model::cancelSwitch, modifier = Modifier.testTag("chat.switch.cancel")) { Words("취소") }
            }
        },
    )
}

/** What a topic has gathered: its summary, look-up, notes and the tasks it is linked with. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ChatTopicDetailSheet(
    topic: ChatTopic,
    state: ChatTopicsUiState,
    tasks: ChatTasksUiState,
    model: ChatTopicsModel,
    onOpenTask: (ChatTask) -> Unit,
    onClose: () -> Unit,
) {
    var title by rememberSaveable(topic.id, topic.title) { mutableStateOf(topic.title) }
    var question by rememberSaveable(topic.id) { mutableStateOf("") }
    Sheet(area = AREA, onClose = onClose) {
        Column(
            Modifier.padding(DesignTokens.Spacing.lg).testTag("chat.topic.sheet"),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
        ) {
            Field(title, { title = it }, "주제 제목", "chat.topic.rename")
            if (title.isNotBlank() && title != topic.title) {
                Chip("제목 바꾸기", tag = "chat.topic.rename.save") { model.rename(topic.id, title) }
            }
            topic.summary?.let { summary ->
                Part(if (summary.stale) "요약 (그 뒤로 대화가 더 있었어요)" else "요약")
                listOf("합의" to summary.agreed, "결과" to summary.result, "미결" to summary.open, "다음" to summary.next)
                    .filter { it.second.isNotBlank() }
                    .forEach { (name, text) -> Words("$name: $text") }
            }
            Part("사전 조사")
            topic.investigation?.let { look ->
                Muted(investigationLabel(look), Modifier.testTag("chat.topic.investigation"))
                if (look.question.isNotBlank()) Muted("물어본 것: ${look.question}")
                if (look.result.isNotBlank()) Words(look.result)
            }
            if (topic.investigation?.isOngoing != true && !topic.isDone) {
                Field(question, { question = it }, "무엇을 조사할까요? (비워도 돼요)", "chat.topic.question")
                Chip(
                    if (topic.investigation == null) "읽기만 하는 조사 시작" else "다시 조사",
                    tag = "chat.topic.investigate",
                ) { model.investigate(topic.id, question) }
            }
            if (topic.notes.isNotEmpty()) {
                Part("메모")
                topic.notes.forEach { note ->
                    Column(Modifier.testTag("chat.topic.note.${note.id}")) {
                        if (note.content.isNotBlank()) Words(note.content)
                        note.attachments.forEach { Muted(it.filename + " · " + formatAttachmentSize(it.bytes)) }
                        Muted(if (note.delivered) "AI에게 전달했어요" else "아직 전달하지 않았어요")
                    }
                }
            }
            TopicTasks(topic, state.topics, tasks, model, onOpenTask)
            state.error?.let { Notice(it.message, DesignTokens.StatusColors.failure(), "chat.topic.sheet.error", model::dismissNotice) }
        }
    }
}

/** The linked tasks, and the ones that can be linked. Nothing here changes a task. */
@Composable
private fun TopicTasks(
    topic: ChatTopic,
    topics: List<ChatTopic>,
    tasks: ChatTasksUiState,
    model: ChatTopicsModel,
    onOpenTask: (ChatTask) -> Unit,
) {
    var moving by rememberSaveable(topic.id) { mutableStateOf<String?>(null) }
    var query by rememberSaveable(topic.id) { mutableStateOf("") }
    var shown by rememberSaveable(topic.id) { mutableIntStateOf(TASKS_OFFERED) }
    Part("관련 작업")
    topic.tasks.forEach { link ->
        val task = tasks.tasks.firstOrNull { it.id == link.taskId }
        val others = topics.filter { other -> other.id != topic.id && !other.isDone && other.tasks.none { it.taskId == link.taskId } }
        Words(link.title.ifBlank { task?.title ?: link.taskId })
        if (task != null) {
            Muted(
                if (link.taskId in tasks.reviews) "검토를 기다리고 있어요" else ChatTaskStatus.label(task.status),
                Modifier.testTag("chat.topic.task.status.${link.taskId}"),
            )
        }
        Chips {
            if (task != null) Chip("열기", tag = "chat.topic.task.open.${link.taskId}") { onOpenTask(task) }
            if (others.isNotEmpty()) {
                Chip("다른 주제로 옮기기", tag = "chat.topic.task.move.${link.taskId}") {
                    moving = if (moving == link.taskId) null else link.taskId
                }
            }
            Chip("연결 해제", tag = "chat.topic.task.unlink.${link.taskId}") { model.unlinkTask(topic.id, link.taskId) }
        }
        if (moving == link.taskId) {
            Muted("어느 주제로 옮길까요? 다른 주제에 이어 둔 것은 그대로예요.")
            Chips {
                others.forEach { other ->
                    Chip(other.named(), tag = "chat.topic.task.move.${link.taskId}.${other.id}") {
                        moving = null
                        model.moveTask(topic.id, other.id, link.taskId)
                    }
                }
            }
        }
    }
    val linked = topic.tasks.map { it.taskId }.toSet()
    val offered = tasks.tasks.filter { it.id !in linked && it.title.contains(query.trim(), ignoreCase = true) }
    tasks.error?.let { Muted("작업 목록을 읽지 못했어요. 이어 둔 작업은 그대로예요.", Modifier.testTag("chat.topic.task.error")) }
    if (tasks.tasks.size - linked.size > TASKS_OFFERED || query.isNotEmpty()) {
        Field(query, { query = it }, "연결할 작업 찾기", "chat.topic.task.search")
    }
    if (tasks.error == null && offered.isEmpty()) {
        Muted(
            when {
                !tasks.hasLoaded -> "작업 목록을 불러오는 중이에요."
                query.isNotBlank() -> "찾는 작업이 없어요."
                else -> "더 연결할 작업이 없어요."
            },
        )
    }
    Chips {
        offered.take(shown).forEach { task ->
            Chip("＋ " + task.title, tag = "chat.topic.task.link.${task.id}") { model.linkTask(topic.id, task.id) }
        }
        if (offered.size > shown) {
            Chip("작업 더 보기", tag = "chat.topic.task.more") { shown += TASKS_OFFERED }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Chips(content: @Composable () -> Unit) = FlowRow(
    horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
) { content() }

@Composable
private fun Part(name: String) = Words(name, weight = FontWeight.Bold, modifier = Modifier.semantics { heading() })

/** The other way round: the topics [taskId] is linked with, over the task's own detail. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ChatTaskTopics(taskId: String, state: ChatTopicsUiState, onOpen: (Long) -> Unit) {
    val linked = state.topics.filter { topic -> topic.tasks.any { it.taskId == taskId } }
    if (linked.isEmpty()) return
    FlowRow(
        Modifier.fillMaxWidth().padding(DesignTokens.Spacing.md).testTag("chat.task.topics"),
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        linked.forEach { topic ->
            Chip("주제: ${topic.named()} · ${topic.stateLabel}", tag = "chat.task.topic.${topic.id}") { onOpen(topic.id) }
        }
    }
}
