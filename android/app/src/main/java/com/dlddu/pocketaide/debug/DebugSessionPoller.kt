package com.dlddu.pocketaide.debug

import com.dlddu.pocketaide.api.ApiClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlin.coroutines.coroutineContext
import kotlinx.coroutines.isActive

/**
 * Finds the debug sessions an agent opens, and answers them.
 *
 * The agent cannot reach this phone, so nothing here is pushed: the app asks,
 * on its own schedule, whether there is a session to collect for. Which is also
 * what makes the poll safe to run — a session nobody opened costs one small
 * request, and an agent that opens one cannot make the phone do anything the
 * app was not already willing to do.
 *
 * The rhythm has two speeds for one reason. Finding a session has to be
 * reasonably prompt or the person has put the phone down before debugging mode
 * comes on, so the poll runs at [idleMillis]. Collecting again has to be slow
 * or a fifteen-minute session becomes a log of the same dozen readings, so a
 * session already answered is re-read only every [recollectMillis]. The agent
 * therefore gets a first pass within a poll of asking and a fresh pass every
 * minute after, which is what a trial actually needs.
 *
 * A failed poll is swallowed: the app being unable to reach the backend is not
 * a thing to show the person, and the next tick will try again. It is, though,
 * worth the agent knowing, which is why reachability is measured here and
 * written into the session as an observation rather than only logged.
 */
class DebugSessionPoller(
    private val api: ApiClient,
    private val probes: DebugProbes = NoDebugProbes,
    private val clock: () -> Long = System::currentTimeMillis,
    private val idleMillis: Long = IDLE_POLL_MILLIS,
    private val recollectMillis: Long = RECOLLECT_MILLIS,
) {
    private val _active = MutableStateFlow<DebugSessionView?>(null)

    /**
     * The session debugging mode is on for, or null. The app shows this so the
     * person holding the phone can see that it is answering an agent — they are
     * the one being debugged, and a mode they cannot see is not one they agreed
     * to.
     */
    val active: StateFlow<DebugSessionView?> = _active.asStateFlow()

    private var collectedFor: String? = null
    private var collectedAt: Long = 0

    /** Polls while the app is on screen. Cancelling this stops the polling. */
    suspend fun pollWhileVisible() {
        while (coroutineContext.isActive) {
            tick()
            delay(idleMillis)
        }
    }

    /**
     * One pass: ask, turn debugging mode on if this is a session not yet
     * answered, and write a pass of observations.
     *
     * Activating is its own call before collecting, so an agent watching a
     * session sees debugging start even if the collecting pass is still in the
     * air — the two fail separately and are worth reading separately.
     */
    internal suspend fun tick() {
        val started = clock()
        val session = try {
            api.activeDebugSession()
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Unreachable backend. Nothing to tell the person, and the session
            // this would have been written into is on the other side of it.
            return
        }
        if (session == null || !session.isLive()) {
            _active.value = null
            collectedFor = null
            return
        }
        val reach = DebugReachability(reachable = true, latencyMillis = clock() - started)
        val fresh = session.id != collectedFor
        if (!fresh && clock() - collectedAt < recollectMillis) {
            _active.value = session
            return
        }
        try {
            if (fresh) api.activateDebugSession(session.id)
            val observations = probes.observe(session.aspects.toSet(), reach)
            if (observations.isNotEmpty()) api.postDebugObservations(session.id, observations)
            collectedFor = session.id
            collectedAt = clock()
            _active.value = session
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // An expired or vanished session, or a write that did not land. The
            // next tick re-reads it: a session that is gone stops being
            // returned, and one that is still there is collected for again.
            collectedFor = null
        }
    }

    companion object {
        // Long enough that a phone with nothing to debug is not paying for it,
        // short enough that a person who opens the app on being asked to is in
        // debugging mode before they put it down again.
        const val IDLE_POLL_MILLIS = 20_000L

        // One fresh pass a minute. A fifteen-minute session is then fifteen
        // passes — a readable trial rather than a log.
        const val RECOLLECT_MILLIS = 60_000L
    }
}
