package com.dlddu.pocketaide.chat

import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.FlowRowScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDownward
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.outlined.Archive
import androidx.compose.material.icons.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.StopCircle
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.approvals.ApprovalDecision
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.AreaLabel
import com.dlddu.pocketaide.designsystem.components.Sheet
import com.dlddu.pocketaide.designsystem.components.PlainTextField

// docs/mockups/screen-chat-text.html — header, bubbles, composer. The header's
// three actions sync the conversation on demand, refresh plugin skills (one
// conversation, no "new chat") and archive the session answering it, and the
// composer's round button sends (voice mode is not built yet).
private val CHAT_AREA = Area.AiChat
private val HEADER_BUTTON_SIZE = 36.dp
private val HEADER_ICON_SIZE = 16.dp
private val HEADER_LABEL_GAP = 2.dp
private val HEADER_COUNT_BASELINE = 3.dp

// In sp, so it grows with the words it keeps room for.
private val TITLE_LEAST = 80.sp

// At ordinary type. Under this the header and the topic bar share one scrolling part.
private val SHORT_ROOM = 200.dp
private val SHORT_WINDOW = 400.dp
private const val TOP_SHARE = 0.4f
private val AVATAR_SIZE = 28.dp
private val BUBBLE_TAIL = 6.dp
private val BUBBLE_VERTICAL = 10.dp
private val COMPOSER_VERTICAL = 10.dp
private val SEND_SIZE = 44.dp
private val SEND_ICON_SIZE = 18.dp
private val SPINNER_SIZE = 16.dp
private val SPINNER_STROKE = 2.dp
private val RULE_WIDTH = 1.dp
private val DOT_SIZE = 6.dp
private const val ME_MAX_FRACTION = 0.80f
private const val AI_MAX_FRACTION = 0.82f
private const val COMPOSER_MAX_LINES = 6
private const val AVATAR_FILL_OPACITY = 0.15f
private const val MUTED_OPACITY = 0.55f
private const val CHIP_TEXT_OPACITY = 0.75f
private const val DISABLED_OPACITY = 0.4f

