package com.dlddu.pocketaide.sessions

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.IOException

class SessionControlsTest {
    private val server = MockWebServer()
    private var clockMillis = 1_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun sessionJson(state: String = "active", type: String = "codex-task", supports: String = CODEX) =
        """{"id":"a","name":"세션","workloadType":"$type","state":"$state","supports":$supports}"""

    private fun detail(state: String = "active", type: String = "codex-task", supports: String = CODEX): SessionDetailViewModel {
        val store = InMemoryTokenStore(TokenBundle("access", null, Long.MAX_VALUE))
        val session = ApiClient.json.decodeFromString(AgentSession.serializer(), sessionJson(state, type, supports))
        return SessionDetailViewModel(
            session,
            AgentSessionWorkloadType(type = type),
            ApiClient(server.url("/").toString(), store),
            clock = { clockMillis },
        )
    }

    private fun reply(body: String, status: Int = 200) = server.enqueue(MockResponse().setResponseCode(status).setBody(body))

    private fun readJson(running: Int? = null, ended: Boolean = false, state: String = "active"): String {
        val s = "\\u001e"
        val seq = running ?: 7
        val turn = when {
            running != null -> "${s}session-platform input seq=$seq\\n로그를 고쳐줘\\n${s}session-platform output seq=$seq\\n"
            ended -> "${s}session-platform input seq=7\\n로그를 고쳐줘\\n${s}session-platform output seq=7\\n${s}session-platform end seq=7 status=ok\\n"
            else -> ""
        }
        val named = running?.let { ""","runningTurn":{"ticket":"run1-$it","seq":$it}""" }.orEmpty()
        return """{"session":${sessionJson(state)},"payload":"$turn","nextOffset":${turn.length}$named}"""
    }

    private fun next(): RecordedRequest = server.takeRequest()

    private fun RecordedRequest.line() = "$method $path"

    @Test
    fun archiveDisabledKeepsTheReasonAcrossPollsAndRechecksTheState() = runTest {
        val vm = detail()
        reply("""{"error":"feature disabled on the session platform"}""", 503)
        reply(sessionJson())

        vm.performArchive()

        assertEquals("POST /api/sessions/a/snapshot", next().line())
        assertEquals("GET /api/sessions/a", next().line())
        assertEquals(AgentSessionError.DISABLED, vm.state.value.actionError)
        assertFalse(vm.state.value.archiveUnconfirmed)
        assertFalse(vm.state.value.isArchiving)

        reply(readJson())
        vm.readOutput()
        assertEquals(AgentSessionError.DISABLED, vm.state.value.actionError)
        vm.dismissMessages()
        assertNull(vm.state.value.actionError)
    }

    @Test
    fun archiveWhoseAnswerWasLostIsNotUndoneByTheNextPoll() = runTest {
        val vm = detail()
        reply("""{"error":"session platform unreachable"}""", 502)
        reply(sessionJson())
        vm.performArchive()
        assertTrue(vm.state.value.archiveUnconfirmed)
        assertFalse(vm.state.value.canSend)
        next()
        next()

        reply(sessionJson())
        clockMillis += 2_000
        vm.tick()
        assertEquals("GET /api/sessions/a", next().line())

        reply(sessionJson(state = "snapshot"))
        clockMillis += 2_000
        vm.tick()
        assertEquals("GET /api/sessions/a", next().line())
        assertEquals(AgentSessionState.SNAPSHOT, vm.state.value.session.state)
        assertFalse(vm.state.value.archiveUnconfirmed)

        clockMillis += 2_000
        vm.tick()
        assertEquals("no read may follow: it would restore the session", 4, server.requestCount)
    }

    @Test
    fun archiveThatFinishedBeforeItsFailureWasSeenShowsAsArchived() = runTest {
        val vm = detail()
        reply("", 504)
        reply(sessionJson(state = "snapshot"))

        vm.performArchive()

        assertEquals(AgentSessionState.SNAPSHOT, vm.state.value.session.state)
        assertFalse(vm.state.value.archiveUnconfirmed)
        assertNull(vm.state.value.actionError)
        assertNull(vm.state.value.error)
    }

