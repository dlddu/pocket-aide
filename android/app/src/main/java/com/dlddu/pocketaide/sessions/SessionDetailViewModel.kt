package com.dlddu.pocketaide.sessions

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.dlddu.pocketaide.api.ApiClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlin.coroutines.coroutineContext

data class SessionDetailUiState(
    val session: AgentSession,
    val type: AgentSessionWorkloadType? = null,
    val output: AgentSessionOutput = AgentSessionOutput(),
    val displayText: String = "",
    val transcript: AgentSessionTranscript = AgentSessionTranscript(),
    val phase: AgentSessionResponsePhase = AgentSessionResponsePhase.NONE,
    val hasLoadedOutput: Boolean = false,
    val isSending: Boolean = false,
    val isRestoring: Boolean = false,
    val isArchiving: Boolean = false,
    val isDeleting: Boolean = false,
    val isRefreshingState: Boolean = false,
    val isRefreshingPlugins: Boolean = false,
    val isStopping: Boolean = false,
    val deleted: Boolean = false,
    val error: AgentSessionError? = null,
    /** Why the last action failed. Apart from [error], which the next successful poll clears. */
    val actionError: AgentSessionError? = null,
    val notice: String? = null,
    val runningTurn: AgentSessionRunningTurn? = null,
    val archiveUnconfirmed: Boolean = false,
    val stopTarget: AgentSessionStopTarget? = null,
    val stopOutcome: AgentSessionStopOutcome? = null,
    val stopError: AgentSessionError? = null,
) {
    val isTerminal: Boolean get() = type?.input == AgentSessionInput.TERMINAL
    val isBusy: Boolean get() = isRestoring || isArchiving || isDeleting
    private val isAwake: Boolean get() = session.state != AgentSessionState.SNAPSHOT && !isBusy && !archiveUnconfirmed
    val canSend: Boolean get() = isAwake && !isSending && !isRefreshingPlugins
    val canArchive: Boolean get() = isAwake && !isRefreshingPlugins
    val canRefreshState: Boolean get() = !isBusy && !isRefreshingState
    val isTurnActive: Boolean
        get() = runningTurn != null || phase == AgentSessionResponsePhase.QUEUED || phase == AgentSessionResponsePhase.STREAMING
    val canRefreshPlugins: Boolean
        get() = session.refreshesPlugins && isAwake && hasLoadedOutput && !isTurnActive && !isSending && !isRefreshingPlugins
    val canStopTurn: Boolean get() = session.stopsTurns && isAwake && runningTurn != null
    val isStopTargetRunning: Boolean get() = stopTarget != null && stopTarget.turn.ticket == runningTurn?.ticket
}