@Composable
fun ChatScreen(api: ApiClient, onManualApprovalDecided: () -> Unit = {}) {
    val context = LocalContext.current.applicationContext
    val viewModel: ChatViewModel = viewModel(key = "chat") {
        // The pins are this device's own, so the only store the real screen
        // gets is the device's settings — no request carries them and no other
        // device sees them (user decision, 2026-11-25).
        ChatViewModel(
            api,
            SharedPreferencesChatTaskPinStore(context),
            topicStore = SharedPreferencesChatTopicStore(context, api.baseUrl.toString()),
        )
    }
    val whole by viewModel.state.collectAsStateWithLifecycle()
    val topics by viewModel.topics.state.collectAsStateWithLifecycle()
    // What is on screen: the whole conversation, or one topic's part of it.
    val state = topics.view(whole)
    val tasks by viewModel.tasks.collectAsStateWithLifecycle()
    val taskReviewAnswer by viewModel.taskReviewAnswer.collectAsStateWithLifecycle()
    val taskTurns by viewModel.taskTurns.collectAsStateWithLifecycle()
    val taskMaterials by viewModel.taskMaterials.collectAsStateWithLifecycle()
    val taskManualApproval by viewModel.taskManualApproval.collectAsStateWithLifecycle()
    val draft by viewModel.draft.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current
    // Two things on this screen outlive a fold, a rotation and a trip through
    // the back stack — and more than that, because stepping to another tab
    // takes this whole screen out of composition. So the view model keeps both,
    // beside the reading position it already holds for the same reason:
    //  - the composer's draft, read above, which is one unsent sentence
    //    (PRD-AI채팅.AC14);
    //  - and where the task panel is standing — its open/closed choice, how its
    //    list is narrowed, which task's detail is open, and which column of the
    //    rail the window is standing on (PRD-AI채팅.AC10).
    // Coming back stands on the same task's detail — which is the rail's third
    // column, so the column has to come back with it — and a fold or a rotation
    // still must not silently widen a narrowed list or close a task the user
    // was working on. The column is read here, outside the width branch, so a
    // window that grows or shrinks keeps the step it was on.
    val panel by viewModel.panel.collectAsStateWithLifecycle()
    val openTaskId = panel.openTaskId
    // Whether the open task's exchanges are open. It is not saved across a
    // fold or a rotation on purpose: reopening them is one tap, and restoring
    // them open would read a long exchange that nobody asked for again. Closed
    // is also what stepping into a task and switching tasks give, which is set
    // beside the draft below.
    var turnsOpen by remember { mutableStateOf(false) }
    // The request being written is its own draft, separate from the chat
    // composer's — storing one never touches the other. The key beside it is
    // this draft's identity on the ledger: the backend stores one row per key,
    // so a retry after an answer the app never saw cannot leave two requests,
    // and a new key is drawn only once a request has actually been stored.
    var requestDraft by rememberSaveable { mutableStateOf("") }
    var requestKey by rememberSaveable { mutableStateOf(newTaskReviewAnswerKey()) }
    // The turn the draft's sentence was offered on, so the stored request can
    // name it — that turn still being the task's latest is what the platform
    // checks a pick against. The provenance holds only while the draft is
    // still that sentence word for word: editing it makes the words the
    // person's own, and it is then stored as free text. Kept beside the draft
    // rather than derived from the task, so the pick the person made survives
    // the task being read again under them.
    var requestChoiceTurnId by rememberSaveable { mutableStateOf(0L) }
    var requestChoiceText by rememberSaveable { mutableStateOf("") }
    // One list state each for the conversation and the task list, held above the
    // layout branch, so both reading positions survive folding, unfolding,
    // collapsing the panel and stepping into a task and back.
    // One per topic, and a new one once its messages are in: a position can only
    // be taken up again in a list that holds the message it names.
    val read = whole.hasLoaded && (topics.topicId == 0L || topics.page.isRead)
    val messageList = key(topics.topicId, read) { rememberLazyListState() }
    val messageMemory = key(topics.topicId, read) {
        remember { if (read) viewModel.topics.memory(topics.topicId, viewModel.scrollMemory) else ChatScrollMemory() }
    }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { viewModel.keepReading() }
    DisposableEffect(viewModel) { onDispose { viewModel.keepReading() } }
    val taskList = rememberLazyListState()
    // The session the confirmation was drawn for. Held rather than read again
    // when the person confirms: drawing the confirmation and tapping it are two
    // steps, and if another session took over the conversation in between the
    // server must refuse rather than archive the one that took over (AC15).
    // Not saved across a fold or a rotation — a confirmation nobody is looking
    // at any more is one the person should be shown again.
    var archiveTarget by remember { mutableStateOf<String?>(null) }

    // The monitor panel's own reading position and its open/closed choice, held
    // here for the same reason the task panel's are: opening one turn's log on
    // top of the panel, or folding the device under it, must not scroll it back
    // to the start or close it.
    val monitorList = rememberLazyListState()
    val monitor by viewModel.monitor.collectAsStateWithLifecycle()
    val monitorLog by viewModel.monitorLog.collectAsStateWithLifecycle()
    var monitorOpen by rememberSaveable { mutableStateOf(false) }

    // Which request the stop sheet has named and the words for it. Held here
    // beside the composer's draft and the task request's, because the three are
    // three different sentences and writing one must never touch another.
    //
    // The key beside them is this intent's identity: the same id with the same
    // words is answered from the first delivery, so a retry after an answer the
    // app never saw cannot tell the turn twice. It is drawn when the sheet
    // opens, when a different request is named, and after a delivery — never
    // when the send button is tapped, which is what makes a retry of those same
    // words one intent rather than two.
    val requests by viewModel.requests.collectAsStateWithLifecycle()
    val stop by viewModel.stop.collectAsStateWithLifecycle()
    var stopPickedKey by rememberSaveable { mutableStateOf("") }
    var stopDraft by rememberSaveable { mutableStateOf("") }
    var stopKey by rememberSaveable { mutableStateOf(newStopIntentKey()) }

    LaunchedEffect(viewModel, lifecycleOwner) {
        lifecycleOwner.lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) { viewModel.pollWhileVisible() }
    }

    val openTask = tasks.tasks.firstOrNull { it.id == openTaskId }
    // Back from the approval inbox or another app, a request may have been
    // decided there, and the task's own signal does not move for that.
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        openTask?.let { viewModel.reloadTaskManualApproval(it) }
    }
    // A task the ledger no longer carries — finished and dropped, or a session
    // we can no longer read — closes for good rather than waiting to reappear
    // under a request the user wrote against the row it used to be. Only once
    // the panel has an answer, so a read in flight closes nothing.
    LaunchedEffect(openTaskId, tasks.hasLoaded, openTask == null) {
        if (openTaskId != null && openTask == null && tasks.hasLoaded) {
            viewModel.closeTask()
            requestDraft = ""
            requestKey = newTaskReviewAnswerKey()
            requestChoiceTurnId = 0L
            requestChoiceText = ""
            turnsOpen = false
            viewModel.dismissTaskReviewAnswer()
            viewModel.clearTaskTurns()
            viewModel.clearTaskMaterials()
            viewModel.clearTaskManualApproval()
        }
    }

    // Diagnostics for the reported fault: a tap or a long press on a long AI
    // bubble does nothing while the same gesture on a short one works. The
    // recorder and the wrapped URI handler are provided here so the screen's
    // own functions keep their signatures, and both are no-ops as far as the
    // gesture is concerned — they watch and write down, never consume.
    val diagnosticsScope = rememberCoroutineScope()
    val diagnostics = remember(viewModel) { ApiChatDiagnostics(api, diagnosticsScope) }
    val bubbleZones = remember(viewModel) { ChatBubbleZoneRegistry() }
    DisposableEffect(diagnostics) { onDispose { diagnostics.flush() } }
    // Opening the screen is what starts a trial, so the buffer is emptied here
    // rather than left to age out: a window that still holds the last trial
    // reaches the per-user cap partway through this one and drops its
    // beginning, which is the part that says where the gesture started. A
    // failure leaves the old events in place — the reader sees them with their
    // own timestamps, which is better than a trial that silently never ran.
    LaunchedEffect(diagnostics) { runCatching { api.clearChatDiagnostics() } }

    CompositionLocalProvider(
        LocalChatDiagnostics provides diagnostics,
        LocalChatBubbleZones provides bubbleZones,
        LocalUriHandler provides RecordingUriHandler(LocalUriHandler.current, diagnostics),
    ) {
    ChatPanes(
        state = state,
        tasks = tasks,
        draft = draft.text,
        onDraftChange = viewModel::editDraft,
        onSend = viewModel::send,
        onSync = viewModel::sync,
        onRefresh = viewModel::refreshPlugins,
        // The tap only asks; nothing is handed back until the confirmation is
        // answered. The session it names is the one on screen right now.
        onArchiveRequested = { state.sessionId.takeIf { it.isNotEmpty() }?.let { archiveTarget = it } },
        onDismissNotice = viewModel::dismissNotice,
        onDismissArchiveError = viewModel::dismissArchiveError,
        onCancelQueued = viewModel::cancelQueued,
        onLoadOlder = { if (topics.topicId == 0L) viewModel.loadOlder() else viewModel.topics.loadOlder() },
        onLoadNewer = viewModel.topics::loadNewer,
        onLeavePast = viewModel.topics::leavePast,
        onAttach = viewModel::attach,
        onAttachRefused = viewModel::reportAttachmentRefusal,
        onRemoveAttachment = viewModel::removeAttachment,
        onDismissAttachmentError = viewModel::dismissAttachmentError,
        listState = messageList,
        memory = messageMemory,
        reach = viewModel::reach,
        topics = topics,
        topicModel = viewModel.topics,
        onSendGeneral = viewModel::sendGeneral,
        onRecheckQueued = viewModel::recheckQueued,
        panelOpen = panel.open,
        onTogglePanel = viewModel::togglePanel,
        stage = panel.railStage,
        onStage = viewModel::stepRail,
        pollTasks = {
            lifecycleOwner.lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
                viewModel.pollTasksWhileVisible()
            }
        },
        taskListState = taskList,
        monitor = monitor,
        monitorLog = monitorLog,
        monitorOpen = monitorOpen,
        onToggleMonitor = { monitorOpen = !monitorOpen },
        monitorListState = monitorList,
        // The summary line is on screen whenever the chat tab is, and the read
        // behind it is passive on the platform's side — it restores nothing and
        // asks the monitor for nothing. The log read is not polled at all: it
        // reaches the monitor's own conversation, which can wake the session.
        pollMonitor = {
            lifecycleOwner.lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
                viewModel.pollMonitorWhileVisible()
            }
        },
        onRetryMonitor = viewModel::retryMonitor,
        onSetMonitorRound = viewModel::setMonitorRound,
        onOpenMonitorLog = viewModel::openMonitorLog,
        onCloseMonitorLog = viewModel::closeMonitorLog,
        onRetryMonitorLog = viewModel::retryMonitorLog,
        requests = requests,
        stop = stop,
        stopPickedKey = stopPickedKey,
        // Naming a different request drops the words written for the one
        // before it: a sentence about one request is not an instruction about
        // another, and carrying it over would be exactly the mix-up this path
        // exists to prevent. The key goes with them.
        onPickRequest = { picked ->
            if (picked != stopPickedKey) {
                stopPickedKey = picked
                stopDraft = ""
                stopKey = newStopIntentKey()
            }
        },
        stopDraft = stopDraft,
        onStopDraftChange = { stopDraft = it },
        // The words are cleared only once the running turn was handed them, and
        // the next intent gets a new key then. A refusal leaves them exactly as
        // written — the request they were for had moved on, and the person may
        // want to aim the same sentence at one that is actually running.
        onSendStop = {
            viewModel.stopRequest(
                key = stopPickedKey,
                intentId = stopKey,
                text = stopDraft,
                onDelivered = {
                    stopDraft = ""
                    stopKey = newStopIntentKey()
                    stopPickedKey = ""
                },
            )
        },
        onOpenRequests = {
            stopPickedKey = ""
            stopDraft = ""
            stopKey = newStopIntentKey()
            viewModel.openRequests()
        },
        onRetryRequests = viewModel::retryRequests,
        onCloseRequests = {
            stopPickedKey = ""
            stopDraft = ""
            viewModel.closeRequests()
        },
        // The chosen status is still read through the normaliser. It now comes
        // from the view model rather than the fold, so a status this build
        // draws no chip for can no longer arrive from an older build's saved
        // value — but the guard is what says the list is never narrowed to a
        // status with no chip to press to widen it again, and that is still
        // the rule.
        filter = ChatTaskFilter(ChatTaskStatus.normaliseFilter(panel.filter.status), panel.filter.hideFinished),
        onFilterChange = viewModel::narrowTasks,
        onTogglePin = viewModel::toggleTaskPin,
        openTask = openTask,
        onOpenTask = { task ->
            // 레일도 함께 상세 칸으로 간다 — 그 한 걸음은 `openTask` 안에 있다.
            viewModel.openTask(task.id)
            // A new task starts with an empty request rather than the last
            // one's words, which belonged to a different task — and with its
            // own key, so the two are never stored as one.
            requestDraft = ""
            requestKey = newTaskReviewAnswerKey()
            requestChoiceTurnId = 0L
            requestChoiceText = ""
            // And with its exchanges closed, so stepping into a task reads
            // none of them — what is being asked is what the person came for.
            // Switching from another task closes them for the same reason, and
            // drops the page that was read for that other task.
            turnsOpen = false
            viewModel.dismissTaskReviewAnswer()
            viewModel.clearTaskTurns()
        },
        onCloseTask = {
            viewModel.closeTask()
            turnsOpen = false
            viewModel.dismissTaskReviewAnswer()
            viewModel.clearTaskTurns()
            viewModel.clearTaskMaterials()
            viewModel.clearTaskManualApproval()
        },
        taskReviewAnswer = taskReviewAnswer,
        requestDraft = requestDraft,
        onRequestDraftChange = {
            requestDraft = it
            // Edited by hand, so it is no longer the session's sentence: the
            // provenance goes with it, and the words are stored as the
            // person's own free text.
            if (!chatTaskPickHolds(it, requestChoiceText)) {
                requestChoiceTurnId = 0L
                requestChoiceText = ""
            }
        },
        onChoicePicked = { choice ->
            requestDraft = choice.requestText
            // The turn comes from the task the choices were read with, which is
            // the turn they were offered on. A choice carries no id of its own:
            // which turn a pick answers is the one fact that decides whether it
            // is still current.
            requestChoiceTurnId = openTask?.choiceTurnId ?: 0L
            requestChoiceText = choice.requestText
        },
        turns = taskTurns,
        turnsOpen = turnsOpen,
        onToggleTurns = { turnsOpen = !turnsOpen },
        // Reads one page of this one task's exchanges, and only when the pane
        // is not already holding them — the view model compares the task row's
        // own exchange signal, so reopening after nothing happened asks for
        // nothing. Retry is the one that reads regardless.
        onLoadTurns = { openTask?.let { viewModel.loadTaskTurns(it) } },
        onRetryTurns = { openTask?.let { viewModel.reloadTaskTurns(it) } },
        onLoadMoreTurns = viewModel::loadMoreTaskTurns,
        materials = taskMaterials,
        // One read for the one open task, skipped when the pane already holds
        // this task's answer for the same exchange signal. Retry reads anyway.
        onLoadMaterials = { openTask?.let { viewModel.loadTaskMaterials(it) } },
        onRetryMaterials = { openTask?.let { viewModel.reloadTaskMaterials(it) } },
        manualApproval = taskManualApproval,
        // The same one read per open task, on the same signal.
        onLoadManualApproval = { openTask?.let { viewModel.loadTaskManualApproval(it) } },
        onRetryManualApproval = { openTask?.let { viewModel.reloadTaskManualApproval(it) } },
        onRequestManualApproval = { target, context ->
            openTask?.let { viewModel.requestTaskManualApproval(it, target, context) }
        },
        onDecideManualApproval = { target, request, decision ->
            openTask?.let {
                viewModel.decideTaskManualApproval(it, target, request.id, decision, onManualApprovalDecided)
            }
        },
        // The draft is cleared only once the backend has stored the request,
        // and the next request gets a new key then; a failure leaves both as
        // they are, so the same words retry as the same request.
        onStoreRequest = {
            openTask?.let { task ->
                viewModel.storeTaskReviewAnswer(
                    task = task,
                    requestID = requestKey,
                    request = requestDraft,
                    choiceTurnId = requestChoiceTurnId,
                    onStored = {
                        requestDraft = ""
                        requestKey = newTaskReviewAnswerKey()
                        requestChoiceTurnId = 0L
                        requestChoiceText = ""
                    },
                    // Refused because the task moved: the draft stays exactly
                    // as written and only the pick is dropped, so saving again
                    // stores those same words as the person's own.
                    onChoiceStale = {
                        requestChoiceTurnId = 0L
                        requestChoiceText = ""
                    },
                )
            }
        },
    )
    }

    archiveTarget?.let { target ->
        ArchiveConfirmDialog(
            onDismiss = { archiveTarget = null },
            onConfirm = {
                archiveTarget = null
                viewModel.archive(target)
            },
        )
    }
}

/**
 * Asks before handing the environment back (PRD-1 AC15).
 *
 * It says what goes and what stays: the environment is returned, and the
 * conversation is not — the next message restores this very session and
 * carries on (AC4). It is not the sessions tab's delete, so it does not
 * borrow its words about something that cannot be undone.
 */
@Composable
private fun ArchiveConfirmDialog(onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = DesignTokens.Colors.surface(CHAT_AREA),
        titleContentColor = ink,
        textContentColor = ink.copy(alpha = CHIP_TEXT_OPACITY),
        title = { Text("이 대화를 맡은 세션을 아카이브할까요?") },
        text = {
            Text(
                "환경을 반납하고 작업 내용은 보관해요. 대화 기록은 그대로이고, " +
                    "다음 메시지를 보내면 이 세션이 복원되어 이어져요.",
            )
        },
        confirmButton = {
            TextButton(
                onClick = onConfirm,
                modifier = Modifier.testTag("chat.archive.confirm"),
            ) {
                Text("아카이브", color = DesignTokens.Colors.accent(CHAT_AREA))
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.testTag("chat.archive.cancel")) {
                Text("취소", color = ink.copy(alpha = CHIP_TEXT_OPACITY))
            }
        },
        modifier = Modifier.testTag("chat.archive.confirm.dialog"),
    )
}

/**
 * The chat screen's layout: one pane in a narrow window, two in a wide one.
 *
 * The branch is taken from the window's own available width
 * (docs/design-system/tokens.md §6.1) — not from the device, the screen size or
 * the orientation — so a folded phone and a split window stay narrow while an
 * unfolded foldable goes wide even in portrait.
 */