    @Test
    fun unconfirmedArchiveStaysPausedWhileTheStateCannotBeRead() = runTest {
        val vm = detail()
        reply("", 502)
        reply("", 502)
        vm.performArchive()
        reply("", 502)
        clockMillis += ARCHIVE_ROUND
        vm.tick()

        assertTrue(vm.state.value.archiveUnconfirmed)
        assertEquals(AgentSessionError.UNREACHABLE, vm.state.value.error)
        next()
        assertEquals(listOf("GET /api/sessions/a", "GET /api/sessions/a"), List(2) { next().line() })
    }

    @Test
    fun unconfirmedArchiveEndsByThePlatformsOwnLimitOrByHand() = runTest {
        val vm = detail()
        reply("", 502)
        reply(sessionJson())
        vm.performArchive()
        reply(sessionJson())
        clockMillis += ARCHIVE_ROUND
        vm.tick()
        assertFalse(vm.state.value.archiveUnconfirmed)
        assertEquals("아카이브되지 않았어요. 세션은 그대로 이어져요.", vm.state.value.notice)

        reply("", 502)
        reply(sessionJson())
        vm.performArchive()
        assertTrue(vm.state.value.archiveUnconfirmed)
        vm.resumeAfterArchive()
        repeat(5) { next() }
        reply(readJson())
        vm.tick()
        assertEquals("POST /api/sessions/a/read", next().line())
    }

    @Test
    fun refreshingTheStateNeverReadsOrRestores() = runTest {
        for (state in listOf("active", "idle", "snapshot")) {
            val vm = detail(state = state)
            reply(sessionJson(state = state))
            vm.performRefreshState()
            assertEquals("GET /api/sessions/a", next().line())
            assertEquals(state, vm.state.value.session.state.wire)
            assertFalse(vm.state.value.isRefreshingState)
        }
        assertEquals(3, server.requestCount)
    }

    @Test
    fun anArchivedSessionLeftOpenNoticesARestoreMadeElsewhere() = runTest {
        val vm = detail(state = "snapshot")
        reply(sessionJson(state = "snapshot"))
        vm.tick()
        repeat(15) {
            clockMillis += 2_000
            vm.tick()
        }
        assertEquals(1, server.requestCount)

        reply(sessionJson(state = "active"))
        reply(readJson())
        clockMillis += 2_000
        vm.tick()

        assertEquals(AgentSessionState.ACTIVE, vm.state.value.session.state)
        assertEquals(
            listOf("GET /api/sessions/a", "GET /api/sessions/a", "POST /api/sessions/a/read"),
            List(3) { next().line() },
        )
    }

    @Test
    fun pluginsRefreshBetweenTurnsOnly() = runTest {
        val vm = detail()
        assertFalse("nothing is known about the turns yet", vm.state.value.canRefreshPlugins)
        reply(readJson(running = 7))
        vm.readOutput()
        assertFalse(vm.state.value.canRefreshPlugins)
        vm.performRefreshPlugins()
        assertEquals(1, server.requestCount)
        next()

        reply(readJson(ended = true))
        vm.readOutput()
        next()
        assertTrue(vm.state.value.canRefreshPlugins)
        reply("""{"state":"ready","added":["a"],"updated":[],"removed":["b","c"]}""")
        vm.performRefreshPlugins()

        assertEquals("POST /api/sessions/a/refresh-plugins", next().line())
        assertEquals("스킬을 새로 받았어요 — 추가 1 · 수정 0 · 삭제 2. 다음 턴부터 반영돼요.", vm.state.value.notice)
        assertFalse(vm.state.value.isRefreshingPlugins)
    }

