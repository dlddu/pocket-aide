package com.dlddu.pocketaide.chat

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.api.Conditional
import com.dlddu.pocketaide.approvals.ApprovalDecision
import com.dlddu.pocketaide.sessions.AgentSessionFormatting
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.time.Instant
import kotlin.coroutines.coroutineContext

/**
 * The conversation as the screen holds it: one page of it to start with, and
 * whatever older pages the user has asked for since.
 *
 * [hasOlder] and [olderCursor] come from the newest page the server answered —
 * whether the conversation goes on before what is held, and the id to ask for
 * that page by. An incremental read does not touch them: it carries no word
 * about the far past, and taking its silence for «the conversation starts
 * here» would take «이전 대화 더 보기» away from somebody who has not reached
 * the start.
 *
 * [olderError] is kept apart from [error] because the two are about different
 * things: one read failed to fetch the past, which leaves what is on screen
 * exactly as it was and is retried by tapping again; the other is the
 * conversation itself failing to read.
 */
data class ChatUiState(
    val conversation: ChatConversation? = null,
    val messages: List<ChatMessage> = emptyList(),
    val pending: ChatPending? = null,
    val queued: ChatQueued? = null,
    /** Photos the composer is holding for the next message, in the order they
     *  were picked. They are already on the server; a send names their ids. */
    val attachments: List<ChatAttachment> = emptyList(),
    /** Why the last pick could not be attached. Separate from [error] so a
     *  refused photo does not read as a failed message. */
    val attachmentError: ChatAttachmentError? = null,
    val isAttaching: Boolean = false,
    val hasLoaded: Boolean = false,
    val isSending: Boolean = false,
    val isRefreshing: Boolean = false,
    val isSyncing: Boolean = false,
    val hasOlder: Boolean = false,
    val olderCursor: Long = 0,
    val isLoadingOlder: Boolean = false,
    val olderError: ChatError? = null,
    /** The messages end short of the newest one: they are around a reading that was left far back. */
    val hasNewer: Boolean = false,
    val isLoadingNewer: Boolean = false,
    val newerError: ChatError? = null,
    val isArchiving: Boolean = false,
    val notice: String? = null,
    val error: ChatError? = null,
    val archiveError: ChatArchiveError? = null,
    /** An answer being written, or a message waiting, that belongs to another topic than the one on screen. */
    val repliesElsewhere: Boolean = false,
    val waitsElsewhere: Boolean = false,
) {
    val isReplying: Boolean get() = pending != null

    /**
     * The session answering this conversation, which is what an archive names
     * (PRD-1 AC15). Empty until the first message opens one.
     */
    val sessionId: String get() = conversation?.sessionId ?: ""

    // Sending while a reply is in progress queues instead of failing (server
    // decides), so only an already-queued message blocks the composer.
    val canSend: Boolean get() = hasLoaded && !isSending && queued == null && !waitsElsewhere && !isRefreshing && !isAttaching && !hasGoneAttachments

    /** A file the server no longer has goes nowhere, so it has to be taken off or picked again first. */
    val hasGoneAttachments: Boolean get() = attachments.any { it.gone }

    /** A message is sendable with words, with photos, or with both. */
    fun hasSomethingToSend(draft: String): Boolean = draft.isNotBlank() || attachments.isNotEmpty()
    val canRefresh: Boolean get() = hasLoaded && !isSending && !isReplying && !repliesElsewhere && !isRefreshing && messages.isNotEmpty()
    // A plain re-read of the conversation, so it stays available even while a
    // reply is in progress or sending — only guarded against itself (rapid taps).
    val canSync: Boolean get() = hasLoaded && !isSyncing

    // Reading the past is guarded only against itself: a page before the
    // oldest message held does not change with a reply coming in, so there is
    // no reason to make somebody wait for one to finish before reading back.
    val canLoadOlder: Boolean get() = hasOlder && olderCursor > 0 && !isLoadingOlder

    /**
     * Whether there is a session to hand back. Off before the first message
     * opens one, and off for the states the server refuses anyway — a reply in
     * progress or a message waiting, either of which would restore the session
     * right after it was archived (PRD-1 AC15).
     */
    val canArchive: Boolean
        get() = hasLoaded && sessionId.isNotEmpty() && !isArchiving &&
            !isSending && !isReplying && !repliesElsewhere && queued == null && !waitsElsewhere
}

/**
 * The task panel's state. Loading, empty, error and "no ledger here" are
 * separate on purpose: an empty list means the session really has no tasks, and
 * nothing else may be shown as if it did.
 */
data class ChatTasksUiState(
    val sessionId: String = "",
    val tasks: List<ChatTask> = emptyList(),
    val counts: Map<String, Int> = emptyMap(),
    val truncated: Boolean = false,
    val hasLoaded: Boolean = false,
    val error: ChatTaskError? = null,
    // The tasks this device keeps at the top, read from its own settings for
    // [sessionId]. It is not part of the ledger's answer, so a task that is
    // pinned and a task that is not are the same row to the backend.
    val pinned: Set<String> = emptySet(),
    // When the rows on screen were read. The panel polls on its own while it is
    // visible, so a list that stopped being refreshed looks exactly like one
    // that was refreshed a second ago — this is the only thing that tells the
    // two apart.
    //
    // It is the app's own read time, not a ledger timestamp: the question it
    // answers is "is what I am looking at current", and no field of the records
    // says when they were last fetched. Only a read that delivered rows sets it
    // (see ChatViewModel.loadTasks), so it always describes the list that is
    // being drawn and never claims a freshness the screen does not have.
    val lastRefreshedAt: Instant? = null,
) {
    val isLoading: Boolean get() = !hasLoaded && error == null
    val isEmpty: Boolean get() = hasLoaded && error == null && tasks.isEmpty()

    /** The tasks waiting for the person's review. */
    val reviews: Set<String> get() = tasks.filter { ChatTaskStatus.needsAttention(it.status) }.map { it.id }.toSet()
}

/**
 * Where the separate monitor stands, as the summary line and the panel read it.
 *
 * [view] keeps the last answer that arrived. An error does **not** clear it the
 * way a failed task read clears the list: the monitor's queue is on the
 * session's own volume and did not stop existing because this read failed, and
 * blanking it would turn one failed request into "there is nothing there".
 * [error] beside it is what says the reading is stale.
 */
data class ChatMonitorUiState(
    val view: ChatMonitor? = null,
    val hasLoaded: Boolean = false,
    val error: ChatMonitorError? = null,
    // A switch of the regular round is in flight. It disables the buttons so
    // one press cannot become two requests, and it is separate from [isLoading]
    // because the panel is fully readable while it is true.
    val roundBusy: Boolean = false,
    // Why the last switch was refused. Cleared when the next one is sent, so a
    // sentence from an attempt a person has moved on from is never left under
    // the button.
    val roundError: ChatMonitorRoundError? = null,
) {
    val isLoading: Boolean get() = !hasLoaded && error == null
    val summary: ChatMonitorSummary? get() = view?.summary()
    val roundState: ChatMonitorRoundState? get() = view?.roundState()
}

/**
 * One turn's log, which is its own read because it reaches the monitor's own
 * conversation and so can wake the session. [receipt] is which turn is open;
 * null is the sheet being closed.
 */
data class ChatMonitorLogUiState(
    val receipt: String? = null,
    val log: ChatMonitorLog? = null,
    val error: ChatMonitorLogError? = null,
) {
    val isLoading: Boolean get() = receipt != null && log == null && error == null
}

/**
 * The request the panel is storing on a task's ledger.
 *
 * It carries its own in-flight flag so a second tap cannot store a second copy,
 * and its own outcome so the panel can say the request is *saved and waiting* —
 * never that the session has dealt with it, which only the ledger's own status
 * says.
 */
/**
 * One task's turns as the detail pane holds them, which is that task's whole
 * history.
 *
 * This is the work itself — what was asked, what went to the session doing it,
 * that session's own answer and the parent's explanation. There is no separate
 * ledger history beside it any more: a past management event was never a turn,
 * and the route that served them is gone with the ledger (platform AC-N10).
 *
 * Loading, empty, a page and a failure are separate on purpose: an empty list
 * means this task has had no exchange yet, and a failure must not look like
 * that.
 *
 * Nothing in here is read until somebody opens the exchanges. The pane's
 * other fields — what the task is for, what is being asked, what there is to
 * say back — come from the task list the panel already polls, so a pane whose
 * exchanges are closed holds this at its default and has asked for nothing.
 *
 * [signal] is what the task list said about the task's exchanges when this
 * page was read. Re-opening a page whose signal still matches reads nothing;
 * a signal that moved is an exchange that happened, and the page is read
 * again.
 */
data class ChatTaskTurnsUiState(
    val taskId: String = "",
    val taskVersion: Long = 0,
    val signal: ChatTaskHistorySignal = ChatTaskHistorySignal.none,
    val turns: List<ChatTaskTurn> = emptyList(),
    val nextCursor: Long = 0,
    val isLoading: Boolean = false,
    val hasLoaded: Boolean = false,
    val error: ChatTaskTurnsError? = null,
) {
    val isEmpty: Boolean get() = hasLoaded && error == null && turns.isEmpty()
    val hasMore: Boolean get() = nextCursor > 0

    /**
     * The choices the latest turn offers, which are the only current ones. The
     * turns are newest first, so the latest one is the first of them.
     */
    val offered: List<ChatTaskTurnChoice> get() = turns.firstOrNull()?.choices ?: emptyList()

    /**
     * Whether this already holds [taskId]'s exchanges as of [want], so opening
     * them again reads nothing. A failure is not holding them: somebody who
     * opens the section again is asking for another try.
     */
    fun holds(taskId: String, want: ChatTaskHistorySignal): Boolean =
        this.taskId == taskId && signal == want && error == null && (hasLoaded || isLoading)
}