@Composable
internal fun ChatPanes(
    state: ChatUiState,
    tasks: ChatTasksUiState,
    draft: String,
    onDraftChange: (String) -> Unit,
    onSend: () -> Unit,
    onSync: () -> Unit,
    onRefresh: () -> Unit,
    // Asks for the confirmation; the archive itself happens only once it is
    // answered (PRD-1 AC15).
    onArchiveRequested: () -> Unit,
    onDismissNotice: () -> Unit,
    onDismissArchiveError: () -> Unit,
    onCancelQueued: () -> Unit,
    // Defaulted like Messages' own callbacks, so a test about the task panel
    // does not have to say anything about reading the conversation's past.
    onLoadOlder: () -> Unit = {},
    onLoadNewer: () -> Unit = {},
    onLeavePast: () -> Unit = {},
    listState: androidx.compose.foundation.lazy.LazyListState,
    // Defaulted so a caller that only exercises the panes' layout gets a memory
    // of its own, which reads as "nothing remembered" and lands at the end.
    memory: ChatScrollMemory = remember { ChatScrollMemory() },
    reach: suspend (Long) -> ChatReach = { ChatReach.GONE },
    // Left out, nothing about topics is drawn, as with a server that has none.
    topics: ChatTopicsUiState = ChatTopicsUiState(),
    topicModel: ChatTopicsModel? = null,
    onSendGeneral: () -> Unit = {},
    onRecheckQueued: () -> Unit = {},
    panelOpen: Boolean,
    onTogglePanel: () -> Unit,
    // 레일 위의 자리와 그것을 옮기는 길. 기본값이 있어 레이아웃만 보는 호출자는
    // 첫 칸에서 시작한다.
    stage: ChatRailStage = ChatRailStage.Chat,
    onStage: (ChatRailStage) -> Unit = {},
    // Runs for exactly as long as the panel is on screen.
    pollTasks: suspend () -> Unit,
    taskListState: androidx.compose.foundation.lazy.LazyListState,
    // Where the separate monitor stands, and one of its turns. The summary line
    // is on screen in both layouts; the panel is the bottom sheet in a narrow
    // window and the side pane in a wide one.
    monitor: ChatMonitorUiState = ChatMonitorUiState(),
    monitorLog: ChatMonitorLogUiState = ChatMonitorLogUiState(),
    monitorOpen: Boolean = false,
    onToggleMonitor: () -> Unit = {},
    monitorListState: androidx.compose.foundation.lazy.LazyListState =
        androidx.compose.foundation.lazy.rememberLazyListState(),
    // Runs for as long as the summary line is on screen, which is the whole
    // time the chat tab is.
    pollMonitor: suspend () -> Unit = {},
    onRetryMonitor: () -> Unit = {},
    onSetMonitorRound: (Boolean) -> Unit = {},
    onOpenMonitorLog: (String) -> Unit = {},
    onCloseMonitorLog: () -> Unit = {},
    onRetryMonitorLog: () -> Unit = {},
    // The picker of in-flight requests and the one intent being conveyed
    // (AC12). The picked request and the words are held by the caller, beside
    // the composer's own draft, so opening and closing the sheet does not lose
    // either and the two drafts never touch.
    requests: ChatRequestsUiState = ChatRequestsUiState(),
    stop: ChatStopUiState = ChatStopUiState(),
    stopPickedKey: String = "",
    onPickRequest: (String) -> Unit = {},
    stopDraft: String = "",
    onStopDraftChange: (String) -> Unit = {},
    onSendStop: () -> Unit = {},
    onOpenRequests: () -> Unit = {},
    onRetryRequests: () -> Unit = {},
    onCloseRequests: () -> Unit = {},
    // The composer's photos (AC1): one picked file in, one id out, and the
    // message about a pick that could not be attached.
    onAttach: (String, ByteArray?) -> Unit = { _, _ -> },
    onAttachRefused: (ChatAttachmentError) -> Unit = {},
    onRemoveAttachment: (String) -> Unit = {},
    onDismissAttachmentError: () -> Unit = {},
    filter: ChatTaskFilter,
    onFilterChange: (ChatTaskFilter) -> Unit,
    onTogglePin: (ChatTask) -> Unit,
    // The task whose detail the right pane is showing, or null for the list.
    // Resolved from the ledger each read, so a task that leaves the ledger
    // closes rather than freezing on a row that no longer exists.
    openTask: ChatTask?,
    onOpenTask: (ChatTask) -> Unit,
    onCloseTask: () -> Unit,
    taskReviewAnswer: ChatTaskReviewAnswerUiState,
    requestDraft: String,
    onRequestDraftChange: (String) -> Unit,
    onChoicePicked: (ChatTaskChoice) -> Unit,
    turns: ChatTaskTurnsUiState,
    // Whether the open task's exchanges are open. Closed is where a task
    // starts, and closed means nothing of them has been read.
    turnsOpen: Boolean,
    onToggleTurns: () -> Unit,
    onLoadTurns: () -> Unit,
    onRetryTurns: () -> Unit,
    onLoadMoreTurns: () -> Unit,
    // What there is to review on the open task, read once for that task.
    materials: ChatTaskMaterialsUiState,
    onLoadMaterials: () -> Unit,
    onRetryMaterials: () -> Unit,
    // What the open task's pull requests are waiting on from a person, and the
    // request the pane can file for one of them.
    manualApproval: ChatTaskManualApprovalUiState,
    onLoadManualApproval: () -> Unit,
    onRetryManualApproval: () -> Unit,
    onRequestManualApproval: (ChatManualApprovalTarget, String) -> Unit,
    onDecideManualApproval: (ChatManualApprovalTarget, ChatManualApprovalRequest, ApprovalDecision) -> Unit,
    onStoreRequest: () -> Unit,
) {
    // Opening a recorded address is the platform's own browser handoff — the
    // app shows pull requests, it does not render them.
    val uriHandler = LocalUriHandler.current
    var topicDetailOpen by rememberSaveable { mutableStateOf(false) }
    BoxWithConstraints(
        Modifier
            .fillMaxSize()
            .background(DesignTokens.Colors.surface(CHAT_AREA))
            .imePadding()
            .testTag("chat.screen"),
    ) {
        // 중첩된 Column/Box 안에서는 BoxWithConstraints 의 maxWidth 가 암시적
        // 수신자로 잡히지 않는다. 창 폭은 여기서 한 번 집어 두고 그 값을 쓴다.
        val windowWidth = maxWidth
        val wide = isWideChatWindow(windowWidth)
        // In a wide window the monitor takes the side pane, which the task list
        // and a task's detail share: the three are steps in one pane, never two
        // panels stacked, so the conversation keeps its half either way.
        val monitorInPane = wide && monitorOpen
        // 모니터가 옆 칸을 차지하는 동안에는 레일을 쓰지 않는다 — 그때의 배치는
        // 예전 그대로 대화 | 모니터다.
        val railShown = !monitorInPane
        val reduceMotion = rememberReduceMotion()
        // 목록 칸이 창 안에 있을 때만 읽는다. 「보이지 않는 창은 네트워크를 쓰지
        // 않는다」는 계약은 레일이 되어도 같다.
        val panelShown = railShown && ChatRailStage.List in ChatRail.visible(stage, wide)

        // Polling follows what is on screen: this effect exists only while the
        // panel does, so a narrow window or a collapsed panel costs no requests
        // at all — cancelling it is what stops the reads.
        // A topic shows which of its linked tasks wait for a review, and its
        // detail which tasks can be linked, so those read the list as well.
        val topicTasksShown = topicDetailOpen ||
            (topics.topicId != 0L || topics.shelf != ChatShelf.NONE) && topics.topics.any { it.tasks.isNotEmpty() }
        if (panelShown || topicTasksShown) {
            LaunchedEffect(Unit) { pollTasks() }
        }
        // The summary line is on screen in both layouts, so its read runs with
        // the tab. It is the passive one.
        LaunchedEffect(Unit) { pollMonitor() }

        // Over the panes, except where a narrow window is too short to keep it
        // there: then it scrolls with the chat's header.
        val summaryInChat = !wide && railShown && stage == ChatRailStage.Chat && topics.shelf == ChatShelf.NONE &&
            maxHeight < SHORT_WINDOW * LocalDensity.current.fontScale
        val summaryLine = @Composable { ChatMonitorSummaryLine(state = monitor, onOpen = onToggleMonitor) }
        Column(Modifier.fillMaxSize()) {
        if (!summaryInChat) summaryLine()
        Box(Modifier.fillMaxWidth().weight(1f)) {
        if (railShown) {
            // 뒤로 가기는 레일을 한 칸 되돌린다. 첫 칸에서는 넘겨, 탭을 떠나는
            // 평소 동작이 된다.
            val previous = ChatRail.back(stage)
            BackHandler(enabled = previous != null) { previous?.let(onStage) }
            // 단계가 바뀌면 지금 무엇이 보이는지 말해 준다 — 화면이 미끄러지는
            // 것은 보이지 않는 사람에게는 아무 일도 아니기 때문이다.
            val view = LocalView.current
            LaunchedEffect(stage, wide) {
                view.announceForAccessibility(chatRailAnnouncement(stage, wide))
            }
            ChatRailPanes(
                stage = stage,
                wide = wide,
                window = windowWidth,
                reduceMotion = reduceMotion,
                chat = {
                    Conversation(
                        above = { if (summaryInChat) summaryLine() },
                        state = state,
                        draft = draft,
                        onDraftChange = onDraftChange,
                        onSend = onSend,
                        onSync = onSync,
                        onRefresh = onRefresh,
                        onArchiveRequested = onArchiveRequested,
                        onDismissNotice = onDismissNotice,
                        onDismissArchiveError = onDismissArchiveError,
                        onCancelQueued = onCancelQueued,
                        onLoadOlder = onLoadOlder,
                        onLoadNewer = onLoadNewer,
                        onLeavePast = onLeavePast,
                        listState = listState,
                        memory = memory,
                        reach = reach,
                        topics = topics,
                        topicModel = topicModel,
                        reviews = tasks.reviews,
                        onSendGeneral = onSendGeneral,
                        onRecheckQueued = onRecheckQueued,
                        onTopicDetail = { topicDetailOpen = true },
                        // 레일에는 접는 토글이 없다 — 다음 칸으로 나아가는 길만 있다.
                        panelOpen = null,
                        onTogglePanel = onTogglePanel,
                        onOpenRequests = onOpenRequests,
                        onAttach = onAttach,
                        onAttachRefused = onAttachRefused,
                        onRemoveAttachment = onRemoveAttachment,
                        onDismissAttachmentError = onDismissAttachmentError,
                        // 목록이 이미 창 안에 서 있으면(넓은 창의 ② 칸) 이 길은
                        // 걷어 낸다 — 누를 수 있는데 아무 일도 않는 버튼이 된다.
                        onOpenList = if (panelShown) {
                            null
                        } else {
                            { onStage(ChatRailStage.List) }
                        },
                        // 이미 고른 작업이 있으면 목록을 건너뛰고 바로 상세로.
                        onOpenDetail = if (openTask != null) {
                            { onStage(ChatRailStage.Detail) }
                        } else {
                            null
                        },
                        modifier = Modifier.fillMaxSize(),
                    )
                },
                list = {
                    ChatTaskPanel(
                        state = tasks,
                        filter = filter,
                        onFilterChange = onFilterChange,
                        onSelect = onOpenTask,
                        onTogglePin = onTogglePin,
                        listState = taskListState,
                    )
                },
                detail = {
                    if (openTask != null) Column(Modifier.fillMaxSize()) {
                        ChatTaskTopics(openTask.id, topics) { id ->
                            topicModel?.open(id)
                            onStage(ChatRailStage.Chat)
                        }
                        Box(Modifier.weight(1f)) {
                        ChatTaskDetailPane(
                            task = openTask,
                            draft = requestDraft,
                            onDraftChange = onRequestDraftChange,
                            onChoicePicked = onChoicePicked,
                            request = taskReviewAnswer,
                            turns = turns,
                            turnsOpen = turnsOpen,
                            onToggleTurns = onToggleTurns,
                            onLoadTurns = onLoadTurns,
                            onRetryTurns = onRetryTurns,
                            onLoadMoreTurns = onLoadMoreTurns,
                            materials = materials,
                            onLoadMaterials = onLoadMaterials,
                            onRetryMaterials = onRetryMaterials,
                            manualApproval = manualApproval,
                            onLoadManualApproval = onLoadManualApproval,
                            onRetryManualApproval = onRetryManualApproval,
                            onRequestManualApproval = onRequestManualApproval,
                            onDecideManualApproval = onDecideManualApproval,
                            onOpenArtifact = { artifact ->
                                if (artifact.openable) uriHandler.openUri(artifact.url)
                            },
                            onStore = onStoreRequest,
                            // 뒤로는 목록으로 — 고른 작업은 그대로 둔다. 그래야
                            // 목록의 선택 표시가 남고 「상세로 바로」가 살아 있다.
                            onBack = { onStage(ChatRailStage.List) },
                        )
                        }
                    }
                },
            )
        } else {
        // 모니터가 옆 칸일 때의 배치 — 예전 그대로 대화 | 모니터 1:1.
        Row(Modifier.fillMaxSize()) {
            Conversation(
                state = state,
                draft = draft,
                onDraftChange = onDraftChange,
                onSend = onSend,
                onSync = onSync,
                onRefresh = onRefresh,
                onArchiveRequested = onArchiveRequested,
                onDismissNotice = onDismissNotice,
                onDismissArchiveError = onDismissArchiveError,
                onCancelQueued = onCancelQueued,
                onLoadOlder = onLoadOlder,
                onLoadNewer = onLoadNewer,
                onLeavePast = onLeavePast,
                listState = listState,
                memory = memory,
                reach = reach,
                topics = topics,
                topicModel = topicModel,
                onSendGeneral = onSendGeneral,
                onRecheckQueued = onRecheckQueued,
                onTopicDetail = { topicDetailOpen = true },
                panelOpen = if (wide) panelOpen else null,
                onTogglePanel = onTogglePanel,
                onOpenRequests = onOpenRequests,
                onAttach = onAttach,
                onAttachRefused = onAttachRefused,
                onRemoveAttachment = onRemoveAttachment,
                onDismissAttachmentError = onDismissAttachmentError,
                modifier = Modifier.weight(DesignTokens.Split.paneWeight),
            )
            Box(
                Modifier
                    .fillMaxHeight()
                    .width(DesignTokens.Split.rule)
                    .background(DesignTokens.Colors.rule(CHAT_AREA)),
            )
            Box(Modifier.weight(DesignTokens.Split.paneWeight).fillMaxHeight()) {
                // Back belongs to the step the person took, so it returns to
                // the task pane rather than leaving the chat tab.
                BackHandler(onBack = onToggleMonitor)
                ChatMonitorPanel(
                    state = monitor,
                    listState = monitorListState,
                    onOpenLog = onOpenMonitorLog,
                    onRetry = onRetryMonitor,
                    onSetRound = onSetMonitorRound,
                )
            }
        }
        }
        }
        }

        // A narrow window has no second pane, so the monitor panel comes up from
        // the bottom over the conversation. It is a sheet rather than a tab of
        // its own because it is a step out of the conversation and back: closing
        // it leaves the composer's draft and both reading positions where they
        // were.
        if (!wide && monitorOpen) {
            Sheet(area = CHAT_AREA, onClose = onToggleMonitor) {
                Box(Modifier.fillMaxWidth().height(MONITOR_SHEET_HEIGHT)) {
                    ChatMonitorPanel(
                        state = monitor,
                        listState = monitorListState,
                        onOpenLog = onOpenMonitorLog,
                        onRetry = onRetryMonitor,
                        onSetRound = onSetMonitorRound,
                    )
                }
            }
        }
        // One turn's log, in both layouts: it is a step out of whichever surface
        // asked for it, and the only read here that reaches the monitor's own
        // conversation.
        ChatMonitorLogSheet(
            state = monitorLog,
            onClose = onCloseMonitorLog,
            onRetry = onRetryMonitorLog,
        )
        // Which request to wind down, in both layouts: naming one is a step out
        // of the conversation and back, and closing it leaves the composer's
        // draft and both reading positions where they were.
        ChatStopSheet(
            state = requests,
            stop = stop,
            pickedKey = stopPickedKey,
            onPick = onPickRequest,
            draft = stopDraft,
            onDraftChange = onStopDraftChange,
            onSend = onSendStop,
            onRetry = onRetryRequests,
            onClose = onCloseRequests,
        )
        if (topicModel != null) {
            ChatTopicRegisterSheet(topics, topicModel)
            topics.switching?.let { ChatTopicSwitchDialog(it, topicModel) }
            val topic = topics.topic
            if (topicDetailOpen && topic != null) {
                ChatTopicDetailSheet(
                    topic = topic,
                    state = topics,
                    tasks = tasks,
                    model = topicModel,
                    onOpenTask = {
                        topicDetailOpen = false
                        onOpenTask(it)
                    },
                    onClose = { topicDetailOpen = false },
                )
            }
        }
    }
}

