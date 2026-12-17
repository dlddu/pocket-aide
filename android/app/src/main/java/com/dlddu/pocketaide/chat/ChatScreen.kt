package com.dlddu.pocketaide.chat

import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDownward
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.StopCircle
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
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
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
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
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.designsystem.Area
import com.dlddu.pocketaide.designsystem.DesignTokens
import com.dlddu.pocketaide.designsystem.components.AreaLabel
import com.dlddu.pocketaide.designsystem.components.Sheet
import com.dlddu.pocketaide.designsystem.components.PlainTextField

// docs/mockups/screen-chat-text.html — header, bubbles, composer. The header's
// two actions sync the conversation on demand and refresh plugin skills (one
// conversation, no "new chat"), and the composer's round button sends (voice
// mode is not built yet).
private val CHAT_AREA = Area.AiChat
private val HEADER_BUTTON_SIZE = 36.dp
private val HEADER_ICON_SIZE = 16.dp
private val HEADER_LABEL_GAP = 2.dp
private val HEADER_COUNT_BASELINE = 3.dp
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
fun ChatScreen(api: ApiClient) {
    val viewModel: ChatViewModel = viewModel(key = "chat") { ChatViewModel(api) }
    val state by viewModel.state.collectAsStateWithLifecycle()
    val tasks by viewModel.tasks.collectAsStateWithLifecycle()
    val taskReviewAnswer by viewModel.taskReviewAnswer.collectAsStateWithLifecycle()
    val taskTurns by viewModel.taskTurns.collectAsStateWithLifecycle()
    val taskMaterials by viewModel.taskMaterials.collectAsStateWithLifecycle()
    val draft by viewModel.draft.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current
    // The panel's open/closed choice survives a fold, a rotation and a trip
    // through the back stack, so it is not lost by the layout changing under
    // the user. The composer's draft outlives more than that — leaving the tab
    // takes this whole screen out of composition — so it is kept by the view
    // model instead (PRD-AI채팅.AC14).
    var panelOpen by rememberSaveable { mutableStateOf(true) }
    // How the panel is being looked at, and which task is open, kept the same
    // way for the same reason: a fold or a rotation must not silently widen a
    // narrowed list or close a task the user was working on.
    var filterStatus by rememberSaveable { mutableStateOf<String?>(null) }
    var hideFinished by rememberSaveable { mutableStateOf(false) }
    var openTaskId by rememberSaveable { mutableStateOf<String?>(null) }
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
    val messageList = rememberLazyListState()
    val taskList = rememberLazyListState()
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
    // A task the ledger no longer carries — finished and dropped, or a session
    // we can no longer read — closes for good rather than waiting to reappear
    // under a request the user wrote against the row it used to be. Only once
    // the panel has an answer, so a read in flight closes nothing.
    LaunchedEffect(openTaskId, tasks.hasLoaded, openTask == null) {
        if (openTaskId != null && openTask == null && tasks.hasLoaded) {
            openTaskId = null
            requestDraft = ""
            requestKey = newTaskReviewAnswerKey()
            requestChoiceTurnId = 0L
            requestChoiceText = ""
            turnsOpen = false
            viewModel.dismissTaskReviewAnswer()
            viewModel.clearTaskTurns()
        viewModel.clearTaskMaterials()
            viewModel.clearTaskMaterials()
        }
    }

    // Diagnostics for the reported fault: a tap or a long press on a long AI
    // bubble does nothing while the same gesture on a short one works. The
    // recorder and the wrapped URI handler are provided here so the screen's
    // own functions keep their signatures, and both are no-ops as far as the
    // gesture is concerned — they watch and write down, never consume.
    val diagnosticsScope = rememberCoroutineScope()
    val diagnostics = remember(viewModel) { ApiChatDiagnostics(api, diagnosticsScope) }
    DisposableEffect(diagnostics) { onDispose { diagnostics.flush() } }

    CompositionLocalProvider(
        LocalChatDiagnostics provides diagnostics,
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
        onDismissNotice = viewModel::dismissNotice,
        onCancelQueued = viewModel::cancelQueued,
        onAttach = viewModel::attach,
        onAttachRefused = viewModel::reportAttachmentRefusal,
        onRemoveAttachment = viewModel::removeAttachment,
        onDismissAttachmentError = viewModel::dismissAttachmentError,
        listState = messageList,
        memory = viewModel.scrollMemory,
        panelOpen = panelOpen,
        onTogglePanel = { panelOpen = !panelOpen },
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
        // The saved status is read through the fold, because what a phone has
        // saved was written by whichever build last ran here: a status this one
        // no longer draws a chip for would narrow the list with no chip to
        // press to widen it again.
        filter = ChatTaskFilter(ChatTaskStatus.normaliseFilter(filterStatus), hideFinished),
        onFilterChange = {
            filterStatus = it.status
            hideFinished = it.hideFinished
        },
        openTask = openTask,
        onOpenTask = { task ->
            openTaskId = task.id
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
        viewModel.clearTaskMaterials()
            viewModel.clearTaskMaterials()
        },
        onCloseTask = {
            openTaskId = null
            turnsOpen = false
            viewModel.dismissTaskReviewAnswer()
            viewModel.clearTaskTurns()
        viewModel.clearTaskMaterials()
            viewModel.clearTaskMaterials()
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
    onDismissNotice: () -> Unit,
    onCancelQueued: () -> Unit,
    listState: androidx.compose.foundation.lazy.LazyListState,
    // Defaulted so a caller that only exercises the panes' layout gets a memory
    // of its own, which reads as "nothing remembered" and lands at the end.
    memory: ChatScrollMemory = remember { ChatScrollMemory() },
    panelOpen: Boolean,
    onTogglePanel: () -> Unit,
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
    onStoreRequest: () -> Unit,
) {
    // Opening a recorded address is the platform's own browser handoff — the
    // app shows pull requests, it does not render them.
    val uriHandler = LocalUriHandler.current
    BoxWithConstraints(
        Modifier
            .fillMaxSize()
            .background(DesignTokens.Colors.surface(CHAT_AREA))
            .imePadding()
            .testTag("chat.screen"),
    ) {
        val wide = isWideChatWindow(maxWidth)
        // In a wide window the monitor takes the side pane, which the task list
        // and a task's detail share: the three are steps in one pane, never two
        // panels stacked, so the conversation keeps its half either way.
        val monitorInPane = wide && monitorOpen
        val panelShown = wide && panelOpen && !monitorInPane

        // Polling follows what is on screen: this effect exists only while the
        // panel does, so a narrow window or a collapsed panel costs no requests
        // at all — cancelling it is what stops the reads.
        if (panelShown) {
            LaunchedEffect(Unit) { pollTasks() }
        }
        // The summary line is on screen in both layouts, so its read runs with
        // the tab. It is the passive one.
        LaunchedEffect(Unit) { pollMonitor() }

        Column(Modifier.fillMaxSize()) {
        ChatMonitorSummaryLine(state = monitor, onOpen = onToggleMonitor)
        Row(Modifier.fillMaxWidth().weight(1f)) {
            Conversation(
                state = state,
                draft = draft,
                onDraftChange = onDraftChange,
                onSend = onSend,
                onSync = onSync,
                onRefresh = onRefresh,
                onDismissNotice = onDismissNotice,
                onCancelQueued = onCancelQueued,
                listState = listState,
                memory = memory,
                // The toggle belongs to the wide layout only; a narrow window
                // has no second pane to open.
                panelOpen = if (wide) panelOpen else null,
                onTogglePanel = onTogglePanel,
                onOpenRequests = onOpenRequests,
                onAttach = onAttach,
                onAttachRefused = onAttachRefused,
                onRemoveAttachment = onRemoveAttachment,
                onDismissAttachmentError = onDismissAttachmentError,
                modifier = Modifier.weight(DesignTokens.Split.paneWeight),
            )
            if (monitorInPane) {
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
                    )
                }
            }
            if (panelShown) {
                Box(
                    Modifier
                        .fillMaxHeight()
                        .width(DesignTokens.Split.rule)
                        .background(DesignTokens.Colors.rule(CHAT_AREA)),
                )
                // 1:1 — the same weight as the conversation beside it. The pane
                // shows the list or one task's detail, never both: the detail is
                // a step into the same pane, so the conversation keeps its half.
                Box(Modifier.weight(DesignTokens.Split.paneWeight).fillMaxHeight()) {
                    if (openTask == null) {
                        ChatTaskPanel(
                            state = tasks,
                            filter = filter,
                            onFilterChange = onFilterChange,
                            onSelect = onOpenTask,
                            listState = taskListState,
                        )
                    } else {
                        // Back belongs to the step the user took, so it returns
                        // to the list instead of leaving the chat tab.
                        BackHandler(onBack = onCloseTask)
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
                            // A recorded address opens in the browser. A row
                            // without one is not a tap at all, so nothing here
                            // can navigate to a guessed address.
                            onOpenArtifact = { artifact ->
                                if (artifact.openable) uriHandler.openUri(artifact.url)
                            },
                            // No reply gate: the request becomes the task's next
                            // turn, not part of the reply being written.
                            onStore = onStoreRequest,
                            onBack = onCloseTask,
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
    onDismissNotice: () -> Unit,
    onCancelQueued: () -> Unit,
    listState: androidx.compose.foundation.lazy.LazyListState,
    memory: ChatScrollMemory,
    panelOpen: Boolean?,
    onTogglePanel: () -> Unit,
    onOpenRequests: () -> Unit = {},
    onAttach: (String, ByteArray?) -> Unit = { _, _ -> },
    onAttachRefused: (ChatAttachmentError) -> Unit = {},
    onRemoveAttachment: (String) -> Unit = {},
    onDismissAttachmentError: () -> Unit = {},
    modifier: Modifier,
) {
    Column(modifier.fillMaxHeight().testTag("chat.messages.pane")) {
        Header(
            state,
            onSync = onSync,
            onRefresh = onRefresh,
            panelOpen = panelOpen,
            onTogglePanel = onTogglePanel,
            onOpenRequests = onOpenRequests,
        )
        Box(Modifier.fillMaxWidth().height(RULE_WIDTH).background(DesignTokens.Colors.rule(CHAT_AREA)))
        state.notice?.let {
            Banner(it, DesignTokens.Colors.ink(CHAT_AREA), tag = "chat.notice", onDismiss = onDismissNotice)
        }
        state.error?.let { Banner(it.message, DesignTokens.StatusColors.failure(), tag = "chat.error", onDismiss = null) }
        Messages(state, Modifier.weight(1f), listState, onCancelQueued = onCancelQueued, memory = memory)
        Composer(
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

@Composable
private fun Header(
    state: ChatUiState,
    onSync: () -> Unit,
    onRefresh: () -> Unit,
    // panelOpen is null in a narrow window, which has no second pane to open,
    // so no toggle is drawn there at all.
    panelOpen: Boolean? = null,
    onTogglePanel: () -> Unit = {},
    onOpenRequests: () -> Unit = {},
) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    Row(
        Modifier
            .fillMaxWidth()
            .padding(
                start = DesignTokens.Spacing.xl,
                end = DesignTokens.Spacing.xl,
                top = DesignTokens.Spacing.sm,
                bottom = DesignTokens.Spacing.md,
            ),
        verticalAlignment = Alignment.Bottom,
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(HEADER_LABEL_GAP)) {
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
        if (panelOpen != null) {
            PanelToggle(panelOpen, onTogglePanel, Modifier.padding(end = DesignTokens.Spacing.sm))
        }
        // 동기화·스킬 새로고침 두 아이콘 버튼을 간격으로 묶는다
        // (docs/design-system/components.md ScreenHeader action 슬롯).
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {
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
        }
    }
}

/** Collapses and reopens the task panel. Wide layout only. */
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
    // The default is a memory of its own, which reads as "nothing remembered"
    // and lands at the end — what a caller without a conversation to return to
    // wants. The screen passes the view model's, which outlives the tab.
    memory: ChatScrollMemory = remember { ChatScrollMemory() },
) {
    // The queued bubble is one more item, so following the list end (AC9)
    // reaches it too — a message held for after the reply is the newest thing
    // on screen and must not sit below the fold.
    val count = state.messages.size + (if (state.isReplying) 1 else 0) + (if (state.queued != null) 1 else 0)
    val follows = rememberFollowsListEnd(memory)
    FollowLatestMessage(listState, count, state.pending?.content, follows)
    KeepReadingPosition(listState, state.messages, memory, follows)
    if (state.hasLoaded && count == 0) {
        Box(modifier.fillMaxWidth().padding(DesignTokens.Spacing.xl), contentAlignment = Alignment.Center) {
            Text(
                "무엇이든 물어보세요. 첫 메시지를 보내면 ChatGPT 로그인 안내가 이 대화에 나와요.",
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
            items(state.messages, key = { it.id }) { message ->
                if (message.isMine) {
                    MyBubble(message.content, Modifier.widthIn(max = width * ME_MAX_FRACTION))
                } else {
                    AiBubble(message.content, pending = false, Modifier.widthIn(max = width * AI_MAX_FRACTION))
                }
            }
            state.pending?.let { pending ->
                item(key = "pending") {
                    AiBubble(pending.content, pending = true, Modifier.widthIn(max = width * AI_MAX_FRACTION))
                }
            }
            state.queued?.let { queued ->
                item(key = "queued") {
                    QueuedBubble(queued.content, onCancelQueued, Modifier.widthIn(max = width * ME_MAX_FRACTION))
                }
            }
        }
        }
        // Outside the CompositionLocalProvider on purpose: `align` is a
        // BoxScope extension and that provider's body is not BoxScope.
        val showsListEnd by rememberShowsListEndButton(listState)
        if (showsListEnd) {
            ListEndButton(
                onClick = { follows.value = true },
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

@Composable
private fun MyBubble(text: String, modifier: Modifier) {
    val shape = RoundedCornerShape(
        topStart = DesignTokens.Radius.bubble,
        topEnd = DesignTokens.Radius.bubble,
        bottomEnd = BUBBLE_TAIL,
        bottomStart = DesignTokens.Radius.bubble,
    )
    SelectionContainer {
        Text(
            withLinks(text, DesignTokens.Colors.card(CHAT_AREA)),
            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
            color = DesignTokens.Colors.card(CHAT_AREA),
            modifier = modifier
                .clip(shape)
                .background(DesignTokens.Colors.ink(CHAT_AREA))
                .padding(horizontal = DesignTokens.Spacing.lg, vertical = BUBBLE_VERTICAL)
                .testTag("chat.message.mine"),
        )
    }
}

/** A message held for after the reply in progress (PRD-1 AC1, 2026-11-09
 * 개정) — dimmer than a sent bubble, with a cancel button while it waits. */
@Composable
private fun QueuedBubble(text: String, onCancel: () -> Unit, modifier: Modifier) {
    val shape = RoundedCornerShape(
        topStart = DesignTokens.Radius.bubble,
        topEnd = DesignTokens.Radius.bubble,
        bottomEnd = BUBBLE_TAIL,
        bottomStart = DesignTokens.Radius.bubble,
    )
    Column(
        Modifier.fillMaxWidth().testTag("chat.message.queued"),
        horizontalAlignment = Alignment.End,
        verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
    ) {
        Text(
            text,
            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
            color = DesignTokens.Colors.card(CHAT_AREA),
            modifier = modifier
                .clip(shape)
                .background(DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = MUTED_OPACITY))
                .padding(horizontal = DesignTokens.Spacing.lg, vertical = BUBBLE_VERTICAL),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs), verticalAlignment = Alignment.CenterVertically) {
            Text(
                "대기 중",
                style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
                color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = MUTED_OPACITY),
            )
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
    Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.Bottom) {
        Avatar()
        Column(
            modifier
                .clip(shape)
                .background(DesignTokens.Colors.card(CHAT_AREA))
                .border(RULE_WIDTH, rule, shape)
                .onSizeChanged { ownHeight = with(density) { it.height.toDp() } }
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
                        Modifier.chatDiagnosticPointer(
                            surface = ChatDiagnosticSurface.TEXT,
                            bubbleHeight = heightBucket,
                        ),
                    ) {
                        Text(
                            withLinks(text.trim(), DesignTokens.Colors.accent(CHAT_AREA)),
                            style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg),
                            color = ink,
                        )
                    }
                }
            }
            if (pending) {
                Typing()
            } else {
                Box(Modifier.fillMaxWidth().height(RULE_WIDTH).background(rule))
                Chip("복사") {
                    diagnostics.record(
                        ChatDiagnosticEvent(
                            at = System.currentTimeMillis(),
                            kind = ChatDiagnosticKind.COPY_HANDLER,
                            surface = ChatDiagnosticSurface.CHIP,
                            bubbleHeight = heightBucket(),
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
private fun Chip(label: String, tag: String = "chat.message.copy", onClick: () -> Unit) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Text(
        label,
        style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
        color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        modifier = Modifier
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), shape)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.xs)
            .testTag(tag),
    )
}

private fun composerHint(state: ChatUiState): String = when {
    state.queued != null -> "대기 중인 메시지가 있어요 — 답이 끝나면 보낼게요"
    state.isReplying -> "답을 쓰는 중이에요 — 보내면 끝난 뒤 바로 전달돼요"
    else -> "ChatGPT 계정의 Codex가 답해요"
}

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
) {
    val ink = DesignTokens.Colors.ink(CHAT_AREA)
    // Words, photos, or both — a photo on its own is a message too.
    val canSend = state.canSend && state.hasSomethingToSend(draft)
    val fieldShape = RoundedCornerShape(DesignTokens.Radius.cardLarge)
    val context = androidx.compose.ui.platform.LocalContext.current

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
        Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.Bottom) {
            // The three ways to attach a photo. Disabled while one is uploading
            // so two picks cannot race into the same message.
            AttachButton(
                label = "카메라",
                tag = "chat.composer.attach.camera",
                enabled = !state.isAttaching,
                onClick = { cameraPermission.launch(android.Manifest.permission.CAMERA) },
            )
            AttachButton(
                label = "갤러리",
                tag = "chat.composer.attach.gallery",
                enabled = !state.isAttaching,
                onClick = {
                    gallery.launch(
                        androidx.activity.result.PickVisualMediaRequest(
                            ActivityResultContracts.PickVisualMedia.ImageOnly,
                        ),
                    )
                },
            )
            AttachButton(
                label = "파일",
                tag = "chat.composer.attach.files",
                enabled = !state.isAttaching,
                onClick = { files.launch(CHAT_ATTACHMENT_MIME_TYPES) },
            )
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
                    placeholder = "메시지를 입력하세요",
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
                    .clickable(enabled = canSend, role = Role.Button, onClick = onSend)
                    .semantics { contentDescription = "보내기" }
                    .testTag("chat.composer.send"),
                contentAlignment = Alignment.Center,
            ) {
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
            composerHint(state),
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
private fun AttachmentChip(attachment: ChatAttachment, onRemove: () -> Unit) {
    val shape = RoundedCornerShape(DesignTokens.Radius.chip)
    Row(
        Modifier
            .clip(shape)
            .background(DesignTokens.Colors.card(CHAT_AREA))
            .border(RULE_WIDTH, DesignTokens.Colors.rule(CHAT_AREA), shape)
            .clickable(role = Role.Button, onClick = onRemove)
            .padding(horizontal = DesignTokens.Spacing.sm, vertical = DesignTokens.Spacing.xs)
            .semantics { contentDescription = "첨부 제거: " + attachment.filename }
            .testTag("chat.composer.attachment." + attachment.id),
        horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            attachment.filename + " · " + attachment.kind.uppercase() + " · " + formatAttachmentSize(attachment.bytes),
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm),
            color = DesignTokens.Colors.ink(CHAT_AREA).copy(alpha = CHIP_TEXT_OPACITY),
        )
        Text(
            "×",
            style = DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.Bold),
            color = DesignTokens.Colors.ink(CHAT_AREA),
        )
    }
}

/** One of the three ways to attach a photo. */
@Composable
private fun AttachButton(label: String, tag: String, enabled: Boolean, onClick: () -> Unit) {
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