/**
 * The review materials of the task whose pane is open.
 *
 * It is read when a task is opened and again when the task list says that
 * task's exchanges moved — the same signal the exchanges themselves use, so
 * nothing is asked of the session to find out whether something is worth
 * asking for. Nothing reads this for a task nobody opened, and the task list
 * carries none of it, so a panel of twenty rows still reads twenty rows.
 *
 * [signal] is what the task list said when this was read. Opening the same task
 * again on the same signal reads nothing.
 */
data class ChatTaskMaterialsUiState(
    val taskId: String = "",
    val signal: ChatTaskHistorySignal = ChatTaskHistorySignal.none,
    val materials: ChatTaskMaterials = ChatTaskMaterials(),
    val isLoading: Boolean = false,
    val hasLoaded: Boolean = false,
    val error: ChatTaskMaterialsError? = null,
) {
    /** Read, and the records had nothing to review. */
    val isEmpty: Boolean get() = hasLoaded && error == null && !materials.hasAny

    /**
     * Whether this already holds [taskId]'s materials as of [want]. A failure
     * is not holding them: somebody who opens the task again is asking for
     * another try.
     */
    fun holds(taskId: String, want: ChatTaskHistorySignal): Boolean =
        this.taskId == taskId && signal == want && error == null && (hasLoaded || isLoading)
}

/**
 * Which commit, of which pull request, for which required approval. The four
 * together are what one press is about — and what a second press has to match
 * to be the same press rather than a new one.
 *
 * The sha is part of it on purpose. A push moves the head, and an outcome shown
 * under a button whose commit has changed would be reporting the earlier
 * commit's result as this one's.
 */
data class ChatManualApprovalKey(
    val repo: String = "",
    val number: Int = 0,
    val sha: String = "",
    val context: String = "",
)

/**
 * What the open task's pull requests are waiting on from a person, and what
 * came of the last press (PRD-AI채팅 AC10, 수동 승인 요청).
 *
 * The read is the same shape the review materials use — once on opening, again
 * when the task list says the task's exchanges moved, and whenever a request is
 * filed, because filing one changes what the screen should now say. [signal] is
 * what the task list said when this was read, so reopening the same task on the
 * same signal reads nothing.
 *
 * [requesting], [filed] and [requestError] each carry the key they belong to.
 * A task with two pull requests has two buttons, and an outcome has to appear
 * under the one that was pressed.
 */
data class ChatTaskManualApprovalUiState(
    val taskId: String = "",
    val signal: ChatTaskHistorySignal = ChatTaskHistorySignal.none,
    val approval: ChatTaskManualApproval = ChatTaskManualApproval(),
    val isLoading: Boolean = false,
    val hasLoaded: Boolean = false,
    val readError: ChatManualApprovalReadError? = null,
    // The press in flight. One at a time across the whole section: a person
    // pressing twice means one request, and the second press is the first one
    // again rather than a second thing to ask for.
    val requesting: ChatManualApprovalKey? = null,
    val filed: ChatManualApprovalFiled? = null,
    val filedKey: ChatManualApprovalKey? = null,
    val requestError: ChatManualApprovalError? = null,
    val errorKey: ChatManualApprovalKey? = null,
    // The request being decided, and what came of the last decision.
    val deciding: String? = null,
    val decided: ChatManualApprovalDecisionResult? = null,
) {
    val isBusy: Boolean get() = requesting != null || deciding != null

    /** Read, and nothing on this task needs a person's approval. */
    val isEmpty: Boolean get() =
        hasLoaded && readError == null && approval.readable && !approval.hasAny

    /**
     * Whether this already holds [taskId]'s answer as of [want]. A failure is
     * not holding it: somebody who opens the task again is asking for another
     * try.
     */
    fun holds(taskId: String, want: ChatTaskHistorySignal): Boolean =
        this.taskId == taskId && signal == want && readError == null && (hasLoaded || isLoading)

    /** The outcome to show under one button, when the last one was its. */
    fun outcomeOf(key: ChatManualApprovalKey): ChatManualApprovalFiled? =
        filed.takeIf { filedKey == key }

    /** The refusal to show under one button, when the last one was its. */
    fun errorOf(key: ChatManualApprovalKey): ChatManualApprovalError? =
        requestError.takeIf { errorKey == key }
}

/** The request as the screen holds it now, when it can still be decided on [target]'s head. */
private fun ChatTaskManualApprovalUiState.decidable(
    target: ChatManualApprovalTarget,
    requestId: String,
): ChatManualApprovalRequest? = approval.targets
    .firstOrNull { it.repo == target.repo && it.number == target.number && it.headSha == target.headSha }
    ?.contexts.orEmpty()
    .flatMap { it.requests.orEmpty() }
    .firstOrNull { it.id == requestId && it.decidable }

data class ChatTaskReviewAnswerUiState(
    val taskId: String = "",
    val isStoring: Boolean = false,
    val stored: ChatTaskTurnRef? = null,
    val replayed: Boolean = false,
    val error: ChatTaskReviewAnswerError? = null,
)

/**
 * The picker of in-flight requests, as a person opened it (AC12).
 *
 * [open] is separate from [list] being null because the three are three
 * different screens: not open, open and reading, open with an answer. Folding
 * them together would draw an empty list while the read is still out, which
 * says "nothing of yours is running" before anybody asked.
 */
data class ChatRequestsUiState(
    val open: Boolean = false,
    val list: ChatRequestList? = null,
    val error: ChatRequestsError? = null,
) {
    val isLoading: Boolean get() = open && list == null && error == null
}

/**
 * One intent being conveyed, and what became of it.
 *
 * [outcome] holds a refusal too — a refusal is an answer about the request, with
 * its own state and the platform's reason, and [error] is only for an intent
 * that could not be answered at all.
 */
data class ChatStopUiState(
    /** Which request is being named — the server's key, so it is stable across
     * this session's two conversations. */
    val key: String = "",
    val isSending: Boolean = false,
    val outcome: ChatStopOutcome? = null,
    val error: ChatStopError? = null,
)

/**
 * Where the chat tab is standing in its task panel: whether the panel is open,
 * how its list is narrowed, which task's detail it is showing, and which column
 * of the rail (대화 · 작업 목록 · 작업 상세) the window is standing on.
 *
 * This is the tab's position rather than the screen's, which is why it is kept
 * here instead of by the composition that draws it. A tab in RootScreen is one
 * `when` branch with no saveable state holder, so stepping to another tab takes
 * ChatScreen out of composition entirely — everything it remembered goes with
 * it, and a person who was reading one task's detail came back to the list.
 * Held by the view model, which outlives the branch, the tab is re-entered on
 * the same task's detail, and back from there still steps to the list rather
 * than out of the tab (PRD-AI채팅.AC10).
 */
data class ChatPanelUiState(
    val open: Boolean = true,
    val filter: ChatTaskFilter = ChatTaskFilter(),
    // The task whose detail is showing, or null for the list. An id, not the
    // row: the row is resolved from the ledger on every read, so a task that
    // leaves the ledger closes instead of freezing here.
    val openTaskId: String? = null,
    // 레일 위에서 창이 서 있는 칸. 여기 있는 이유는 위와 같다 — 탭을 다녀와도
    // **보던 칸 그대로**여야 열어 둔 상세가 그 자리에 있다(AC10). 화면이 들고
    // 있으면 탭을 떠날 때 칸이 ① 로 되감겨, 상세는 열려 있는데 창은 대화에 서
    // 있는 어긋난 자리가 된다. 폭 분기 바깥이기도 해서 창이 넓어지거나 좁아져도
    // 단계는 유지된다.
    val railStage: ChatRailStage = ChatRailStage.Chat,
)