// The monitor sheet's height in a narrow window. Bounded so the conversation
// behind it stays visible — the sheet is a glance at the monitor, not a screen
// the person has left the chat for.
private val MONITOR_SHEET_HEIGHT = 420.dp

/**
 * A fresh key for one request draft. It is the app's idempotency key on the
 * ledger, so it has to be unique per request and stable across a retry — which
 * is why it is drawn when a draft starts, not when the store button is tapped.
 */
private fun newTaskReviewAnswerKey(): String = "app-" + java.util.UUID.randomUUID().toString().replace("-", "")

/**
 * A fresh key for one stop intent. It is the idempotency key the backend and
 * the platform both hold the intent to, so it has to be unique per intent and
 * stable across a retry — drawn when the sheet opens or the named request
 * changes, never when the send button is tapped.
 */
private fun newStopIntentKey(): String = "stop-" + java.util.UUID.randomUUID().toString().replace("-", "")

/** The conversation pane: the whole chat screen in a narrow window, the left half in a wide one. */
@Composable
private fun Conversation(
    state: ChatUiState,
    draft: String,
    onDraftChange: (String) -> Unit,
    onSend: () -> Unit,
    onSync: () -> Unit,
    onRefresh: () -> Unit,
    onArchiveRequested: () -> Unit,
    onDismissNotice: () -> Unit,
    onDismissArchiveError: () -> Unit,
    onCancelQueued: () -> Unit,
    onLoadOlder: () -> Unit,
    onLoadNewer: () -> Unit = {},
    onLeavePast: () -> Unit = {},
    listState: androidx.compose.foundation.lazy.LazyListState,
    memory: ChatScrollMemory,
    reach: suspend (Long) -> ChatReach = { ChatReach.GONE },
    panelOpen: Boolean?,
    onTogglePanel: () -> Unit,
    onOpenRequests: () -> Unit = {},
    onAttach: (String, ByteArray?) -> Unit = { _, _ -> },
    onAttachRefused: (ChatAttachmentError) -> Unit = {},
    onRemoveAttachment: (String) -> Unit = {},
    onDismissAttachmentError: () -> Unit = {},
    // 레일의 다음 칸으로 나아가는 길. 목록은 언제나 열 수 있고, 상세는 이미 고른
    // 작업이 있을 때만 — 그때는 목록을 건너뛴다.
    onOpenList: (() -> Unit)? = null,
    onOpenDetail: (() -> Unit)? = null,
    topics: ChatTopicsUiState = ChatTopicsUiState(),
    topicModel: ChatTopicsModel? = null,
    onSendGeneral: () -> Unit = {},
    onRecheckQueued: () -> Unit = {},
    onTopicDetail: () -> Unit = {},
    reviews: Set<String> = emptySet(),
    above: @Composable () -> Unit = {},
    modifier: Modifier,
) {
    // The list of topics stands beside the conversation where this pane has the
    // room for two, and over it where it does not.
    val shelf = topicModel?.takeIf { topics.isOffered && topics.shelf != ChatShelf.NONE }
    BoxWithConstraints(modifier.fillMaxHeight()) {
    val beside = isWideChatWindow(maxWidth)
    Row(Modifier.fillMaxSize()) {
    if (shelf != null) {
        ChatTopicShelf(topics, shelf, reviews, beside, Modifier.weight(DesignTokens.Split.paneWeight).fillMaxHeight())
        if (beside) {
            Box(Modifier.fillMaxHeight().width(DesignTokens.Split.rule).background(DesignTokens.Colors.rule(CHAT_AREA)))
        }
    }
    if (shelf == null || beside) {
    Column(Modifier.weight(DesignTokens.Split.paneWeight).fillMaxHeight().testTag("chat.messages.pane")) {
        // What the composer leaves. Where that is too short for a header that
        // stays, the header scrolls with the topic bar under it, so nothing is
        // dropped and the messages keep the larger part.
        BoxWithConstraints(Modifier.weight(1f)) {
            val room = maxHeight
            val tight = room < SHORT_ROOM * LocalDensity.current.fontScale
            var headerHeight by remember { mutableIntStateOf(0) }
            Column(Modifier.fillMaxSize()) {
                Column(
                    if (tight) {
                        Modifier.heightIn(max = room * TOP_SHARE).verticalScroll(rememberScrollState())
                    } else {
                        Modifier
                    },
                ) {
                    Column(Modifier.onSizeChanged { headerHeight = it.height }) {
                        above()
                        Header(
                            state,
                            onSync = onSync,
                            onRefresh = onRefresh,
                            onArchiveRequested = onArchiveRequested,
                            panelOpen = panelOpen,
                            onOpenList = onOpenList,
                            onOpenDetail = onOpenDetail,
                            onTogglePanel = onTogglePanel,
                            onOpenRequests = onOpenRequests,
                        )
                        Box(Modifier.fillMaxWidth().height(RULE_WIDTH).background(DesignTokens.Colors.rule(CHAT_AREA)))
                    }
                    if (topicModel != null) {
                        val left = room - with(LocalDensity.current) { headerHeight.toDp() }
                        ChatTopicBar(topics, topicModel, reviews, if (tight) null else left * TOP_SHARE, onTopicDetail)
                    }
                }
                state.notice?.let {
                    Banner(it, DesignTokens.Colors.ink(CHAT_AREA), tag = "chat.notice", onDismiss = onDismissNotice)
                }
                state.error?.let { Banner(it.message, DesignTokens.StatusColors.failure(), tag = "chat.error", onDismiss = null) }
                // Its own banner, dismissable: an archive that did not happen is about
                // the action the person just took, not about the conversation being
                // broken — and 「아카이브 꺼짐」 is not a failure at all (PRD-11 AC8).
                state.archiveError?.let {
                    Banner(
                        it.message,
                        if (it == ChatArchiveError.DISABLED) DesignTokens.Colors.ink(CHAT_AREA) else DesignTokens.StatusColors.failure(),
                        tag = "chat.archive.error",
                        onDismiss = onDismissArchiveError,
                    )
                }
                key(memory) {
                    Messages(
                        state,
                        Modifier.weight(1f),
                        listState,
                        onCancelQueued = onCancelQueued,
                        onRecheckQueued = onRecheckQueued,
                        onLoadOlder = onLoadOlder,
                        onLoadNewer = onLoadNewer,
                        onLeavePast = onLeavePast,
                        memory = memory,
                        reach = reach,
                        emptyText = if (topics.topicId == 0L) EMPTY_CHAT else "아직 이 주제로 나눈 대화가 없어요.",
                    )
                }
            }
        }
        Composer(
            topics = topics,
            topicModel = topicModel,
            onSendGeneral = onSendGeneral,
            draft = draft,
            onDraftChange = onDraftChange,
            state = state,
            onSend = onSend,
            onAttach = onAttach,
            onAttachRefused = onAttachRefused,
            onRemoveAttachment = onRemoveAttachment,
            onDismissAttachmentError = onDismissAttachmentError,
        )
    }
    }
    }
    }
}