    @Test
    fun pluginRefreshRefusalsAreToldApart() {
        fun of(status: Int, body: String) = AgentSessionError.forPluginRefresh(ApiException.BadStatus(status, body))
        assertEquals(AgentSessionError.TURN_RUNNING, of(409, """{"code":"session_turn_running"}"""))
        assertEquals(AgentSessionError.REFRESH_FAILED, of(502, """{"code":"plugin_refresh_failed"}"""))
        assertEquals(AgentSessionError.UNREACHABLE, of(502, """{"error":"session platform unreachable"}"""))
        assertEquals(AgentSessionError.UNSUPPORTED, of(501, """{"code":"session_action_unsupported"}"""))
        assertEquals(AgentSessionError.SNAPSHOTTED, of(422, ""))
        assertEquals(AgentSessionError.UNREACHABLE, AgentSessionError.forPluginRefresh(ApiException.Transport(IOException("x"))))
    }

    @Test
    fun aStopNamesTheTurnThatWasChosenEvenAfterAnotherStarts() = runTest {
        val vm = detail()
        reply(readJson(running = 7))
        vm.readOutput()
        next()
        vm.openStop()
        assertEquals("로그를 고쳐줘", vm.state.value.stopTarget?.request)
        assertTrue(vm.state.value.isStopTargetRunning)

        reply(readJson(running = 8))
        vm.readOutput()
        next()
        assertFalse(vm.state.value.isStopTargetRunning)

        reply("""{"delivery":"refused","turnState":"done","endStatus":"ok"}""", 409)
        assertFalse(vm.performStop(" 그만해 주세요 "))

        val sent = next()
        assertEquals("POST /api/sessions/a/stop", sent.line())
        assertEquals("""{"ticket":"run1-7","seq":7,"text":"그만해 주세요"}""", sent.body.readUtf8())
        assertEquals("이 턴은 이미 끝나서 전하지 않았어요.", vm.state.value.stopOutcome?.message)
    }

    @Test
    fun aDeliveredStopDoesNotClaimTheTurnEnded() = runTest {
        val vm = detail()
        reply(readJson(running = 7))
        vm.readOutput()
        vm.openStop()
        reply("""{"delivery":"delivered","turnState":"running"}""")

        assertTrue(vm.performStop("그만"))

        assertEquals("이 턴에 전했어요. 실제로 멈추는지는 그 턴이 정해요.", vm.state.value.stopOutcome?.message)
        assertTrue(vm.state.value.isStopTargetRunning)
    }

    @Test
    fun aStopThatCouldNotBeAnsweredIsAnErrorNotARefusal() = runTest {
        val vm = detail()
        reply(readJson(running = 7))
        vm.readOutput()
        vm.openStop()
        assertFalse(vm.performStop("  "))
        assertFalse(vm.performStop("가".repeat(AgentSessionStopText.MAX_LENGTH + 1)))
        assertEquals(1, server.requestCount)
        reply("""{"error":"session is busy"}""", 409)

        assertFalse(vm.performStop("그만"))

        assertNull(vm.state.value.stopOutcome)
        assertEquals(AgentSessionError.BUSY, vm.state.value.stopError)
        vm.closeStop()
        assertNull(vm.state.value.stopError)
    }

    @Test
    fun unsupportedAndArchivedSessionsOfferNeitherControl() = runTest {
        val claude = detail(type = "claude-code", supports = "[]")
        reply(readJson(running = 7).replace(CODEX, "[]"))
        claude.readOutput()
        claude.openStop()
        assertNull(claude.state.value.stopTarget)
        claude.performRefreshPlugins()
        assertEquals(1, server.requestCount)

        val archived = detail(state = "snapshot")
        assertFalse(archived.state.value.canRefreshPlugins)
        assertFalse(archived.state.value.canStopTurn)
        assertFalse(archived.state.value.canArchive)

        val older = """{"id":"a","name":"n","workloadType":"codex-task","state":"active"}"""
        val fromOldServer = ApiClient.json.decodeFromString(AgentSession.serializer(), older)
        assertFalse(fromOldServer.refreshesPlugins || fromOldServer.stopsTurns)
    }

    private companion object {
        const val CODEX = """["refresh-plugins","stop-turn"]"""
        const val ARCHIVE_ROUND = SessionDetailViewModel.ARCHIVE_ROUND_MILLIS
    }
}