class ChatViewModel(
    private val api: ApiClient,
    // Device-local by the user's decision, so it defaults to a store that
    // outlives nothing: a test, a preview or any caller that has no device
    // settings to speak for gets pins that work and are never written down.
    private val pins: ChatTaskPinStore = InMemoryChatTaskPinStore(),
    // Injected so a test can say what time a read happened at instead of
    // asserting against the wall clock.
    private val clock: () -> Instant = Instant::now,
    topicStore: ChatTopicStore = InMemoryChatTopicStore(),
) : ViewModel() {
    private val _state = MutableStateFlow(ChatUiState())
    val state: StateFlow<ChatUiState> = _state.asStateFlow()

    // Where the task panel is standing lives here for the same reason as the
    // reading position below: this view model is what survives the user moving
    // to another tab.
    private val _panel = MutableStateFlow(ChatPanelUiState())
    val panel: StateFlow<ChatPanelUiState> = _panel.asStateFlow()

    // The reading position of the message list lives here because this view
    // model is what survives the user moving to another tab — the screen and
    // its LazyListState do not.
    internal val scrollMemory = ChatScrollMemory()

    private val _requests = MutableStateFlow(ChatRequestsUiState())
    val requests: StateFlow<ChatRequestsUiState> = _requests.asStateFlow()

    private val _stop = MutableStateFlow(ChatStopUiState())
    val stop: StateFlow<ChatStopUiState> = _stop.asStateFlow()

    // requestsReadSeq orders the picker's reads the way the other read
    // sequences order theirs: closing and reopening moves it, so an answer for
    // a picker nobody has open lands nowhere.
    private var requestsReadSeq = 0L

    private val _tasks = MutableStateFlow(ChatTasksUiState())
    val tasks: StateFlow<ChatTasksUiState> = _tasks.asStateFlow()

    private val _monitor = MutableStateFlow(ChatMonitorUiState())
    val monitor: StateFlow<ChatMonitorUiState> = _monitor.asStateFlow()

    private val _monitorLog = MutableStateFlow(ChatMonitorLogUiState())
    val monitorLog: StateFlow<ChatMonitorLogUiState> = _monitorLog.asStateFlow()

    private var monitorReadSeq = 0L

    private val _taskReviewAnswer = MutableStateFlow(ChatTaskReviewAnswerUiState())
    val taskReviewAnswer: StateFlow<ChatTaskReviewAnswerUiState> = _taskReviewAnswer.asStateFlow()

    private val _taskTurns = MutableStateFlow(ChatTaskTurnsUiState())
    val taskTurns: StateFlow<ChatTaskTurnsUiState> = _taskTurns.asStateFlow()

    private val _taskMaterials = MutableStateFlow(ChatTaskMaterialsUiState())
    val taskMaterials: StateFlow<ChatTaskMaterialsUiState> = _taskMaterials.asStateFlow()

    private val _taskManualApproval = MutableStateFlow(ChatTaskManualApprovalUiState())
    val taskManualApproval: StateFlow<ChatTaskManualApprovalUiState> = _taskManualApproval.asStateFlow()

    // The composer's unsent words. They live here, not on the screen, because
    // this view model outlives the chat tab's composable and the screen does
    // not (PRD-AI채팅.AC14). It is the task panel's request draft's opposite
    // number and never the same storage: one is per task, this one is per
    // conversation.
    private val _draft = MutableStateFlow(ChatDraft())
    val draft: StateFlow<ChatDraft> = _draft.asStateFlow()

    /** The topics over this conversation, writing in the same composer (PRD-AI채팅 AC17~AC20). */
    val topics = ChatTopicsModel(api, topicStore, _state, _draft) { viewModelScope }

    // The newest message id a read has delivered — not one appended by send,
    // which could be newer than a reply the polls have not fetched yet.
    private var cursor: Long? = null
    private var etag: String? = null

    // readSeq orders the conversation's reads the way taskReadSeq orders the
    // panel's. The poll loop and the sync button both call load(), so two reads
    // are in the air whenever somebody taps while a poll is out; a reply that is
    // no longer the newest read's is dropped rather than applied, because its
    // pending/queued would put the screen back to a state it has already left.
    private var readSeq = 0L

    // taskReadSeq orders the panel's reads. A reply that is not the newest
    // read's is dropped, so a slow answer cannot overwrite a fresher one.
    private var taskReadSeq = 0L

    // materialsReadSeq orders the review-material reads the same way, so an
    // answer for a task the pane has left lands nowhere instead of appearing
    // under whichever task is open by then.
    private var materialsReadSeq = 0L

    // manualApprovalReadSeq does the same for the reads behind the manual
    // approval section. It moves on every read *and* on every request, because
    // filing one is followed by a re-read: an answer still in the air from
    // before the request describes a head that may no longer be the one asked
    // about.
    private var manualApprovalReadSeq = 0L

    // turnsReadSeq does the same for the exchanges, which are read per task and
    // only when somebody opens them. Switching tasks or closing the pane moves
    // it, so a page that was still in the air lands nowhere instead of
    // appearing under whichever task is open by then.
    private var turnsReadSeq = 0L

    // olderReadSeq orders the reads of the conversation's past. A first page
    // moves it too, so a page of the past that was in the air when the
    // conversation was replaced is not prepended to the new one.
    private var olderReadSeq = 0L

    suspend fun pollWhileVisible() {
        while (coroutineContext.isActive) {
            load()
            delay(if (_state.value.isReplying) REPLY_POLL_MILLIS else IDLE_POLL_MILLIS)
        }
    }

    /**
     * Polls the task panel. The screen starts this only while the panel is on
     * screen, so a hidden or collapsed panel costs no requests — cancelling
     * this coroutine is what stops the polling.
     */
    suspend fun pollTasksWhileVisible() {
        while (coroutineContext.isActive) {
            loadTasks()
            delay(if (_state.value.isReplying) TASKS_REPLY_POLL_MILLIS else TASKS_IDLE_POLL_MILLIS)
        }
    }

    /**
     * Polls where the monitor stands while the summary line is on screen.
     *
     * The summary line is always on screen in the chat tab, so this runs with
     * it — the read is passive on the platform's side (it restores nothing and
     * queues the monitor nothing), which is what makes polling it acceptable at
     * all. The log read is not polled, ever: it reaches the monitor's own
     * conversation and would wake the session on a timer.
     */
    suspend fun pollMonitorWhileVisible() {
        while (coroutineContext.isActive) {
            loadMonitor()
            delay(if (_state.value.isReplying) TASKS_REPLY_POLL_MILLIS else TASKS_IDLE_POLL_MILLIS)
        }
    }

    internal suspend fun loadMonitor() {
        val mine = ++monitorReadSeq
        try {
            val view = api.chatMonitor()
            if (mine != monitorReadSeq) return
            _monitor.update { ChatMonitorUiState(view = view, hasLoaded = true, error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != monitorReadSeq) return
            // The last answer is kept. What failed is this read, and the
            // monitor's queue is on the session's own volume — clearing it
            // would draw a failed request as an empty monitor.
            _monitor.update { it.copy(hasLoaded = true, error = ChatMonitorError.from(e)) }
        }
    }

    /**
     * Turns the monitor's regular round on or off (platform AC-P5).
     *
     * [enabled] is the state asked for, never a flip of what is on screen: a
     * panel drawn before the round changed under it would otherwise switch it
     * the wrong way. The platform answers with the whole panel re-read, and that
     * answer replaces the view — so what is shown after a press is what the
     * platform holds, including a press that changed nothing.
     *
     * A switch in flight blocks a second one. It queues the monitor nothing:
     * the round's first pass is started by the platform's own timer in the
     * monitor's conversation.
     */
    fun setMonitorRound(enabled: Boolean) {
        if (_monitor.value.roundBusy) return
        _monitor.update { it.copy(roundBusy = true, roundError = null) }
        viewModelScope.launch {
            val mine = ++monitorReadSeq
            try {
                val view = api.setChatMonitorRound(enabled)
                // A read that started before this switch must not land on top
                // of its answer, which is why the switch takes a sequence too.
                if (mine != monitorReadSeq) return@launch
                _monitor.update {
                    it.copy(view = view, hasLoaded = true, error = null, roundBusy = false, roundError = null)
                }
            } catch (e: CancellationException) {
                _monitor.update { it.copy(roundBusy = false) }
                throw e
            } catch (e: Exception) {
                if (mine != monitorReadSeq) return@launch
                // The view is kept: the round did not stop existing because
                // this switch was refused, and blanking the panel would hide
                // the state the person is deciding about.
                _monitor.update { it.copy(roundBusy = false, roundError = ChatMonitorRoundError.from(e)) }
            }
        }
    }

    /**
     * Opens one turn's log. This is the one gesture in the panel that reaches
     * the monitor's conversation, so it happens on a person's tap and nowhere
     * else.
     */
    fun openMonitorLog(receipt: String) {
        if (receipt.isBlank()) return
        _monitorLog.value = ChatMonitorLogUiState(receipt = receipt)
        viewModelScope.launch { loadMonitorLog(receipt) }
    }

    /** One read of where the monitor stands, for the panel's retry. */
    fun retryMonitor() {
        viewModelScope.launch { loadMonitor() }
    }

    fun closeMonitorLog() {
        _monitorLog.value = ChatMonitorLogUiState()
    }

    fun retryMonitorLog() {
        val receipt = _monitorLog.value.receipt ?: return
        _monitorLog.value = ChatMonitorLogUiState(receipt = receipt)
        viewModelScope.launch { loadMonitorLog(receipt) }
    }

    internal suspend fun loadMonitorLog(receipt: String) {
        try {
            val log = api.chatMonitorLog(receipt)
            // A reply for a turn the person has since closed or swapped is
            // dropped rather than shown under the receipt now open.
            if (_monitorLog.value.receipt != receipt) return
            _monitorLog.update { it.copy(log = log, error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (_monitorLog.value.receipt != receipt) return
            _monitorLog.update { it.copy(log = null, error = ChatMonitorLogError.from(e)) }
        }
    }

    /**
     * Opens the picker and reads it once.
     *
     * Once, not on a timer: the read costs one platform read per candidate, and
     * the screen that shows it has no reason to refresh while nobody is looking.
     * Reopening reads again, which is the refresh.
     */
    fun openRequests() {
        beginRequests()
        viewModelScope.launch { loadRequests() }
    }

    /** Opens the picker without reading it, so the sheet appears at once. */
    internal fun beginRequests() {
        _requests.value = ChatRequestsUiState(open = true)
        _stop.value = ChatStopUiState()
    }

    fun closeRequests() {
        requestsReadSeq++
        _requests.value = ChatRequestsUiState()
        _stop.value = ChatStopUiState()
    }

    /** Reads the picker again, for its retry and for after one intent. */
    fun retryRequests() {
        if (!_requests.value.open) return
        _requests.update { it.copy(list = null, error = null) }
        viewModelScope.launch { loadRequests() }
    }

    internal suspend fun loadRequests() {
        val mine = ++requestsReadSeq
        try {
            val list = api.chatRequests()
            if (mine != requestsReadSeq) return
            _requests.update { it.copy(list = list, error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != requestsReadSeq) return
            // The list is dropped on a failure, unlike the monitor's: this one
            // is the set a person is about to act on, and a stale row offered as
            // stoppable would name a request that has since ended.
            _requests.update { it.copy(list = null, error = ChatRequestsError.from(e)) }
        }
    }

    /**
     * Conveys one intent to the single request [messageId] names.
     *
     * [intentId] is the app's idempotency key, so a retry after an answer that
     * never arrived is the same intent rather than a second one. A refusal lands
     * in [stop].outcome with the request's own state — it is an answer, and it
     * is **not** queued for whatever runs next.
     *
     * The picker is read again afterwards either way: the request that was
     * named has moved, and a row still drawn as running would offer to stop it
     * twice.
     */
    fun stopRequest(key: String, intentId: String, text: String, onDelivered: () -> Unit = {}) {
        if (key.isBlank() || _stop.value.isSending) return
        viewModelScope.launch { if (conveyStop(key, intentId, text)) onDelivered() }
    }

    internal suspend fun conveyStop(key: String, intentId: String, text: String): Boolean {
        _stop.value = ChatStopUiState(key = key, isSending = true)
        val delivered = performStop(key, intentId, text)
        // Either way the request that was named has moved, and a row still
        // drawn as running would offer to stop it twice.
        if (_requests.value.open) loadRequests()
        return delivered
    }

    private suspend fun performStop(key: String, intentId: String, text: String): Boolean {
        try {
            val outcome = api.stopChatRequest(key, intentId, text)
            _stop.update { it.copy(isSending = false, outcome = outcome, error = null) }
            // Only a delivery is a sent message; a refusal leaves the words in
            // the composer so the person can aim them somewhere real.
            return outcome.delivery == ChatStopDelivery.DELIVERED ||
                outcome.delivery == ChatStopDelivery.REPLAYED
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _stop.update { it.copy(isSending = false, outcome = null, error = ChatStopError.from(e)) }
            return false
        }
    }

    /** Takes down what is being written, exactly as typed — newlines and all. */
    fun editDraft(text: String) {
        _draft.update { it.copy(text = text) }
        topics.keepComposer()
    }

    /** What the send button does where the composer is standing: a message, or a note on a topic not started. */
    fun send() {
        when (topics.state.value.composes) {
            ChatComposes.MESSAGE -> viewModelScope.launch { performSendingDraft() }
            ChatComposes.NOTE -> topics.addNote()
            ChatComposes.NOTHING -> Unit
        }
    }

    /** Sends this once to the general conversation, whatever topic is on screen. */
    fun sendGeneral() {
        viewModelScope.launch { performSendingDraft(topicId = 0L) }
    }

    fun recheckQueued() {
        viewModelScope.launch { performRecheckQueued() }
    }

    /** Writes down where the reading stands, for when the app comes back. */
    fun keepReading() = topics.keepReading(scrollMemory)

    /**
     * Sends what is in the composer and clears it only once the backend has
     * taken it, so a failure leaves the words to retry.
     *
     * Only the words that went out are cleared: the field stays editable while
     * a send is in flight, and clearing outright would swallow whatever was
     * typed in the meantime.
     */
    internal suspend fun performSendingDraft(topicId: Long = topics.place): Boolean {
        val sent = _draft.value.text
        // The person may be writing somewhere else by the time this is answered.
        val from = topics.place
        if (!performSend(sent, topicId)) return false
        topics.editComposer(from) { if (it.text == sent) it.copy(text = "") else it }
        return true
    }

    fun cancelQueued() {
        viewModelScope.launch { performCancelQueued() }
    }

    fun refreshPlugins() {
        viewModelScope.launch { performRefreshPlugins() }
    }

    fun sync() {
        viewModelScope.launch { performSync() }
    }

    /**
     * Hands back the environment of [sessionId] — the session the confirmation
     * named (PRD-1 AC15).
     *
     * The id comes from the confirmation rather than from the state as it is
     * now: drawing the confirmation and tapping it are two steps, and if
     * another session took over the conversation in between, the server
     * refuses rather than archiving the one that took over.
     */
    fun archive(sessionId: String) {
        viewModelScope.launch { performArchive(sessionId) }
    }

    fun dismissNotice() {
        _state.update { it.copy(notice = null) }
    }

    fun dismissArchiveError() {
        _state.update { it.copy(archiveError = null) }
    }

    fun togglePanel() {
        _panel.update { it.copy(open = !it.open) }
    }

    fun narrowTasks(filter: ChatTaskFilter) {
        _panel.update { it.copy(filter = filter) }
    }

    /**
     * Steps into one task's detail, and [closeTask] steps back out to the list.
     * Neither reads anything: they move where the tab is standing, and the
     * screen is what decides which reads that position asks for.
     */
    fun openTask(taskId: String) {
        // The rail keeps the detail pane composed off screen, so stepping back
        // into the task that is already open restarts none of its reads.
        // Forgetting that task's answers would leave the pane loading for good.
        if (_panel.value.openTaskId != taskId) {
            clearTaskMaterials()
            clearTaskManualApproval()
        }
        // 상세로 들어가는 것은 레일에서 상세 칸으로 가는 것이기도 하다. 둘이 따로
        // 움직이면 탭을 다녀왔을 때 「열어 둔 상세」가 열린 채로 창 밖에 서 있다.
        _panel.update { it.copy(openTaskId = taskId, railStage = ChatRailStage.Detail) }
    }

    fun closeTask() {
        // 상세가 닫히면 레일도 목록 칸으로 물러난다 — 작업이 기록에서 사라져
        // 닫히는 경우가 있어서, 그대로 두면 빈 상세 칸이 서 있게 된다. 아직
        // 상세 칸에 서 있을 때만 물러나므로, 대화 칸에 있던 사람을 끌어오지는
        // 않는다.
        _panel.update {
            it.copy(
                openTaskId = null,
                railStage = if (it.railStage == ChatRailStage.Detail) {
                    ChatRailStage.List
                } else {
                    it.railStage
                },
            )
        }
    }

    /** 레일을 다른 칸으로 옮긴다 — 어느 칸으로 갈지는 화면이 정한다. */
    fun stepRail(stage: ChatRailStage) {
        _panel.update { it.copy(railStage = stage) }
    }

    /**
     * Stores one request about [task], where it becomes that task's next turn.
     * [onStored] runs only when the backend stored it, so the caller clears its
     * draft then and keeps it on every failure.
     *
     * [choiceTurnId] is the turn the person picked a sentence from, or zero for
     * their own words. It is the turn rather than a choice id because what
     * makes a pick current is that turn still being the task's latest.
     */
    fun storeTaskReviewAnswer(
        task: ChatTask,
        requestID: String,
        request: String,
        choiceTurnId: Long = 0,
        onStored: () -> Unit,
        onChoiceStale: () -> Unit = {},
    ) {
        viewModelScope.launch {
            runTaskReviewAnswer(task, requestID, request, choiceTurnId, onStored, onChoiceStale)
        }
    }

    /**
     * The store and what follows it, as one suspending step so it can be driven
     * without a main looper. [onStored] runs only on a store; a pick from a turn
     * the task has moved past runs [onChoiceStale] instead and re-reads the
     * task, so the pane shows the choices that hold now rather than the ones it
     * was refused on. Neither path touches the draft — the caller clears it only
     * on [onStored].
     *
     * A store re-reads the list too. The ledger moves on a stored request — a
     * task that was waiting on this person is received as "예정" in the same
     * commit that stored it — and that status belongs to the server, so it is
     * read rather than guessed at here. Without the re-read the panel would keep
     * saying "검토" until the next poll came round; with a local edit instead, a
     * late reply could show a status the ledger never had.
     */
    internal suspend fun runTaskReviewAnswer(
        task: ChatTask,
        requestID: String,
        request: String,
        choiceTurnId: Long,
        onStored: () -> Unit,
        onChoiceStale: () -> Unit = {},
    ) {
        if (performTaskReviewAnswer(task, requestID, request, choiceTurnId)) {
            onStored()
            loadTasks()
            return
        }
        if (_taskReviewAnswer.value.error == ChatTaskReviewAnswerError.STALE_CHOICE) {
            onChoiceStale()
            loadTasks()
        }
        // The task finished under the open pane: re-read it so the pane shows
        // it finished and stops offering a box that cannot be stored.
        if (_taskReviewAnswer.value.error == ChatTaskReviewAnswerError.CLOSED) {
            loadTasks()
        }
    }

    /**
     * Reads [task]'s exchanges, and only when the pane does not already hold
     * them. Called when somebody opens the section and whenever the panel's
     * poll says something happened on the task whose section is open — so a
     * closed section reads nothing, the first open reads one page of that one
     * task, and opening it again after nothing changed reads nothing.
     *
     * The "nothing changed" answer comes from the task list the panel already
     * polls ([ChatTaskHistorySignal]), so nothing is asked of the session to
     * find out whether something is worth asking for.
     */
    fun loadTaskTurns(task: ChatTask) {
        viewModelScope.launch { openTaskTurns(task) }
    }

    /**
     * Opening them, as one suspending step so it can be driven without a main
     * looper. True when a page was actually read — false is "the pane already
     * holds this", which is the answer that costs nothing.
     */
    internal suspend fun openTaskTurns(task: ChatTask): Boolean {
        val want = ChatTaskHistorySignal.of(task)
        if (_taskTurns.value.holds(task.id, want)) return false
        return performTaskTurns(task.id, want, more = false)
    }

    /** Reads this task's exchanges again, whatever the pane is holding — the retry. */
    fun reloadTaskTurns(task: ChatTask) {
        viewModelScope.launch { performTaskTurns(task.id, ChatTaskHistorySignal.of(task), more = false) }
    }

    fun loadMoreTaskTurns() {
        val state = _taskTurns.value
        if (!state.hasMore || state.isLoading) return
        viewModelScope.launch { performTaskTurns(state.taskId, state.signal, more = true) }
    }

    /**
     * Forgets the exchanges once that task's pane is closed, and gives up on a
     * page still in the air — the next pane opens with nothing read, which is
     * what it shows.
     */
    fun clearTaskTurns() {
        turnsReadSeq++
        _taskTurns.value = ChatTaskTurnsUiState()
    }

    internal suspend fun performTaskTurns(
        taskId: String,
        signal: ChatTaskHistorySignal,
        more: Boolean,
    ): Boolean {
        val current = _taskTurns.value
        // Paging is same-task and additive, so a second one while the first is
        // in flight would append the same page twice. A first page for another
        // task is not blocked: it supersedes, and the older read's reply is
        // dropped by the sequence below.
        if (more && current.isLoading) return false
        if (!more && current.isLoading && current.taskId == taskId && current.signal == signal) return false
        val mine = ++turnsReadSeq
        val sameTask = current.taskId == taskId
        // Paging goes backwards: the cursor is the oldest exchange on screen and
        // the page it asks for is the ones before that. A read that is not
        // paging has no bound, which is "from this task's latest exchange" —
        // so the first thing a person sees is the newest page, not the oldest.
        val before = if (more && sameTask) current.nextCursor else 0
        val kept = if (sameTask) current.turns else emptyList()
        val keptCursor = if (sameTask) current.nextCursor else 0
        // What is already on screen stays there until the new page replaces it.
        // A re-read happens while somebody is reading — a turn arrived on the
        // task whose section is open — and blanking a long exchange to a
        // spinner would take away what they were reading to announce that
        // there is now more of it. Another task's page is not kept: that one is
        // not this task's to show.
        val shown = if (sameTask) current.turns else emptyList()
        _taskTurns.value = current.copy(
            taskId = taskId,
            signal = signal,
            turns = shown,
            // The cursor stays with what is still on screen. A re-read of the
            // latest page folds into those turns rather than replacing them, so
            // the exchanges they can still page back to have not gone anywhere.
            // Another task's cursor is not this task's.
            nextCursor = if (sameTask) current.nextCursor else 0,
            isLoading = true,
            // A first page that never arrives leaves the pane unread rather
            // than holding an empty history it never read — unless something is
            // still on screen from the read before it, which *was* read.
            hasLoaded = more || shown.isNotEmpty(),
            error = null,
        )
        return try {
            val page = api.chatTaskTurns(taskId, before, CHAT_TASK_TURNS_PAGE)
            // A page that lost its race belongs to a task the pane has left, or
            // to a pane that is closed. Showing it would put one task's
            // exchanges under another's name.
            if (mine != turnsReadSeq) return false
            // Pages arrive newest first: a page asked for below what is on
            // screen is appended under it, and a re-read of the latest page is
            // folded into the top. [mergeChatTaskTurns] is what keeps a turn
            // the parent filled in place from arriving twice, and what refuses
            // to glue two runs that do not meet.
            val merged = mergeChatTaskTurns(kept, keptCursor, page, more)
            _taskTurns.value = ChatTaskTurnsUiState(
                taskId = taskId,
                taskVersion = page.taskVersion,
                signal = signal,
                turns = merged.turns,
                nextCursor = merged.nextCursor,
                hasLoaded = true,
            )
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != turnsReadSeq) return false
            // The platform's answers stay different things: a task this slot
            // does not have, a session with no live pod, a deployment that
            // keeps no work records, one that cannot read them latest-first
            // yet, and anything else. None of them is "this task has no work".
            _taskTurns.value = _taskTurns.value.copy(
                isLoading = false,
                hasLoaded = true,
                error = ChatTaskTurnsError.from(e),
            )
            false
        }
    }

    /**
     * Reads [task]'s review materials, or does nothing when the pane already
     * holds them for this signal. One call, for the one task that is open.
     */
    fun loadTaskMaterials(task: ChatTask) {
        viewModelScope.launch { openTaskMaterials(task) }
    }

    /**
     * Reading them, as one suspending step so it can be driven without a main
     * looper. True when an answer was actually read — false is "the pane
     * already holds this", which costs nothing.
     */
    internal suspend fun openTaskMaterials(task: ChatTask): Boolean {
        val want = ChatTaskHistorySignal.of(task)
        if (_taskMaterials.value.holds(task.id, want)) return false
        return performTaskMaterials(task.id, want)
    }

    /** Reads them again whatever the pane holds — the retry. */
    fun reloadTaskMaterials(task: ChatTask) {
        viewModelScope.launch { performTaskMaterials(task.id, ChatTaskHistorySignal.of(task)) }
    }

    /** Forgets them once the pane is closed, and gives up on one in the air. */
    fun clearTaskMaterials() {
        materialsReadSeq++
        _taskMaterials.value = ChatTaskMaterialsUiState()
    }

    internal suspend fun performTaskMaterials(
        taskId: String,
        signal: ChatTaskHistorySignal,
    ): Boolean {
        val current = _taskMaterials.value
        if (current.isLoading && current.taskId == taskId && current.signal == signal) return false
        val mine = ++materialsReadSeq
        val sameTask = current.taskId == taskId
        // What is already on screen stays there while a re-read runs. A re-read
        // happens because a turn arrived, and blanking the pull requests
        // somebody is reading to announce that there may now be more of them
        // takes away the thing they opened the task for. Another task's
        // materials are not kept: those are not this task's to show.
        _taskMaterials.value = ChatTaskMaterialsUiState(
            taskId = taskId,
            signal = signal,
            materials = if (sameTask) current.materials else ChatTaskMaterials(),
            isLoading = true,
            hasLoaded = sameTask && current.hasLoaded,
        )
        return try {
            val answer = api.chatTaskMaterials(taskId)
            // An answer that lost its race belongs to a task the pane has left.
            if (mine != materialsReadSeq) return false
            // An answer about another task is not this task's, however it got
            // here: showing it would put one task's pull requests under
            // another's name.
            if (answer.taskId.isNotEmpty() && answer.taskId != taskId) return false
            _taskMaterials.value = ChatTaskMaterialsUiState(
                taskId = taskId,
                signal = signal,
                materials = answer,
                hasLoaded = true,
            )
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != materialsReadSeq) return false
            // [ChatTaskMaterialsUiState.hasLoaded] stays what it was: it means
            // an answer was read, and a refusal is not one. The pane needs the
            // difference — it keeps its one loading state while a retry runs
            // instead of drawing four "없음" headings that would read as "this
            // task produced nothing", which is the one thing a failure must
            // never look like.
            _taskMaterials.value = _taskMaterials.value.copy(
                isLoading = false,
                error = ChatTaskMaterialsError.from(e),
            )
            false
        }
    }

    /**
     * Reads what [task]'s pull requests are waiting on from a person, or does
     * nothing when the pane already holds that answer for this signal.
     */
    fun loadTaskManualApproval(task: ChatTask) {
        viewModelScope.launch { openTaskManualApproval(task) }
    }

    /** The read, as one suspending step so it can be driven without a looper. */
    internal suspend fun openTaskManualApproval(task: ChatTask): Boolean {
        val want = ChatTaskHistorySignal.of(task)
        if (_taskManualApproval.value.holds(task.id, want)) return false
        return performTaskManualApproval(task.id, want)
    }

    /** Reads it again whatever the pane holds — the retry, and the re-read after a request. */
    fun reloadTaskManualApproval(task: ChatTask) {
        viewModelScope.launch { performTaskManualApproval(task.id, ChatTaskHistorySignal.of(task)) }
    }

    /** Forgets it once the pane is closed, and gives up on a read in the air. */
    fun clearTaskManualApproval() {
        manualApprovalReadSeq++
        _taskManualApproval.value = ChatTaskManualApprovalUiState()
    }

    internal suspend fun performTaskManualApproval(
        taskId: String,
        signal: ChatTaskHistorySignal,
        // After a press, a read already in the air may have looked before it.
        supersede: Boolean = false,
    ): Boolean {
        val current = _taskManualApproval.value
        if (!supersede && current.isLoading && current.taskId == taskId && current.signal == signal) return false
        val mine = ++manualApprovalReadSeq
        val sameTask = current.taskId == taskId
        // What is on screen stays while a re-read runs, and so does the outcome
        // of a press on this same task: a re-read is what *follows* a press, and
        // blanking the sentence that says the request was filed would leave
        // somebody who just pressed looking at a button again with no account of
        // what their press did.
        _taskManualApproval.value = ChatTaskManualApprovalUiState(
            taskId = taskId,
            signal = signal,
            approval = if (sameTask) current.approval else ChatTaskManualApproval(),
            isLoading = true,
            hasLoaded = sameTask && current.hasLoaded,
            requesting = if (sameTask) current.requesting else null,
            filed = if (sameTask) current.filed else null,
            filedKey = if (sameTask) current.filedKey else null,
            requestError = if (sameTask) current.requestError else null,
            errorKey = if (sameTask) current.errorKey else null,
            deciding = if (sameTask) current.deciding else null,
            decided = if (sameTask) current.decided else null,
        )
        return try {
            val answer = api.chatTaskManualApproval(taskId)
            if (mine != manualApprovalReadSeq) return false
            // An answer about another task is not this task's, however it got
            // here: it would put one task's pull requests under another's name.
            if (answer.taskId.isNotEmpty() && answer.taskId != taskId) return false
            _taskManualApproval.value = _taskManualApproval.value.copy(
                approval = answer,
                isLoading = false,
                hasLoaded = true,
                readError = null,
            )
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != manualApprovalReadSeq) return false
            _taskManualApproval.value = _taskManualApproval.value.copy(
                isLoading = false,
                hasLoaded = true,
                readError = ChatManualApprovalReadError.from(e),
            )
            false
        }
    }

    /**
     * Asks the owner to write one required human approval on one pull request's
     * current head.
     *
     * Nothing here approves, merges, or writes a status. What it files is a
     * request in the same inbox an agent's goes to, which only the owner's
     * decision acts on.
     *
     * Two guards keep a second press from becoming a second request: this one,
     * which refuses while a press is in flight, and the backend's, which refuses
     * to file a second pending request for the same commit and context and says
     * the waiting one is the answer. The second is the one that holds across a
     * reconnect or a retry of a press whose answer never arrived — this one only
     * saves the round trip.
     */
    fun requestTaskManualApproval(task: ChatTask, target: ChatManualApprovalTarget, context: String) {
        viewModelScope.launch { performManualApprovalRequest(task, target, context) }
    }

    internal suspend fun performManualApprovalRequest(
        task: ChatTask,
        target: ChatManualApprovalTarget,
        context: String,
    ): Boolean {
        val key = ChatManualApprovalKey(target.repo, target.number, target.headSha, context)
        val current = _taskManualApproval.value
        if (current.isBusy) return false
        // The screen disables the button for every one of these; this is the
        // guard that holds when a press gets through anyway, and the reason it
        // repeats the check rather than trusting the press.
        if (current.taskId != task.id || !current.approval.inReview) return false
        if (target.headSha.length != FULL_SHA_LENGTH) return false
        _taskManualApproval.value = current.copy(
            requesting = key,
            filed = null,
            filedKey = null,
            requestError = null,
            errorKey = null,
            decided = null,
        )
        return try {
            val filed = api.requestChatTaskManualApproval(
                taskId = task.id,
                repo = target.repo,
                number = target.number,
                sha = target.headSha,
                context = context,
            )
            _taskManualApproval.value = _taskManualApproval.value.copy(
                requesting = null, filed = filed, filedKey = key,
            )
            // What the screen should now say has changed — the context is
            // waiting rather than requestable — so it is read again. The outcome
            // above survives that read.
            performTaskManualApproval(task.id, ChatTaskHistorySignal.of(task), supersede = true)
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val error = ChatManualApprovalError.from(e)
            _taskManualApproval.value = _taskManualApproval.value.copy(
                requesting = null, requestError = error, errorKey = key,
            )
            // A moved head means the screen is describing a commit that is no
            // longer this pull request's. Reading again is what puts the new one
            // on screen, so the next press is about the commit that is actually
            // there — the earlier commit's request stays with that commit.
            if (error == ChatManualApprovalError.HEAD_MOVED) {
                performTaskManualApproval(task.id, ChatTaskHistorySignal.of(task))
            }
            false
        }
    }

    /**
     * Approves or rejects one request the person confirmed. [onSettled] runs
     * whatever the answer was, because a lost answer may still have decided it.
     */
    fun decideTaskManualApproval(
        task: ChatTask,
        target: ChatManualApprovalTarget,
        requestId: String,
        decision: ApprovalDecision,
        onSettled: () -> Unit = {},
    ) {
        viewModelScope.launch {
            if (performManualApprovalDecision(task, target, requestId, decision)) onSettled()
        }
    }

    /** Whether a decision was sent. */
    internal suspend fun performManualApprovalDecision(
        task: ChatTask,
        target: ChatManualApprovalTarget,
        requestId: String,
        decision: ApprovalDecision,
    ): Boolean {
        val current = _taskManualApproval.value
        if (current.isBusy || current.taskId != task.id) return false
        val request = current.decidable(target, requestId)
        if (request == null) {
            // The dialog outlived what it was about.
            _taskManualApproval.value = current.copy(
                decided = ChatManualApprovalDecisionResult(
                    "그 사이 요청이나 커밋이 바뀌어 결정하지 않았어요.", failed = true, target = target.label,
                ),
            )
            return false
        }
        _taskManualApproval.value = current.copy(
            deciding = requestId,
            filed = null, filedKey = null, requestError = null, errorKey = null, decided = null,
        )
        val result = try {
            val got = api.decideChatTaskManualApproval(task.id, target, request, decision)
            ChatManualApprovalDecisionResult(
                if (got.status == "APPROVED") "승인했어요." else "거절했어요.",
                failed = false,
            )
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            chatManualApprovalDecisionResult(e)
        }
        // The pane may have moved to another task while this was in the air.
        if (_taskManualApproval.value.taskId == task.id) {
            _taskManualApproval.update { it.copy(deciding = null, decided = result.copy(target = target.label)) }
            performTaskManualApproval(task.id, ChatTaskHistorySignal.of(task), supersede = true)
        }
        return true
    }

    /** Clears the last press's outcome once the pane has shown it. */
    fun dismissTaskManualApproval() {
        _taskManualApproval.update {
            it.copy(
                filed = null, filedKey = null, requestError = null, errorKey = null,
                decided = null,
            )
        }
    }

    /**
     * Pins [task] to the top of the panel, or takes the pin off.
     *
     * It changes this device's settings and nothing else — no request is sent,
     * the task's own records are untouched, and another device signed in to the
     * same account keeps its own pins. A session the panel has not named yet
     * cannot be pinned in, because a pin with no session to hang on could not
     * be read back and would look like a pin that was quietly dropped.
     */
    fun toggleTaskPin(task: ChatTask) {
        val current = _tasks.value
        if (current.sessionId.isEmpty()) return
        val next = if (task.id in current.pinned) current.pinned - task.id else current.pinned + task.id
        _tasks.update { it.copy(pinned = next) }
        pins.save(current.sessionId, next)
    }

    /** Clears the last request's outcome once the panel has shown it. */
    fun dismissTaskReviewAnswer() {
        _taskReviewAnswer.update { it.copy(stored = null, replayed = false, error = null) }
    }

    internal suspend fun performTaskReviewAnswer(
        task: ChatTask,
        requestID: String,
        request: String,
        choiceTurnId: Long = 0,
    ): Boolean {
        val text = chatTaskReviewAnswerText(request)
        if (text.isEmpty()) return false
        // A second tap while the first is in flight would store the request
        // twice if the backend had not seen the first one yet; the panel also
        // disables its button, and this is the guard that holds when a tap gets
        // through anyway. The request id makes the retry of a lost answer safe,
        // and this makes the double tap unnecessary.
        if (_taskReviewAnswer.value.isStoring) return false
        if (text.toByteArray(Charsets.UTF_8).size > CHAT_TASK_REVIEW_ANSWER_MAX_BYTES) {
            _taskReviewAnswer.value = ChatTaskReviewAnswerUiState(taskId = task.id, error = ChatTaskReviewAnswerError.INVALID)
            return false
        }
        _taskReviewAnswer.value = ChatTaskReviewAnswerUiState(taskId = task.id, isStoring = true)
        try {
            val stored = api.storeChatTaskReviewAnswer(task.id, requestID, text, choiceTurnId)
            // Nothing is added to the conversation and no reply is awaited: the
            // request is the task's next turn now, and the parent finds it when
            // it next reads the task's open turns. Storing therefore works
            // while a reply is being written.
            _taskReviewAnswer.value = ChatTaskReviewAnswerUiState(
                taskId = task.id,
                stored = stored.turn,
                replayed = stored.replayed,
            )
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _taskReviewAnswer.value = ChatTaskReviewAnswerUiState(taskId = task.id, error = ChatTaskReviewAnswerError.from(e))
            return false
        }
    }

    /**
     * Reads the conversation: only what came after the last read, and nothing
     * at all when the server answers 304. Its newest page is read when there is
     * no read to continue from — before the first one, and whenever an answer
     * turns out to be a different conversation than the one on screen, whose
     * ids this cursor says nothing about.
     */
    internal suspend fun load() {
        val mine = ++readSeq
        try {
            val after = cursor
            val known = _state.value.conversation?.id
            if (after == null || known == null) {
                loadFirstPage(mine)
            } else {
                when (val reply = api.chatAfter(after, etag)) {
                    // Nothing changed, so nothing is applied — in particular the
                    // messages on screen are not replaced by the empty body.
                    Conditional.NotModified -> Unit
                    is Conditional.Fresh ->
                        if (reply.value.conversation.id != known) {
                            loadFirstPage(mine)
                        } else if (mine == readSeq) {
                            applyView(reply.value, merging = true)
                            etag = reply.etag
                        }
                }
            }
            if (mine != readSeq) return
            _state.update {
                it.copy(hasLoaded = true, error = if (it.error == ChatError.UNREACHABLE) null else it.error)
            }
            topics.catchUp()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // A superseded read's failure is not the screen's: a newer read has
            // answered, and its outcome is the one the screen is showing.
            if (mine != readSeq) return
            _state.update { it.copy(hasLoaded = true, error = ChatError.from(e)) }
        }
    }

    /**
     * The conversation's newest page, which is where the screen starts and
     * where it starts over when the conversation turns out to be another one.
     *
     * Starting over drops the older pages that were read: they belong to the
     * conversation that is no longer on screen, and the page just read says
     * from scratch how far back this one goes.
     */
    private suspend fun loadFirstPage(mine: Long) {
        // Checked before the request, not only after it: a superseded read that
        // was answered with another conversation would otherwise fall back to
        // reading that conversation's page just to throw the answer away. The
        // newest read is already reading it.
        if (mine != readSeq) return
        val view = api.chatLatest(CHAT_PAGE)
        // Checked again: the newest read can change while this one is in the
        // air, and then this answer is not the screen's to apply.
        if (mine != readSeq) return
        applyView(view, merging = false)
        etag = null
    }

    private fun applyView(view: ChatView, merging: Boolean) {
        // Before the messages are merged, which is what says which of them are new.
        if (!merging) topics.leavePast()
        topics.onView(view, merging, scrollMemory)
        _state.update {
            it.copy(
                conversation = view.conversation,
                messages = if (merging) it.messages.merging(view.messages) else view.messages,
                pending = view.pending,
                queued = view.queued,
                // How far back the conversation goes is the first page's word,
                // never an increment's — see ChatUiState.hasOlder. A first
                // page also ends whatever read of the past was in the air and
                // clears its failure: that read was about the conversation
                // being replaced.
                hasOlder = if (merging) it.hasOlder else view.hasMore,
                olderCursor = if (merging) it.olderCursor else view.prevCursor,
                isLoadingOlder = if (merging) it.isLoadingOlder else false,
                olderError = if (merging) it.olderError else null,
            )
        }
        // Which conversation the unsent words belong to is settled here, where
        // the conversation itself arrives — a read that turns out to be another
        // conversation drops them instead of offering them under it.
        _draft.update { it.belongingTo(view.conversation.id) }
        val newest = view.messages.lastOrNull()?.id ?: 0L
        cursor = if (merging) maxOf(cursor ?: 0L, newest) else newest
        if (!merging) olderReadSeq++
    }

    /** Reads the page before the oldest message held and puts it in front of them. */
    fun loadOlder() {
        viewModelScope.launch { if (topics.state.value.past != null) topics.readPast(after = false) else performLoadOlder() }
    }

    /**
     * Reading back one page, as one suspending step so it can be driven without
     * a main looper. True when a page was read.
     *
     * The page is bounded by a cursor, which is a message id, so it is the same
     * page no matter what arrives in the conversation meanwhile — a reply
     * landing mid-read gets an id above everything held and comes down the
     * poll's `?after` read instead. Merging by id on top of that leaves no room
     * for a gap, a repeat, or a reordering: the retry of a page whose answer
     * never arrived is the same page, and applying it twice is applying it once.
     */
    internal suspend fun performLoadOlder(limit: Int = CHAT_PAGE): Boolean {
        val state = _state.value
        if (!state.canLoadOlder) return false
        val mine = ++olderReadSeq
        val from = state.olderCursor
        // What is on screen stays on screen while the past is fetched: this
        // read is somebody asking for *more*, not for what they have to be
        // taken away and given back.
        _state.update { it.copy(isLoadingOlder = true, olderError = null) }
        return try {
            val page = api.chatMessagesBefore(from, limit)
            // A page that lost its race belongs to a conversation the screen
            // has left, or to a cursor it has already read past.
            if (mine != olderReadSeq) return false
            _state.update {
                it.copy(
                    messages = it.messages.merging(page.messages),
                    hasOlder = page.hasMore,
                    // Keep the cursor that was read from when the answer
                    // carries none — an empty page before a cursor that still
                    // promised more would otherwise leave nothing to retry.
                    olderCursor = if (page.hasMore) page.prevCursor else 0,
                    isLoadingOlder = false,
                )
            }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != olderReadSeq) return false
            // The failure is the read's, not the conversation's: the messages,
            // the reply in progress and the cursor all stay as they are, so the
            // same tap retries the same page.
            _state.update { it.copy(isLoadingOlder = false, olderError = ChatError.from(e)) }
            false
        }
    }

    /**
     * Brings [messageId], where a reading was left, on screen: by reading back
     * to it when it is near, and from around it when it is not.
     */
    internal suspend fun reach(messageId: Long): ChatReach {
        val topicId = topics.place
        repeat(REACH_PAGES + 1) { turn ->
            val shown = combine(state, topics.state) { chat, t -> if (t.topicId == topicId) t.view(chat) else null }
                .first { it == null || !it.isLoadingOlder } ?: return ChatReach.MISSED
            if (shown.messages.any { it.id == messageId }) return ChatReach.FOUND
            if (shown.hasNewer) return topics.performOpenPast(messageId)
            val passed = shown.messages.firstOrNull().let { it == null || it.id < messageId }
            if (passed || !shown.hasOlder) return ChatReach.GONE
            // Further back than this it is the messages around it that are shown.
            if (turn == REACH_PAGES) return topics.performOpenPast(messageId)
            val read = if (topicId == 0L) performLoadOlder(REACH_PAGE) else topics.performLoadOlder(REACH_PAGE)
            if (!read) return ChatReach.MISSED
        }
        return ChatReach.GONE
    }

    // Reads right away instead of waiting for the next poll tick, and reads the
    // same way a poll does: what came after the last read. A tap is therefore
    // the cost of one poll rather than of the whole conversation, which on a
    // long one was megabytes (PRD-AI채팅.AC1, 2026-11-28 개정). The background
    // poll loop keeps calling load() on its own schedule the whole time; the
    // two overlapping is what readSeq is for.
    internal suspend fun performSync(): Boolean {
        if (!_state.value.canSync) return false
        _state.update { it.copy(isSyncing = true) }
        try {
            load()
            return true
        } finally {
            _state.update { it.copy(isSyncing = false) }
        }
    }

    internal suspend fun loadTasks() {
        val mine = ++taskReadSeq
        try {
            val list = api.chatTasks()
            // A reply that lost its race is stale; applying it would move the
            // panel backwards.
            if (mine != taskReadSeq) return
            // The pins on screen are the ones this device wrote for the session
            // the rows came from, so they are read again only when that session
            // changes: a poll every few seconds does not go back to the
            // settings for an answer it already has, and a pin made between two
            // polls is not undone by the older one.
            val current = _tasks.value
            val pinned = if (current.sessionId == list.sessionId) current.pinned else pins.load(list.sessionId)
            _tasks.update {
                // A reply for another session replaces the list outright — two
                // sessions' tasks are never shown together, and the conversation
                // that moved on does not keep the old session's rows.
                it.copy(
                    sessionId = list.sessionId,
                    tasks = list.tasks,
                    counts = list.counts,
                    truncated = list.truncated,
                    hasLoaded = true,
                    error = null,
                    pinned = pinned,
                    // Stamped here and nowhere else: this is the one place rows
                    // the panel is going to draw arrive. A read that lost its
                    // race returned above without touching it, so the time on
                    // screen belongs to the list on screen.
                    lastRefreshedAt = clock(),
                )
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != taskReadSeq) return
            val failure = ChatTaskError.from(e)
            // The list that is on screen belongs to a session we can no longer
            // read, so it is cleared rather than left to look current. The read
            // time goes with it: a "last updated" line over a list that has
            // been taken away would date rows nobody can see any more, and the
            // failure itself is what the panel owes the user instead.
            _tasks.update {
                it.copy(
                    tasks = emptyList(),
                    counts = emptyMap(),
                    truncated = false,
                    hasLoaded = true,
                    error = failure,
                    lastRefreshedAt = null,
                )
            }
        }
    }

    internal suspend fun performSend(content: String, topicId: Long = topics.place): Boolean {
        val text = content.trim()
        val attached = _state.value.attachments
        // Words, photos, or both — but not nothing.
        if ((text.isEmpty() && attached.isEmpty()) || !_state.value.canSend) return false
        if (text.toByteArray(Charsets.UTF_8).size > CHAT_MAX_MESSAGE_BYTES) {
            _state.update { it.copy(error = ChatError.TOO_LARGE) }
            return false
        }
        // Which conversation this send belongs to, and how far the server had
        // been read when it went out. Both are looked at again when the answer
        // lands: the server stores the message *before* answering the send, so
        // a poll in between comes back carrying this very message — and often
        // the answer to it as well.
        val sentTo = _state.value.conversation?.id
        val readTo = cursor ?: 0L
        val from = topics.place
        val ids = attached.map { it.id }
        val key = topics.sendKey(from, topicId, text, ids)
        // What was just said is at the end.
        topics.leavePast()
        _state.update { it.copy(isSending = true, error = null, notice = null, attachmentError = null) }
        try {
            when (val outcome = api.sendChatMessage(text, ids, topicId, key)) {
                is ChatSendOutcome.Sent -> applySent(outcome.message, sentTo)
                is ChatSendOutcome.Queued -> {
                    applyQueued(outcome.queued, sentTo, readTo)
                    if (key != null && stillOurs(_state.value, sentTo)) {
                        topics.hold(ChatHeldSend(outcome.queued.id, key, text, ids, topicId))
                    }
                }
                // Nothing on the server to point at, so the words stay here and
                // sending them again asks about the same message.
                ChatSendOutcome.Unconfirmed -> {
                    _state.update { it.copy(error = ChatError.UNCONFIRMED) }
                    return false
                }
                ChatSendOutcome.Canceled -> {
                    topics.sendSettled(from)
                    _state.update { it.copy(error = ChatError.CANCELED) }
                    return false
                }
            }
            if (!stillOurs(_state.value, sentTo)) return true
            topics.sendSettled(from)
            // The photos went out with the message, so the composer they were
            // on lets go of them, on either outcome.
            topics.editComposer(from) { now -> now.copy(attachments = now.attachments.filterNot { it.id in ids }) }
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // The photos stay on the composer so the retry sends the same
            // message. The server holds the same ids, so retrying names them
            // again rather than uploading a second copy.
            val why = ChatError.from(e)
            topics.markGone(from, goneAttachments(e))
            if (why == ChatError.KEY_REUSED) topics.sendSettled(from)
            if (why == ChatError.TOPIC_NOT_ACTIVE || why == ChatError.TOPIC_GONE) topics.topicsMoved()
            _state.update { it.copy(error = why) }
            return false
        } finally {
            _state.update { it.copy(isSending = false) }
        }
    }

    /**
     * Asks about the waiting message again, as the very message it was: the
     * same key with the same words, so an answer that was lost is found and
     * nothing is sent twice. Without the key this only reads the conversation.
     */
    internal suspend fun performRecheckQueued() {
        val queued = _state.value.queued ?: return
        val held = topics.held?.takeIf { it.queuedId == queued.id }
        if (held == null || _state.value.isSending) {
            performSync()
            return
        }
        val sentTo = _state.value.conversation?.id
        _state.update { it.copy(isSending = true, error = null) }
        try {
            when (val outcome = api.sendChatMessage(held.content, held.attachmentIds, held.topicId, held.key)) {
                is ChatSendOutcome.Sent -> {
                    applySent(outcome.message, sentTo)
                    _state.update { if (it.queued?.id == queued.id) it.copy(queued = null) else it }
                    topics.hold(null)
                }
                is ChatSendOutcome.Queued -> _state.update {
                    if (it.queued?.id == queued.id) it.copy(queued = outcome.queued) else it
                }
                ChatSendOutcome.Unconfirmed -> Unit
                ChatSendOutcome.Canceled -> {
                    _state.update { if (it.queued?.id == queued.id) it.copy(queued = null) else it }
                    topics.hold(null)
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = ChatError.from(e)) }
        } finally {
            _state.update { it.copy(isSending = false) }
        }
    }

    /**
     * The message a send got back, put where it belongs on screen.
     *
     * Merged by id, not appended: the server stores the message before it
     * answers the send, so a poll that overtakes the answer brings the same
     * message back — and with it, often, the reply to it, which has a larger
     * id. Appending then showed the message twice and out of order, the reply
     * sitting above the question it answered.
     */
    private fun applySent(message: ChatMessage, sentTo: Long?) {
        if (stillOurs(_state.value, sentTo)) topics.merge(message)
        _state.update {
            if (!stillOurs(it, sentTo)) return@update it
            it.copy(
                messages = it.messages.merging(listOf(message)),
                // The «입력 중» bubble this puts up is a guess that an answer is
                // coming, and it is only the app's to make while the server has
                // said nothing newer than the message just sent. Once a read has
                // got past it, what the server says about the answer — including
                // that it is finished, so there is no reply in progress — is the
                // word that holds, and guessing here would put the screen back to
                // waiting for an answer that has already arrived.
                pending = if (it.pending != null || (cursor ?: 0L) > message.id) it.pending else ChatPending(topicId = message.topicId),
            )
        }
    }

    /**
     * The message a send got held for after the reply in progress.
     *
     * [readTo] is the server-read cursor from when the send went out. A waiting
     * message lives on the server, so only the server says whether it is still
     * waiting — and if a read has delivered newer messages since this send,
     * that read already carries the answer: by then the message may have been
     * sent, which is a bubble in the list and nothing waiting. Putting this
     * answer's queued back would show it waiting under its own sent bubble.
     */
    private fun applyQueued(queued: ChatQueued, sentTo: Long?, readTo: Long) {
        _state.update {
            when {
                !stillOurs(it, sentTo) -> it
                (cursor ?: 0L) > readTo -> it
                else -> it.copy(queued = queued)
            }
        }
    }

    /**
     * Whether an answer that was in the air is still this screen's to apply.
     *
     * The conversation can be replaced under a send — load() starts the newest
     * page over when a read names a different one — and that send's message
     * belongs to the conversation that has left, not to the one now on screen.
     */
    private fun stillOurs(state: ChatUiState, sentTo: Long?): Boolean {
        val now = state.conversation?.id
        return sentTo == null || now == null || now == sentTo
    }

    /**
     * Attaches one picked photo to the next message.
     *
     * [bytes] is null when the picker handed back something unreadable — a
     * cancelled pick never reaches here at all. The format is decided by the
     * server from the bytes themselves, so a HEIC named `.jpg` is refused there
     * rather than silently converted; the size is pre-checked here only so the
     * person is told before a 10 MiB upload rather than after it.
     */
    fun attach(filename: String, bytes: ByteArray?) {
        viewModelScope.launch { performAttach(filename, bytes) }
    }

    internal suspend fun performAttach(filename: String, bytes: ByteArray?): Boolean {
        val refusal = attachmentRefusal(_state.value.attachments, bytes)
        if (bytes == null || refusal != null) {
            _state.update { it.copy(attachmentError = refusal) }
            return false
        }
        // The photo joins the message it was picked for, even if the person has
        // moved to another topic while it was uploading.
        val from = topics.place
        _state.update { it.copy(isAttaching = true, attachmentError = null) }
        try {
            val saved = api.uploadChatAttachment(filename, bytes)
            topics.editComposer(from) { it.copy(attachments = it.attachments + saved) }
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(attachmentError = ChatAttachmentError.from(e)) }
            return false
        } finally {
            _state.update { it.copy(isAttaching = false) }
        }
    }

    /** Takes one photo back off the message before it is sent. */
    fun removeAttachment(id: String) {
        viewModelScope.launch { performRemoveAttachment(id) }
    }

    internal suspend fun performRemoveAttachment(id: String): Boolean {
        // Dropped from the composer first: the chip goes away on the tap even if
        // the server call is slow, and a delete that fails leaves nothing the
        // next send would name — the copy ages out on its own within a day.
        _state.update { it.copy(attachments = it.attachments.filterNot { a -> a.id == id }, attachmentError = null) }
        topics.keepComposer()
        return try {
            api.deleteChatAttachment(id)
            true
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            false
        }
    }

    /**
     * Says that a pick could not happen for a named reason — a refused camera
     * permission today.
     *
     * Separate from [attach] so a refusal is reported as itself: telling
     * somebody who declined the camera that their photo "could not be read"
     * would be a different, untrue thing.
     */
    fun reportAttachmentRefusal(reason: ChatAttachmentError) {
        _state.update { it.copy(attachmentError = reason) }
    }

    /** Clears the message about a photo that could not be attached. */
    fun dismissAttachmentError() {
        _state.update { it.copy(attachmentError = null) }
    }

    /** A 404 means the queued message was already dispatched just as the
     * user cancelled — not an error worth showing, since it is about to
     * appear as a sent message. */
    internal suspend fun performCancelQueued() {
        val queued = _state.value.queued ?: return
        try {
            api.cancelQueuedChatMessage(queued.id)
        } catch (e: CancellationException) {
            throw e
        } catch (e: ApiException.BadStatus) {
            if (e.status != 404) {
                _state.update { it.copy(error = ChatError.from(e)) }
                return
            }
        } catch (e: Exception) {
            _state.update { it.copy(error = ChatError.from(e)) }
            return
        }
        topics.hold(null)
        _state.update {
            it.copy(queued = null, notice = if (queued.isUnconfirmed) CANCELED_UNCONFIRMED else it.notice)
        }
    }

    internal suspend fun performRefreshPlugins() {
        if (!_state.value.canRefresh) return
        _state.update { it.copy(isRefreshing = true, error = null, notice = null) }
        try {
            val result = api.refreshChatPlugins()
            _state.update { it.copy(notice = refreshNotice(result)) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = ChatError.from(e, refreshing = true)) }
        } finally {
            _state.update { it.copy(isRefreshing = false) }
        }
    }

    /**
     * The archive itself, as one suspending step so it can be driven without a
     * main looper. True only when the platform took the request.
     *
     * The conversation is re-read afterwards either way: on success because the
     * history and the session it points at are untouched and the screen should
     * show that (PRD-1 AC4), and on the two refusals that mean the screen's
     * idea of the session is stale. Nothing here touches the draft — a refusal
     * must not cost the words somebody is in the middle of writing.
     */
    internal suspend fun performArchive(sessionId: String): Boolean {
        if (sessionId.isEmpty() || !_state.value.canArchive) return false
        _state.update { it.copy(isArchiving = true, archiveError = null, notice = null, error = null) }
        try {
            val result = api.archiveChatSession(sessionId)
            _state.update { it.copy(notice = archiveNotice(result)) }
            load()
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val failure = ChatArchiveError.from(e)
            _state.update { it.copy(archiveError = failure) }
            if (failure.rereadsConversation) load()
            return false
        } finally {
            _state.update { it.copy(isArchiving = false) }
        }
    }

    companion object {
        // What one stored request may carry. The backend and the ledger bound
        // it too; this is the app saying so before the hop.
        const val CHAT_TASK_REVIEW_ANSWER_MAX_BYTES = 4_000

        // One history page: small enough that the first page is quick and the
        // rest is one tap away.
        const val CHAT_TASK_TURNS_PAGE = 20

        // A commit sha in full. A request is written to one commit, and a prefix
        // names whatever it resolves to later — so a head the server answered as
        // anything shorter is not one this app will ask about.
        const val FULL_SHA_LENGTH = 40

        // One page of the conversation. Enough that opening the screen shows
        // more than fits on it — so the first thing somebody does is read, not
        // fetch — and small enough that it is a page rather than the history
        // (PRD-AI채팅.AC1, 2026-11-28 개정). The backend caps it at 200.
        const val CHAT_PAGE = 30

        /** The most one read of messages may ask for, and how many of them a restored reading may take. */
        internal const val REACH_PAGE = 200
        internal const val REACH_PAGES = 2

        const val REPLY_POLL_MILLIS = 1_500L
        const val IDLE_POLL_MILLIS = 15_000L

        // The ledger moves with a turn, so the panel reads more often while a
        // reply is coming and rarely otherwise. It is slower than the chat's
        // own poll because a task list changes in steps, not words.
        const val TASKS_REPLY_POLL_MILLIS = 3_000L
        const val TASKS_IDLE_POLL_MILLIS = 20_000L

        /**
         * What became of the session, said from what the server read back —
         * never from what the tap hoped for. A platform that took the request
         * without the record reading archived yet gets the weaker sentence:
         * the request is in, and the environment is not claimed to be back.
         */
        const val CANCELED_UNCONFIRMED = "취소했어요. 이미 접수된 메시지였다면 답이 올 수 있어요."

        fun archiveNotice(result: ChatArchiveResult): String {
            if (!result.archived) {
                return "아카이브를 요청했어요. 환경 반납은 잠시 뒤 상태로 확인해 주세요. 대화는 그대로예요."
            }
            val size = AgentSessionFormatting.size(result.checkpoint?.sizeBytes)
            val taken = AgentSessionFormatting.relative(result.checkpoint?.createdAt)
            val detail = listOfNotNull(taken.takeIf { it != "—" }, size).joinToString(" · ")
            val suffix = if (detail.isEmpty()) "" else " ($detail)"
            return "아카이브됐어요 — 환경을 반납했어요$suffix. 대화는 그대로이고, 다음 메시지가 이 세션을 복원해요."
        }

        fun refreshNotice(result: ChatPluginRefresh): String = when {
            result.state == "unconfigured" -> "이 대화에는 새로 받을 스킬이 없어요."
            result.changedCount == 0 -> "스킬이 이미 최신이에요."
            else -> "스킬을 새로 받았어요 — 추가 ${result.added.size} · 수정 ${result.updated.size} · 삭제 ${result.removed.size}. 다음 답부터 반영돼요."
        }
    }
}