private const val EMPTY_CHAT = "무엇이든 물어보세요. 첫 메시지를 보내면 ChatGPT 로그인 안내가 이 대화에 나와요."

@Composable
private fun Header(
    state: ChatUiState,
    onSync: () -> Unit,
    onRefresh: () -> Unit,
    onArchiveRequested: () -> Unit,
    // panelOpen is null in a narrow window, which has no second pane to open,
    // so no toggle is drawn there at all.
    panelOpen: Boolean? = null,
    onOpenList: (() -> Unit)? = null,
    onOpenDetail: (() -> Unit)? = null,
    onTogglePanel: () -> Unit = {},
    onOpenRequests: () -> Unit = {},
) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    TitleBesideActions(
        Modifier
            .fillMaxWidth()
            .padding(
                start = DesignTokens.Spacing.xl,
                end = DesignTokens.Spacing.xl,
                top = DesignTokens.Spacing.sm,
                bottom = DesignTokens.Spacing.md,
            ),
        title = {
        Column(verticalArrangement = Arrangement.spacedBy(HEADER_LABEL_GAP)) {
            AreaLabel(area = CHAT_AREA, text = "AI 채팅")
            Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.Bottom) {
                Text(
                    state.conversation?.title?.takeIf { it.isNotBlank() } ?: "새 대화",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.h2, FontWeight.Bold),
                    color = ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false).testTag("chat.header.title"),
                )
                Text(
                    "${state.messages.size}개의 메시지",
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                    color = ink.copy(alpha = MUTED_OPACITY),
                    modifier = Modifier.padding(bottom = HEADER_COUNT_BASELINE).testTag("chat.header.count"),
                )
            }
        }
        },
        actions = {
        if (panelOpen != null) {
            PanelToggle(panelOpen, onTogglePanel, Modifier.align(Alignment.Bottom))
        }
        // 레일에서는 접는 토글 대신 다음 칸으로 가는 길이 선다.
        if (onOpenDetail != null) {
            RailStep(
                label = "상세로 바로",
                description = "보던 작업 상세로 바로 가기",
                tag = "chat.rail.toDetail",
                onClick = onOpenDetail,
                modifier = Modifier.align(Alignment.Bottom),
            )
        }
        if (onOpenList != null) {
            RailStep(
                label = "작업 목록",
                description = "작업 목록 열기",
                tag = "chat.rail.toList",
                onClick = onOpenList,
                modifier = Modifier.align(Alignment.Bottom),
            )
        }
        // 동기화·스킬 새로고침·세션 아카이브 아이콘 버튼을 간격으로 묶는다
        // (docs/design-system/components.md ScreenHeader action 슬롯, 허용 S10).
            // Always pressable, unlike the two beside it: what it opens is a
            // read that answers which of this person's requests are running,
            // and "none, the session is not awake" is one of its answers. A
            // button disabled while a reply is in progress would be dark
            // exactly when somebody wants to stop that reply.
            HeaderIconButton(
                enabled = true,
                isLoading = false,
                icon = Icons.Outlined.StopCircle,
                description = "진행 중인 요청 그만두기",
                tag = "chat.stop.button",
                onClick = onOpenRequests,
            )
            HeaderIconButton(
                enabled = state.canSync,
                isLoading = state.isSyncing,
                icon = Icons.Outlined.Sync,
                description = "대화 동기화",
                tag = "chat.sync.button",
                onClick = onSync,
            )
            HeaderIconButton(
                enabled = state.canRefresh,
                isLoading = state.isRefreshing,
                icon = Icons.Outlined.Refresh,
                description = "스킬 새로고침",
                tag = "chat.refresh.button",
                onClick = onRefresh,
            )
            // Disabled until a session answers this conversation (before the
            // first message there is nothing to hand back) and while the server
            // would refuse anyway. A tap only opens the confirmation, and the
            // loading state covers the archive itself — so repeated taps while
            // one is in flight send nothing (PRD-1 AC15).
            HeaderIconButton(
                enabled = state.canArchive,
                isLoading = state.isArchiving,
                icon = Icons.Outlined.Archive,
                description = "이 대화를 맡은 세션 아카이브",
                tag = "chat.archive.button",
                onClick = onArchiveRequested,
            )
        },
    )
}

/**
 * The actions at the end of the title's line, or under it where they would
 * leave it less than [TITLE_LEAST]. They wrap as well, so large type on a narrow
 * screen moves a button down and never squeezes one away.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TitleBesideActions(
    modifier: Modifier,
    title: @Composable () -> Unit,
    actions: @Composable FlowRowScope.() -> Unit,
) {
    Layout(
        content = {
            Box { title() }
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
                content = actions,
            )
        },
        modifier = modifier,
    ) { (titleSlot, actionSlot), constraints ->
        val loose = constraints.copy(minWidth = 0, minHeight = 0)
        val buttons = actionSlot.measure(loose)
        val left = constraints.maxWidth - buttons.width
        val beside = left >= TITLE_LEAST.roundToPx()
        val words = titleSlot.measure(if (beside) loose.copy(maxWidth = left) else loose)
        val gap = if (beside) 0 else DesignTokens.Spacing.xs.roundToPx()
        val height = if (beside) maxOf(words.height, buttons.height) else words.height + gap + buttons.height
        layout(constraints.maxWidth, height) {
            words.placeRelative(0, if (beside) height - words.height else 0)
            buttons.placeRelative(left, height - buttons.height)
        }
    }
}

/** Collapses and reopens the task panel. Wide layout only. */
/**
 * 레일의 다음 칸으로 가는 버튼. 접는 토글과 달리 **방향이 하나**라서, 화살표도
 * 오른쪽 하나뿐이다 — 누르면 창이 그쪽으로 밀린다.
 */
@Composable
private fun RailStep(
    label: String,
    description: String,
    tag: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val accent = DesignTokens.Colors.accent(CHAT_AREA)
    Row(
        modifier
            .clip(RoundedCornerShape(DesignTokens.Radius.chip))
            .border(RULE_WIDTH, accent, RoundedCornerShape(DesignTokens.Radius.chip))
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
            .semantics { contentDescription = description }
            .testTag(tag),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            label,
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = accent,
        )
        Icon(
            Icons.Outlined.KeyboardArrowRight,
            contentDescription = null,
            tint = accent,
            modifier = Modifier.size(HEADER_ICON_SIZE),
        )
    }
}

@Composable
private fun PanelToggle(open: Boolean, onToggle: () -> Unit, modifier: Modifier = Modifier) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    Box(
        modifier
            .size(HEADER_BUTTON_SIZE)
            .clip(CircleShape)
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), CircleShape)
            .clickable(role = Role.Button, onClick = onToggle)
            .semantics { contentDescription = if (open) "작업 패널 접기" else "작업 패널 펼치기" }
            .testTag("chat.tasks.toggle"),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            if (open) Icons.Outlined.KeyboardArrowRight else Icons.Outlined.KeyboardArrowLeft,
            contentDescription = null,
            tint = ink,
            modifier = Modifier.size(HEADER_ICON_SIZE),
        )
    }
}