class SessionDetailViewModel(
    session: AgentSession,
    type: AgentSessionWorkloadType?,
    private val api: ApiClient,
    private val clock: () -> Long = System::currentTimeMillis,
) : ViewModel() {
    private val _state = MutableStateFlow(SessionDetailUiState(session = session, type = type))
    val state: StateFlow<SessionDetailUiState> = _state.asStateFlow()

    private var lastOutputAt = clock()
    private var lastPollAt: Long? = null
    private var lastStateAt: Long? = null
    private var archiveUnconfirmedSince = 0L
    private var catalogChecked = false
    private var awaitingThrough: Int? = null

    suspend fun pollWhileVisible() {
        while (coroutineContext.isActive) {
            tick()
            delay(POLL_INTERVAL_MILLIS)
        }
    }

    fun retry() {
        viewModelScope.launch { tick() }
    }

    fun send(prompt: String, onSent: () -> Unit) {
        viewModelScope.launch { if (performSend(prompt)) onSent() }
    }

    fun restore() {
        viewModelScope.launch { performRestore() }
    }

    fun archive() {
        viewModelScope.launch { performArchive() }
    }

    fun delete() {
        viewModelScope.launch { performDelete() }
    }

    fun recheckState() {
        viewModelScope.launch { performRefreshState() }
    }

    fun refreshPlugins() {
        viewModelScope.launch { performRefreshPlugins() }
    }

    fun openStop() = _state.update { state ->
        val turn = state.runningTurn
        if (!state.canStopTurn || turn == null) return@update state
        val request = state.transcript.turns.lastOrNull { it.seq == turn.seq }?.inputPreview.orEmpty()
        state.copy(stopTarget = AgentSessionStopTarget(turn, request), stopOutcome = null, stopError = null)
    }

    fun closeStop() = _state.update { it.copy(stopTarget = null, stopOutcome = null, stopError = null) }

    fun stop(text: String, onDelivered: () -> Unit) {
        viewModelScope.launch { if (performStop(text)) onDelivered() }
    }

    fun dismissMessages() = _state.update { it.copy(actionError = null, notice = null) }

    fun resumeAfterArchive() = _state.update { it.copy(archiveUnconfirmed = false) }

    internal suspend fun tick() {
        if (_state.value.type == null && !catalogChecked) {
            catalogChecked = true
            val found = try {
                api.agentSessionConfig().type(_state.value.session.workloadType)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                null
            }
            _state.update { it.copy(type = found) }
        }
        val now = clock()
        val returned = lastPollAt?.let { now - it > STATE_RECHECK_AFTER_MILLIS } ?: true
        lastPollAt = now
        if (_state.value.archiveUnconfirmed) {
            recheckUnconfirmedArchive()
            return
        }
        if (returned || isArchivedStateStale(now)) refreshState()
        val current = _state.value
        if (current.session.state == AgentSessionState.SNAPSHOT || current.isBusy || current.deleted) return
        readOutput()
    }

    // Nothing else looks at an archived session: its output is never polled, so
    // a restore made elsewhere would otherwise not show while this stays open.
    private fun isArchivedStateStale(now: Long): Boolean {
        val current = _state.value
        return current.session.state == AgentSessionState.SNAPSHOT && !current.isBusy &&
            (lastStateAt?.let { now - it > STATE_RECHECK_AFTER_MILLIS } ?: true)
    }

    internal suspend fun refreshState(): Boolean {
        lastStateAt = clock()
        try {
            applyState(api.agentSession(_state.value.session.id))
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = AgentSessionError.from(e)) }
            return false
        }
    }

    private fun applyState(session: AgentSession) = _state.update {
        if (session.state == AgentSessionState.SNAPSHOT) {
            it.copy(
                session = session,
                phase = AgentSessionResponsePhase.NONE,
                runningTurn = null,
                archiveUnconfirmed = false,
            )
        } else {
            it.copy(session = session)
        }
    }

    internal suspend fun performRefreshState() {
        if (!_state.value.canRefreshState) return
        _state.update { it.copy(isRefreshingState = true, actionError = null, notice = null) }
        try {
            if (refreshState()) _state.update { it.copy(error = null) }
        } finally {
            _state.update { it.copy(isRefreshingState = false) }
        }
    }

    private suspend fun recheckUnconfirmedArchive() {
        if (!refreshState()) return
        _state.update { it.copy(error = null) }
        if (_state.value.archiveUnconfirmed && clock() - archiveUnconfirmedSince >= ARCHIVE_ROUND_MILLIS) {
            _state.update { it.copy(archiveUnconfirmed = false, notice = "아카이브되지 않았어요. 세션은 그대로 이어져요.") }
        }
    }

    internal suspend fun readOutput() {
        val id = _state.value.session.id
        val requested = _state.value.output.nextOffset
        try {
            var result = api.readAgentSession(id, requested)
            var applied = _state.value.output.merge(result, requested)
            if (applied.outcome == AgentSessionOutput.Outcome.NEEDS_FULL_REREAD) {
                result = api.readAgentSession(id, 0)
                applied = _state.value.output.merge(result, 0)
            }
            val outcome = applied.outcome
            val output = applied.output
            val before = _state.value
            val grew = outcome == AgentSessionOutput.Outcome.GREW && before.hasLoadedOutput
            if (grew) lastOutputAt = clock()
            val refreshText = outcome == AgentSessionOutput.Outcome.GREW || !before.hasLoadedOutput
            _state.update { state ->
                val terminal = state.isTerminal
                val displayText = if (refreshText) {
                    if (terminal) AgentSessionTerminal.clean(output.text) else output.text
                } else {
                    state.displayText
                }
                val transcript = if (refreshText) {
                    if (terminal) AgentSessionTranscript() else AgentSessionTranscript.parse(output.text)
                } else {
                    state.transcript
                }
                val phase = if (terminal) {
                    state.phase
                } else {
                    AgentSessionResponsePhase.fromTurns(transcript, awaitingThrough)
                        ?: state.phase.next(grew, clock() - lastOutputAt)
                }
                val settling = state.isBusy || state.archiveUnconfirmed
                state.copy(
                    session = if (settling) state.session else result.session ?: state.session,
                    runningTurn = result.runningTurn,
                    output = output,
                    displayText = displayText,
                    transcript = transcript,
                    phase = phase,
                    hasLoadedOutput = true,
                    error = null,
                )
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val category = AgentSessionError.from(e)
            _state.update { it.copy(error = category) }
            if (category == AgentSessionError.SNAPSHOTTED || category == AgentSessionError.NOT_FOUND) refreshState()
        }
    }

    internal suspend fun performSend(prompt: String): Boolean {
        if (!_state.value.canSend) return false
        if (AgentSessionPrompt.exceedsLimit(prompt)) {
            _state.update { it.copy(error = AgentSessionError.TOO_LARGE) }
            return false
        }
        _state.update { it.copy(isSending = true) }
        try {
            val terminal = _state.value.isTerminal
            val payload = if (terminal) AgentSessionTerminal.command(prompt) else prompt
            val result = api.writeAgentSession(_state.value.session.id, payload)
            if (!terminal) {
                awaitingThrough = maxOf(awaitingThrough ?: 0, _state.value.transcript.lastSeq ?: 0) + 1
            }
            lastOutputAt = clock()
            _state.update {
                it.copy(
                    session = result.session ?: it.session,
                    phase = if (terminal) it.phase else AgentSessionResponsePhase.QUEUED,
                    error = null,
                )
            }
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = AgentSessionError.from(e)) }
            return false
        } finally {
            _state.update { it.copy(isSending = false) }
        }
    }

    internal suspend fun performRestore() {
        val current = _state.value
        if (current.session.state != AgentSessionState.SNAPSHOT || current.isBusy) return
        _state.update { it.copy(isRestoring = true) }
        try {
            val session = api.restoreAgentSession(current.session.id)
            _state.update { it.copy(session = session, error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = AgentSessionError.from(e)) }
        } finally {
            _state.update { it.copy(isRestoring = false) }
        }
    }

    internal suspend fun performArchive() {
        val current = _state.value
        if (!current.canArchive) return
        _state.update { it.copy(isArchiving = true, actionError = null, notice = null) }
        try {
            val session = api.snapshotAgentSession(current.session.id)
            _state.update {
                it.copy(session = session, phase = AgentSessionResponsePhase.NONE, runningTurn = null, error = null)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            settleFailedArchive(AgentSessionError.forSnapshot(e))
        } finally {
            _state.update { it.copy(isArchiving = false) }
        }
    }

    // The platform carries an archive on after its caller gave up — it waits for
    // the running turn — and reading the output of a session archived meanwhile
    // restores it. So the state is asked for before any read, and an answer that
    // never came keeps the reads paused until the state settles it.
    private suspend fun settleFailedArchive(failure: AgentSessionError) {
        val reached = refreshState()
        if (_state.value.session.state == AgentSessionState.SNAPSHOT) {
            _state.update { it.copy(error = null) }
            return
        }
        val unconfirmed = failure == AgentSessionError.UNREACHABLE
        archiveUnconfirmedSince = clock()
        _state.update {
            it.copy(
                archiveUnconfirmed = unconfirmed,
                actionError = failure.takeUnless { unconfirmed },
                error = it.error.takeIf { unconfirmed && !reached },
            )
        }
    }

    internal suspend fun performRefreshPlugins() {
        if (!_state.value.canRefreshPlugins) return
        _state.update { it.copy(isRefreshingPlugins = true, actionError = null, notice = null) }
        try {
            val result = api.refreshAgentSessionPlugins(_state.value.session.id)
            _state.update { it.copy(notice = result.notice) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(actionError = AgentSessionError.forPluginRefresh(e)) }
        } finally {
            _state.update { it.copy(isRefreshingPlugins = false) }
        }
    }

    internal suspend fun performStop(text: String): Boolean {
        val current = _state.value
        val target = current.stopTarget
        if (target == null || current.isStopping || !AgentSessionStopText.canSend(text)) return false
        _state.update { it.copy(isStopping = true, stopOutcome = null, stopError = null) }
        try {
            val outcome = api.stopAgentSessionTurn(current.session.id, target.turn, text.trim())
            _state.update { if (it.stopTarget == target) it.copy(stopOutcome = outcome) else it }
            return !outcome.isRefused
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { if (it.stopTarget == target) it.copy(stopError = AgentSessionError.from(e)) else it }
            return false
        } finally {
            _state.update { it.copy(isStopping = false) }
        }
    }

    internal suspend fun performDelete() {
        val current = _state.value
        if (current.isBusy) return
        _state.update { it.copy(isDeleting = true) }
        try {
            api.deleteAgentSession(current.session.id)
            _state.update { it.copy(deleted = true) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val category = AgentSessionError.from(e)
            _state.update { if (category == AgentSessionError.NOT_FOUND) it.copy(deleted = true) else it.copy(error = category) }
        } finally {
            _state.update { it.copy(isDeleting = false) }
        }
    }

    companion object {
        const val POLL_INTERVAL_MILLIS = 2_000L
        const val STATE_RECHECK_AFTER_MILLIS = 30_000L

        // session-platform's snapshotRoundTimeout: past it no archive is still running.
        const val ARCHIVE_ROUND_MILLIS = 15 * 60_000L
    }
}
