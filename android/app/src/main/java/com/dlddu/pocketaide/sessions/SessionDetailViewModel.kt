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
    val deleted: Boolean = false,
    val error: AgentSessionError? = null,
    val restoreError: AgentSessionError? = null,
) {
    val isTerminal: Boolean get() = type?.input == AgentSessionInput.TERMINAL
    val isBusy: Boolean get() = isRestoring || isArchiving || isDeleting
    val canSend: Boolean get() = session.state != AgentSessionState.SNAPSHOT && !isSending && !isBusy
    val canArchive: Boolean get() = session.state != AgentSessionState.SNAPSHOT && !isBusy
}

class SessionDetailViewModel(
    session: AgentSession,
    type: AgentSessionWorkloadType?,
    private val api: ApiClient,
    private val clock: () -> Long = System::currentTimeMillis,
    private val onObserved: (AgentSession) -> Unit = {},
) : ViewModel() {
    private val _state = MutableStateFlow(SessionDetailUiState(session = session, type = type))
    val state: StateFlow<SessionDetailUiState> = _state.asStateFlow()

    private var lastOutputAt = clock()
    private var lastPollAt: Long? = null
    private var lastStateAt: Long? = null
    private var requestsIssued = 0L
    private var newestObserved = 0L
    private var restoreAttempt = 0
    private var restoreStartedAt = 0L
    private var catalogChecked = false
    private var awaitingThrough: Int? = null

    suspend fun pollWhileVisible() {
        lastPollAt = null
        while (coroutineContext.isActive) {
            tick()
            delay(POLL_INTERVAL_MILLIS)
        }
    }

    fun retry() {
        lastPollAt = null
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
        if (returned || isArchivedStateStale(now)) refreshState()
        giveUpOverdueRestore()
        val current = _state.value
        if (current.session.state == AgentSessionState.SNAPSHOT || current.isBusy || current.deleted) return
        readOutput()
    }

    // An archived session's output is never read, because the platform restores
    // a session to read it. So only this notices that a restore has finished.
    private fun isArchivedStateStale(now: Long): Boolean {
        val current = _state.value
        if (current.session.state != AgentSessionState.SNAPSHOT || current.isArchiving || current.isDeleting) return false
        return current.isRestoring || (lastStateAt?.let { now - it > STATE_RECHECK_AFTER_MILLIS } ?: true)
    }

    internal suspend fun refreshState() {
        lastStateAt = clock()
        val request = ++requestsIssued
        try {
            val session = api.agentSession(_state.value.session.id)
            if (observe(request, session)) _state.update { it.copy(error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (request < newestObserved) return
            val category = AgentSessionError.from(e)
            _state.update {
                it.copy(error = category, isRestoring = it.isRestoring && category != AgentSessionError.NOT_FOUND)
            }
        }
    }

    /** Takes what [request] saw of the session, unless a request made after it has already told. */
    private fun observe(request: Long, session: AgentSession): Boolean {
        if (request < newestObserved || session.id != _state.value.session.id) return false
        newestObserved = request
        _state.update {
            if (session.state == AgentSessionState.SNAPSHOT) {
                it.copy(session = session, phase = AgentSessionResponsePhase.NONE)
            } else {
                it.copy(session = session, isRestoring = false, restoreError = null)
            }
        }
        onObserved(session)
        return true
    }

    /** Takes the outcome of an action. Whatever is still on its way was asked before the action ended. */
    private fun conclude(session: AgentSession) = observe(++requestsIssued, session)

    internal suspend fun readOutput() {
        val id = _state.value.session.id
        val requested = _state.value.output.nextOffset
        val request = ++requestsIssued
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
            if (before.output.nextOffset != requested) return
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
                val phase = if (terminal || state.session.state == AgentSessionState.SNAPSHOT) {
                    state.phase
                } else {
                    AgentSessionResponsePhase.fromTurns(transcript, awaitingThrough)
                        ?: state.phase.next(grew, clock() - lastOutputAt)
                }
                state.copy(
                    output = output,
                    displayText = displayText,
                    transcript = transcript,
                    phase = phase,
                    hasLoadedOutput = true,
                    error = null,
                )
            }
            result.session?.let { observe(request, it) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (request < newestObserved) return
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
        val request = ++requestsIssued
        try {
            val terminal = _state.value.isTerminal
            val payload = if (terminal) AgentSessionTerminal.command(prompt) else prompt
            val result = api.writeAgentSession(_state.value.session.id, payload)
            if (!terminal) {
                awaitingThrough = maxOf(awaitingThrough ?: 0, _state.value.transcript.lastSeq ?: 0) + 1
            }
            lastOutputAt = clock()
            result.session?.let { observe(request, it) }
            _state.update {
                it.copy(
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
        val attempt = ++restoreAttempt
        restoreStartedAt = clock()
        _state.update { it.copy(isRestoring = true, restoreError = null, error = null) }
        try {
            val session = api.restoreAgentSession(current.session.id)
            if (isFollowing(attempt)) conclude(session)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (isFollowing(attempt) && !AgentSessionError.leavesRestoreRunning(e)) {
                endRestore(AgentSessionError.forRestore(e))
            }
        }
    }

    private fun isFollowing(attempt: Int): Boolean = attempt == restoreAttempt && _state.value.isRestoring

    private fun endRestore(error: AgentSessionError) = _state.update { it.copy(isRestoring = false, restoreError = error) }

    private fun giveUpOverdueRestore() {
        if (_state.value.isRestoring && clock() - restoreStartedAt >= RESTORE_FOLLOW_MILLIS) {
            endRestore(AgentSessionError.RESTORE_UNCONFIRMED)
        }
    }

    internal suspend fun performArchive() {
        val current = _state.value
        if (!current.canArchive) return
        _state.update { it.copy(isArchiving = true) }
        try {
            val session = api.snapshotAgentSession(current.session.id)
            conclude(session)
            _state.update { it.copy(error = null) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(error = AgentSessionError.forSnapshot(e)) }
        } finally {
            _state.update { it.copy(isArchiving = false) }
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
        const val RESTORE_FOLLOW_MILLIS = 3 * 60_000L
    }
}