@Composable
private fun HeaderIconButton(
    enabled: Boolean,
    isLoading: Boolean,
    icon: ImageVector,
    description: String,
    tag: String,
    onClick: () -> Unit,
) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    Box(
        Modifier
            .size(HEADER_BUTTON_SIZE)
            .alpha(if (enabled) 1f else DISABLED_OPACITY)
            .clip(CircleShape)
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), CircleShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description }
            .testTag(tag),
        contentAlignment = Alignment.Center,
    ) {
        if (isLoading) {
            CircularProgressIndicator(color = ink, strokeWidth = SPINNER_STROKE, modifier = Modifier.size(SPINNER_SIZE))
        } else {
            Icon(icon, contentDescription = null, tint = ink, modifier = Modifier.size(HEADER_ICON_SIZE))
        }
    }
}

@Composable
private fun Banner(text: String, color: Color, tag: String, onDismiss: (() -> Unit)?) {
    Text(
        text,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = color,
        modifier = Modifier
            .fillMaxWidth()
            .then(if (onDismiss != null) Modifier.clickable(onClick = onDismiss) else Modifier)
            .padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm)
            .testTag(tag),
    )
}

@Composable
internal fun Messages(
    state: ChatUiState,
    modifier: Modifier,
    // The caller owns the list state so the reading position survives the
    // layout changing — folding, unfolding, or collapsing the task panel.
    listState: androidx.compose.foundation.lazy.LazyListState = rememberLazyListState(),
    onCancelQueued: () -> Unit = {},
    onRecheckQueued: () -> Unit = {},
    onLoadOlder: () -> Unit = {},
    onLoadNewer: () -> Unit = {},
    onLeavePast: () -> Unit = {},
    emptyText: String = EMPTY_CHAT,
    // The default is a memory of its own, which reads as "nothing remembered"
    // and lands at the end — what a caller without a conversation to return to
    // wants. The screen passes the view model's, which outlives the tab.
    memory: ChatScrollMemory = remember { ChatScrollMemory() },
    reach: suspend (Long) -> ChatReach = { ChatReach.GONE },
) {
    // The queued bubble is one more item, so following the list end (AC9)
    // reaches it too — a message held for after the reply is the newest thing
    // on screen and must not sit below the fold.
    // What is being written or waiting comes after the newest message, so it is
    // not drawn while the list ends short of that.
    val pending = state.pending.takeUnless { state.hasNewer }
    val queued = state.queued.takeUnless { state.hasNewer }
    val bubbles = state.messages.size + (if (pending != null) 1 else 0) + (if (queued != null || state.hasNewer) 1 else 0)
    // The row that reads the conversation's past sits at the top of the list,
    // where the past is. It is an item like any other, so following the end has
    // to count it — the end is the list's last index, not the last bubble.
    //
    // Drawn from what can actually be read rather than from hasOlder alone, so
    // there is no handle for a page nobody can ask for; a read in flight and a
    // read that failed keep it there, as the spinner and the retry.
    val readsBack = state.canLoadOlder || state.isLoadingOlder || state.olderError != null
    val leading = if (readsBack) 1 else 0
    val follows = rememberFollowsListEnd(memory)
    FollowLatestMessage(listState, bubbles + leading, pending?.content, follows, endsAtNewest = !state.hasNewer)
    // Leaving a stretch of the past puts other messages on screen; meeting the
    // newest ones keeps its own, which is how the two are told apart.
    val pastFrom = remember { mutableStateOf<Long?>(null) }
    LaunchedEffect(state.hasNewer) {
        val first = state.messages.firstOrNull()?.id
        pastFrom.value?.let { if (!state.hasNewer && first != null && first > it) follows.value = true }
        pastFrom.value = first.takeIf { state.hasNewer }
    }
    // The reading position is remembered as a *message*, so the memory has to
    // be told how many items sit in front of them (AC11 · AC1 2026-11-28 개정).
    // Without that, the row above the first bubble would make the recorded
    // anchor and the restored index disagree by one — the conversation would
    // come back one message off whenever the handle is on screen.
    KeepReadingPosition(listState, state.messages, memory, follows, leading, reach)
    if (state.hasLoaded && bubbles == 0) {
        Box(modifier.fillMaxWidth().padding(DesignTokens.Spacing.xl), contentAlignment = Alignment.Center) {
            Text(
                emptyText,
                style = DesignTokens.Typography.style(DesignTokens.Typography.body),
                color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.empty"),
            )
        }
        return
    }
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val width = maxWidth
        // The viewport the bubbles are measured against, so a diagnostic event
        // can say whether the bubble under the finger was taller than it.
        CompositionLocalProvider(LocalChatViewportHeight provides maxHeight) {
        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .chatDiagnosticPointer(
                    surface = ChatDiagnosticSurface.LIST,
                    scrolling = { listState.isScrollInProgress },
                    streaming = { state.isReplying },
                )
                .testTag("chat.messages"),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(
                horizontal = DesignTokens.Spacing.xl,
                vertical = DesignTokens.Spacing.lg,
            ),
        ) {
            // Keyed, like the bubbles below it, so prepending a page does not
            // move what somebody is reading: the list finds the item it was
            // anchored on by its key and keeps it where it was (AC1 2026-11-28
            // 개정 · AC9 「앞선 메시지도 제자리에 있다」).
            if (readsBack) {
                item(key = "older") { PageHandle("older", "이전 대화 더 보기", state.isLoadingOlder, state.olderError, onLoadOlder) }
            }
            items(state.messages, key = { it.id }) { message ->
                if (message.isMine) {
                    MyMessage(message, Modifier.widthIn(max = width * ME_MAX_FRACTION))
                } else {
                    AiBubble(
                        if (message.isInvestigation) "사전 조사 결과\n" + message.content else message.content,
                        pending = false,
                        Modifier.widthIn(max = width * AI_MAX_FRACTION),
                    )
                }
            }
            pending?.let { pending ->
                item(key = "pending") {
                    AiBubble(pending.content, pending = true, Modifier.widthIn(max = width * AI_MAX_FRACTION))
                }
            }
            queued?.let { queued ->
                item(key = "queued") {
                    QueuedBubble(queued, onCancelQueued, onRecheckQueued, Modifier.widthIn(max = width * ME_MAX_FRACTION))
                }
            }
            if (state.hasNewer) {
                item(key = "newer") { PageHandle("newer", "이후 대화 더 보기", state.isLoadingNewer, state.newerError, onLoadNewer) }
            }
        }
        }
        // Outside the CompositionLocalProvider on purpose: `align` is a
        // BoxScope extension and that provider's body is not BoxScope.
        val showsListEnd by rememberShowsListEndButton(listState)
        if (showsListEnd || state.hasNewer) {
            ListEndButton(
                onClick = {
                    onLeavePast()
                    follows.value = true
                },
                modifier = Modifier.align(Alignment.BottomEnd).padding(DesignTokens.Spacing.lg),
            )
        }
    }
}

/**
 * The way back to the newest message, over the list's bottom corner. Filled
 * with the card colour rather than left transparent like the header's buttons:
 * it sits on top of message bubbles, and an outline alone would read as part
 * of whichever bubble happens to be behind it (design-system components.md §3,
 * `IconCircleButton.floating`). Taking it hands following back to the list, so
 * a reply that is still arriving is followed again from here on.
 */
@Composable
private fun ListEndButton(onClick: () -> Unit, modifier: Modifier) {
    Box(
        modifier
            .size(HEADER_BUTTON_SIZE)
            .clip(CircleShape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), CircleShape)
            // This button floats over the list's bottom corner, so a press it
            // takes is a press the bubble under it did not get. Which zone of
            // that bubble it covered is the whole question.
            .chatDiagnosticPointer(surface = ChatDiagnosticSurface.LIST_END_BUTTON)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { contentDescription = "맨 아래로" }
            .testTag("chat.listend.button"),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            Icons.Filled.ArrowDownward,
            contentDescription = null,
            tint = DesignTokens.Colors.ink(CHAT_AREA),
            modifier = Modifier.size(HEADER_ICON_SIZE),
        )
    }
}

/**
 * The end of a list that goes on past it: reading the conversation's past one
 * page at a time, back from the top or on from the bottom.
 *
 * Fetching, failed (tap to try again) and «there is more» are three different
 * things, and none of them takes the conversation off the screen — a read of
 * the past that fails leaves exactly what was being read.
 */
@Composable
private fun PageHandle(tag: String, label: String, isLoading: Boolean, error: ChatError?, onLoad: () -> Unit) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        when {
            isLoading -> CircularProgressIndicator(
                color = ink.copy(alpha = MUTED_OPACITY),
                strokeWidth = SPINNER_STROKE,
                modifier = Modifier.size(SPINNER_SIZE).testTag("chat.$tag.loading"),
            )

            error != null -> Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                Text(
                    error.message,
                    style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                    color = DesignTokens.StatusColors.failure(),
                    modifier = Modifier.testTag("chat.$tag.error"),
                )
                Chip("다시 시도", tag = "chat.$tag.retry", onClick = onLoad)
            }

            else -> Chip(label, tag = "chat.$tag.more", onClick = onLoad)
        }
    }
}

@Composable
private fun MyBubble(text: String, modifier: Modifier) {
    val shape = RoundedCornerShape(
        topStart = DesignTokens.Radius.bubble,
        topEnd = DesignTokens.Radius.bubble,
        bottomEnd = BUBBLE_TAIL,
        bottomStart = DesignTokens.Radius.bubble,
    )
    // Probed like the AI bubble: the report is about long bubbles, and the
    // user's own messages are the control — a gesture that works here and not
    // there says the fault is in what the AI bubble has and this does not.
    val zones = rememberChatBubbleZones()
    val diagnostics = LocalChatDiagnostics.current
    val ranges = remember(text) { chatLinkRanges(text) }
    var layout by remember { mutableStateOf<TextLayoutResult?>(null) }
    SelectionContainer {
        Text(
            withLinks(text, DesignTokens.Colors.card(CHAT_AREA)),
            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
            color = DesignTokens.Colors.card(CHAT_AREA),
            onTextLayout = { layout = it },
            modifier = modifier
                .clip(shape)
                .background(DesignTokens.Colors.ink(CHAT_AREA))
                .onGloballyPositioned { zones.bubble(it.chatRootRect()) }
                .chatDiagnosticPointer(surface = ChatDiagnosticSurface.MY_BUBBLE)
                .padding(horizontal = DesignTokens.Spacing.lg, vertical = BUBBLE_VERTICAL)
                .onGloballyPositioned { zones.text(it.chatRootRect()) }
                .chatDiagnosticLinkPointer(
                    layout = { layout },
                    ranges = { ranges },
                    digestOf = { diagnostics.digest(text.substring(it)) },
                )
                .testTag("chat.message.mine"),
        )
    }
}

/**
 * One of the user's own messages: the words, the files it carried, or both.
 *
 * A message that carried nothing renders exactly as it did before files could
 * be sent — the same single bubble, not a Column holding one — so the common
 * case keeps its layout and its diagnostic zones unchanged.
 *
 * With files, the chips go *under* the bubble: they are what the message
 * carried, and above the words they would read as something being composed. A
 * message of files with no words has no bubble at all rather than an empty
 * one, because an empty bubble is what this whole change exists to stop
 * showing.
 */
@Composable
private fun MyMessage(message: ChatMessage, modifier: Modifier) {
    if (message.attachments.isEmpty()) {
        MyBubble(message.content, modifier)
        return
    }
    Column(
        Modifier.fillMaxWidth().testTag("chat.message.mine.sent"),
        horizontalAlignment = Alignment.End,
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        if (message.content.isNotBlank()) {
            MyBubble(message.content, modifier)
        }
        message.attachments.forEach { SentAttachmentChip(it) }
    }
}

/**
 * What one sent file was, under the message that carried it.
 *
 * It looks like the composer's chip and does none of its things: no remove, no
 * tap. The photo itself is not here to show — the transfer copy is deleted a
 * day after the send — so the chip says the name, the format and the size,
 * which is what tells the sender which file this was.
 */
@Composable
private fun SentAttachmentChip(attachment: SentAttachment) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    val label = attachment.filename + " · " + attachment.kind.uppercase() +
        " · " + formatAttachmentSize(attachment.bytes)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        modifier = Modifier
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), shape)
            .padding(horizontal = DesignTokens.Spacing.sm, vertical = DesignTokens.Spacing.xs)
            .semantics { contentDescription = "보낸 첨부: " + label }
            .testTag("chat.message.attachment"),
    )
}

/** This bubble's entry in the screen's zone registry, dropped when it leaves. */
@Composable
private fun rememberChatBubbleZones(): ChatBubbleZoneHandle {
    val registry = LocalChatBubbleZones.current
    val handle = remember(registry) { ChatBubbleZoneHandle(registry) }
    DisposableEffect(handle) { onDispose { handle.forget() } }
    return handle
}

/** A message held for after the reply in progress (PRD-1 AC1, 2026-11-09
 * 개정) — dimmer than a sent bubble, with a cancel button while it waits. */
@Composable
private fun QueuedBubble(queued: ChatQueued, onCancel: () -> Unit, onRecheck: () -> Unit, modifier: Modifier) {
    val shape = RoundedCornerShape(
        topStart = DesignTokens.Radius.bubble,
        topEnd = DesignTokens.Radius.bubble,
        bottomEnd = BUBBLE_TAIL,
        bottomStart = DesignTokens.Radius.bubble,
    )
    val zones = rememberChatBubbleZones()
    Column(
        Modifier.fillMaxWidth().testTag("chat.message.queued"),
        horizontalAlignment = Alignment.End,
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            queued.content,
            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
            color = DesignTokens.Colors.card(CHAT_AREA),
            modifier = modifier
                .clip(shape)
                .background(DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = MUTED_OPACITY))
                .onGloballyPositioned { zones.bubble(it.chatRootRect()) }
                .chatDiagnosticPointer(surface = ChatDiagnosticSurface.QUEUED_BUBBLE)
                .padding(horizontal = DesignTokens.Spacing.lg, vertical = BUBBLE_VERTICAL)
                .onGloballyPositioned { zones.text(it.chatRootRect()) },
        )
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs), verticalAlignment = Alignment.CenterVertically) {
            Text(
                when {
                    queued.isUnconfirmed -> "접수 확인 안 됨"
                    queued.isRefused -> "보내지 못함"
                    else -> "대기 중"
                },
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = MUTED_OPACITY),
                modifier = Modifier.testTag("chat.queued.state"),
            )
            if (queued.isUnconfirmed || queued.isRefused) {
                Chip("다시 확인", tag = "chat.queued.recheck", onClick = onRecheck)
            }
            Chip("취소", tag = "chat.queued.cancel", onClick = onCancel)
        }
    }
}

@Composable
private fun AiBubble(text: String, pending: Boolean, modifier: Modifier) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    val rule = DesignTokens.Colors.rule(CHAT_AREA)
    val shape = RoundedCornerShape(
        topStart = DesignTokens.Radius.bubble,
        topEnd = DesignTokens.Radius.bubble,
        bottomEnd = DesignTokens.Radius.bubble,
        bottomStart = BUBBLE_TAIL,
    )
    val clipboard = LocalClipboardManager.current
    // The bubble's own height against the list's viewport. This is the only
    // thing meant to differ between the gesture that works and the one that
    // does not, so every event from this bubble carries it.
    val diagnostics = LocalChatDiagnostics.current
    val viewport = LocalChatViewportHeight.current
    val density = LocalDensity.current
    var ownHeight by remember { mutableStateOf(Dp.Unspecified) }
    val heightBucket: () -> String? = { chatBubbleBucketOrNull(ownHeight, viewport) }
    val zones = rememberChatBubbleZones()
    val trimmed = text.trim()
    val ranges = remember(trimmed) { chatLinkRanges(trimmed) }
    var layout by remember { mutableStateOf<TextLayoutResult?>(null) }
    Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.Bottom) {
        Avatar()
        Column(
            modifier
                .clip(shape)
                .background(DesignTokens.Colors.card(CHAT_AREA))
                .border(RULE_WIDTH, rule, shape)
                .onSizeChanged { ownHeight = with(density) { it.height.toDp() } }
                .onGloballyPositioned { zones.bubble(it.chatRootRect()) }
                .chatDiagnosticPointer(surface = ChatDiagnosticSurface.BUBBLE, bubbleHeight = heightBucket)
                .padding(horizontal = DesignTokens.Spacing.lg, vertical = DesignTokens.Spacing.md)
                .then(if (pending) Modifier.testTag("chat.message.pending") else Modifier.testTag("chat.message.ai")),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
        ) {
            if (text.isNotBlank()) {
                // The selection toolbar appearing is what says the text could
                // be selected at all; nothing about the selection itself is read.
                CompositionLocalProvider(
                    LocalTextToolbar provides RecordingTextToolbar(LocalTextToolbar.current, diagnostics, heightBucket),
                ) {
                    SelectionContainer(
                        Modifier
                            .onGloballyPositioned { zones.text(it.chatRootRect()) }
                            .chatDiagnosticPointer(
                                surface = ChatDiagnosticSurface.TEXT,
                                bubbleHeight = heightBucket,
                            ),
                    ) {
                        Text(
                            withLinks(trimmed, DesignTokens.Colors.accent(CHAT_AREA)),
                            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
                            color = ink,
                            onTextLayout = { layout = it },
                            modifier = Modifier.chatDiagnosticLinkPointer(
                                layout = { layout },
                                ranges = { ranges },
                                digestOf = { diagnostics.digest(trimmed.substring(it)) },
                                bubbleHeight = heightBucket,
                            ),
                        )
                    }
                }
            }
            if (pending) {
                Typing()
            } else {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .height(RULE_WIDTH)
                        .onGloballyPositioned { zones.rule(it.chatRootRect()) }
                        .background(rule),
                )
                Chip(
                    "복사",
                    modifier = Modifier.onGloballyPositioned { zones.chip(it.chatRootRect()) },
                ) {
                    diagnostics.record(
                        ChatDiagnosticEvent(
                            at = System.currentTimeMillis(),
                            kind = ChatDiagnosticKind.COPY_HANDLER,
                            surface = ChatDiagnosticSurface.CHIP,
                            bubbleHeight = heightBucket(),
                            zone = ChatDiagnosticZone.CHIP,
                        ),
                    )
                    clipboard.setText(AnnotatedString(text))
                }
            }
        }
    }
}

/** Web addresses become links the system opens in the browser. */
private fun withLinks(text: String, linkColor: Color): AnnotatedString {
    val ranges = chatLinkRanges(text)
    if (ranges.isEmpty()) return AnnotatedString(text)
    val style = TextLinkStyles(SpanStyle(color = linkColor, textDecoration = TextDecoration.Underline))
    return buildAnnotatedString {
        var at = 0
        for (range in ranges) {
            append(text.substring(at, range.first))
            val url = text.substring(range)
            withLink(LinkAnnotation.Url(url, style)) { append(url) }
            at = range.last + 1
        }
        append(text.substring(at))
    }
}

@Composable
private fun Avatar() {
    val accent = DesignTokens.Colors.accent(CHAT_AREA)
    Box(
        Modifier
            .padding(bottom = DesignTokens.Spacing.xs)
            .size(AVATAR_SIZE)
            .clip(CircleShape)
            // Beside the bubble's bottom-left, which is where the copy chip
            // is: a press the avatar sees is a press that missed the chip to
            // the left, and nothing else on the screen reports that.
            .chatDiagnosticPointer(surface = ChatDiagnosticSurface.AVATAR)
            .background(accent.copy(alpha = AVATAR_FILL_OPACITY)),
        contentAlignment = Alignment.Center,
    ) {
        Text("PA", style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold), color = accent)
    }
}

@Composable
private fun Typing() {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs), verticalAlignment = Alignment.CenterVertically) {
        Text(
            "입력 중",
            style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm).copy(fontStyle = FontStyle.Italic),
            color = ink.copy(alpha = MUTED_OPACITY),
        )
        repeat(3) {
            Box(Modifier.size(DOT_SIZE).clip(CircleShape).background(ink.copy(alpha = MUTED_OPACITY)))
        }
    }
}

@Composable
internal fun Chip(
    label: String,
    tag: String = "chat.message.copy",
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        modifier = modifier
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), shape)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
            .testTag(tag),
    )
}

private fun composerHint(state: ChatUiState, topics: ChatTopicsUiState): String = when {
    topics.composes == ChatComposes.NOTE -> "메모로 남겨요 — 시작하기 전까지 AI에게 전달하지 않아요"
    topics.composes == ChatComposes.NOTHING -> "마무리한 주제예요 — 이어서 말하려면 다시 시작해 주세요"
    state.queued?.isUnconfirmed == true -> "접수를 확인하지 못한 메시지가 있어요 — 다시 확인하거나 취소해 주세요"
    state.queued?.isRefused == true -> "보내지 못한 메시지가 있어요 — 다시 확인하거나 취소해 주세요"
    state.waitsElsewhere -> "다른 대화의 메시지가 기다리고 있어요 — 나간 뒤에 보낼 수 있어요"
    state.queued != null -> "대기 중인 메시지가 있어요 — 답이 끝나면 보낼게요"
    state.isReplying -> "답을 쓰는 중이에요 — 보내면 끝난 뒤 바로 전달돼요"
    else -> "ChatGPT 계정의 Codex가 답해요"
}

/** The three ways to pick a file, for the composer and for a topic being registered. */
internal class AttachPickers(val camera: () -> Unit, val gallery: () -> Unit, val files: () -> Unit)

@Composable
internal fun rememberAttachPickers(
    onAttach: (String, ByteArray?) -> Unit,
    onAttachRefused: (ChatAttachmentError) -> Unit,
): AttachPickers {
    val context = LocalContext.current
    // The camera writes into a file this app owns, so the URI has to exist
    // before the intent goes out and has to survive the trip.
    var capture by remember { mutableStateOf<android.net.Uri?>(null) }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { taken ->
        val uri = capture
        capture = null
        // taken is false when the person backed out of the camera — a cancel,
        // which is not an error and says nothing.
        if (taken && uri != null) {
            val picked = readPickedPhoto(context, uri, "photo.jpg")
            onAttach(picked.filename, picked.bytes)
        }
    }
    val cameraPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) {
            val (uri, _) = newCameraCaptureUri(context)
            capture = uri
            camera.launch(uri)
        } else {
            // Refusing the camera is a choice, not a fault: it is said as
            // itself, and the draft and any photos already attached stay.
            onAttachRefused(ChatAttachmentError.CAMERA_DENIED)
        }
    }
    // The photo picker needs no permission at all — the system picker returns a
    // URI already granted to this app (AC1's minimum-permission rule).
    val gallery = rememberLauncherForActivityResult(
        ActivityResultContracts.PickVisualMedia(),
    ) { uri ->
        if (uri != null) {
            val picked = readPickedPhoto(context, uri, "photo.jpg")
            onAttach(picked.filename, picked.bytes)
        }
    }
    // The document picker, filtered to the formats this build sends. A person
    // who switches the filter to "all files" and picks a PDF is refused by what
    // its bytes are, with a reason, rather than silently converted.
    val files = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) {
            val picked = readPickedPhoto(context, uri, "file")
            onAttach(picked.filename, picked.bytes)
        }
    }
    return AttachPickers(
        camera = { cameraPermission.launch(android.Manifest.permission.CAMERA) },
        gallery = {
            gallery.launch(
                androidx.activity.result.PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly),
            )
        },
        files = { files.launch(CHAT_ATTACHMENT_MIME_TYPES) },
    )
}

@OptIn(ExperimentalFoundationApi::class, ExperimentalLayoutApi::class)
@Composable
private fun Composer(
    draft: String,
    onDraftChange: (String) -> Unit,
    state: ChatUiState,
    onSend: () -> Unit,
    onAttach: (String, ByteArray?) -> Unit = { _, _ -> },
    onAttachRefused: (ChatAttachmentError) -> Unit = {},
    onRemoveAttachment: (String) -> Unit = {},
    onDismissAttachmentError: () -> Unit = {},
    topics: ChatTopicsUiState = ChatTopicsUiState(),
    topicModel: ChatTopicsModel? = null,
    onSendGeneral: () -> Unit = {},
) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    // Words, photos, or both — a photo on its own is a message too.
    val canSend = state.hasSomethingToSend(draft) && when (topics.composes) {
        ChatComposes.MESSAGE -> state.canSend
        ChatComposes.NOTE -> !state.isAttaching && !topics.isActing && !state.hasGoneAttachments
        ChatComposes.NOTHING -> false
    }
    val offersTopics = topicModel != null && topics.isOffered
    val fieldShape = RoundedCornerShape(DesignTokens.Radius.cardLarge)
    val pickers = rememberAttachPickers(onAttach, onAttachRefused)
    var menuOpen by remember { mutableStateOf(false) }

    Column(
        Modifier
            .fillMaxWidth()
            .background(DesignTokens.Colors.surface(CHAT_AREA))
            .padding(horizontal = DesignTokens.Spacing.lg, vertical = DesignTokens.Spacing.sm),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        // What is attached, before it is sent: each chip says the name, the
        // format and the size, and removes that one photo on tap.
        if (state.attachments.isNotEmpty()) {
            Row(
                Modifier.fillMaxWidth().testTag("chat.composer.attachments"),
                horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
            ) {
                state.attachments.forEach { attachment ->
                    AttachmentChip(attachment = attachment, onRemove = { onRemoveAttachment(attachment.id) })
                }
            }
        }
        state.attachmentError?.let {
            Banner(
                it.message,
                DesignTokens.StatusColors.failure(),
                tag = "chat.composer.attachment.error",
                onDismiss = onDismissAttachmentError,
            )
        }
        // A row of its own that wraps, so the field keeps its width with the
        // topic button there and with large type.
        FlowRow(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),
            verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        ) {
            // Disabled while one is uploading so two picks cannot race into the
            // same message.
            AttachButton("카메라", "chat.composer.attach.camera", !state.isAttaching, pickers.camera)
            AttachButton("갤러리", "chat.composer.attach.gallery", !state.isAttaching, pickers.gallery)
            AttachButton("파일", "chat.composer.attach.files", !state.isAttaching, pickers.files)
            if (offersTopics) AttachButton("주제＋", "chat.composer.topic", true) { topicModel?.openRegister() }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.Bottom) {
            Box(
                Modifier
                    .weight(1f)
                    .clip(fieldShape)
                    .background(DesignTokens.Colors.card(CHAT_AREA))
                    .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), fieldShape)
                    .padding(horizontal = DesignTokens.Spacing.lg, vertical = COMPOSER_VERTICAL),
            ) {
                PlainTextField(
                    value = draft,
                    onValueChange = onDraftChange,
                    placeholder = if (topics.composes == ChatComposes.NOTE) "메모를 입력하세요" else "메시지를 입력하세요",
                    textStyle = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
                    textColor = ink,
                    placeholderColor = ink.copy(alpha = MUTED_OPACITY),
                    maxLines = COMPOSER_MAX_LINES,
                    keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
                    modifier = Modifier.fillMaxWidth().testTag("chat.composer.field"),
                )
            }
            Box(
                Modifier
                    .size(SEND_SIZE)
                    .alpha(if (canSend) 1f else DISABLED_OPACITY)
                    .clip(CircleShape)
                    .background(DesignTokens.Colors.accent(CHAT_AREA))
                    .then(
                        if (offersTopics) {
                            Modifier.combinedClickable(
                                role = Role.Button,
                                onLongClickLabel = "다른 방법으로 보내기",
                                onLongClick = { menuOpen = true },
                                onClick = { if (canSend) onSend() },
                            )
                        } else {
                            Modifier.clickable(enabled = canSend, role = Role.Button, onClick = onSend)
                        },
                    )
                    .semantics {
                        contentDescription = if (topics.composes == ChatComposes.NOTE) "메모 남기기" else "보내기"
                        if (!canSend) disabled()
                    }
                    .testTag("chat.composer.send"),
                contentAlignment = Alignment.Center,
            ) {
                // Each choice is for this one time; the button goes back to
                // sending where the person is.
                DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                    SendChoice("일반 대화로 한 번 보내기", "chat.send.general", state.canSend && state.hasSomethingToSend(draft)) {
                        menuOpen = false
                        onSendGeneral()
                    }
                    SendChoice("새 주제로 등록", "chat.send.topic", true) {
                        menuOpen = false
                        topicModel?.openRegister(lifts = true)
                    }
                    SendChoice("다음 순서로 등록", "chat.send.next", true) {
                        menuOpen = false
                        topicModel?.openRegister(lifts = true, front = true)
                    }
                }
                if (state.isSending) {
                    CircularProgressIndicator(
                        color = DesignTokens.Colors.card(CHAT_AREA),
                        strokeWidth = SPINNER_STROKE,
                        modifier = Modifier.size(SPINNER_SIZE),
                    )
                } else {
                    Icon(
                        Icons.Filled.ArrowUpward,
                        contentDescription = null,
                        tint = DesignTokens.Colors.card(CHAT_AREA),
                        modifier = Modifier.size(SEND_ICON_SIZE),
                    )
                }
            }
        }
        Text(
            composerHint(state, topics),
            style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs),
            color = ink.copy(alpha = MUTED_OPACITY),
            modifier = Modifier.testTag("chat.composer.hint"),
        )
    }
}


/**
 * One attached photo, as the composer shows it before sending: the name, what
 * format it is and how big, and a tap to take it off the message.
 *
 * It shows no thumbnail. The bytes are on the server by now and reading them
 * back to draw a preview would be a second trip for a picture the person just
 * chose and can see in their own gallery.
 */
@Composable
internal fun AttachmentChip(attachment: ChatAttachment, onRemove: () -> Unit) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Row(
        Modifier
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(
                RULE_WIDTH,
                if (attachment.gone) DesignTokens.StatusColors.failure() else DesignTokens.Colors.rule(CHAT_AREA),
                shape,
            )
            .clickable(role = Role.Button, onClick = onRemove)
            .padding(horizontal = DesignTokens.Spacing.sm, vertical = DesignTokens.Spacing.xs)
            .semantics { contentDescription = (if (attachment.gone) "기한이 지난 첨부 제거: " else "첨부 제거: ") + attachment.filename }
            .testTag("chat.composer.attachment." + attachment.id),
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            attachment.filename + " · " +
                if (attachment.gone) "기한이 지나 다시 골라 주세요" else attachment.kind.uppercase() + " · " + formatAttachmentSize(attachment.bytes),
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = if (attachment.gone) DesignTokens.StatusColors.failure() else DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        )
        Text(
            "×",
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
            color = DesignTokens.Colors.ink(CHAT_AREA),
        )
    }
}

@Composable
private fun SendChoice(label: String, tag: String, enabled: Boolean, onClick: () -> Unit) {
    DropdownMenuItem(
        text = { Text(label, style = DesignTokens.Typography.style(DesignTokens.Typography.body)) },
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.testTag(tag),
    )
}

/** One of the three ways to attach a photo. */
@Composable
internal fun AttachButton(label: String, tag: String, enabled: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        modifier = Modifier
            .alpha(if (enabled) 1f else DISABLED_OPACITY)
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = DesignTokens.Spacing.sm, vertical = DesignTokens.Spacing.xs)
            .testTag(tag),
    )
}
