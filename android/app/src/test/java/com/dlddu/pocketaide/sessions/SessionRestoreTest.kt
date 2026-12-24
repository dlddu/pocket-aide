package com.dlddu.pocketaide.sessions

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.Dispatcher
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
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class SessionRestoreTest {
    private class Answer(val response: MockResponse, val gate: CountDownLatch?)

    private val answers = ConcurrentHashMap<String, ConcurrentLinkedQueue<Answer>>()
    private val server = MockWebServer().apply {
        dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val answer = answers["${request.method} ${request.path}"]?.poll() ?: return MockResponse().setResponseCode(599)
                answer.gate?.await(GATE_SECONDS, TimeUnit.SECONDS)
                return answer.response
            }
        }
    }
    private var clockMillis = 1_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun api() = ApiClient(
        server.url("/").toString(),
        InMemoryTokenStore(TokenBundle("access", "refresh", Long.MAX_VALUE)),
    )

    private fun on(line: String, body: String = "", status: Int = 200, gate: CountDownLatch? = null) {
        answers.getOrPut(line) { ConcurrentLinkedQueue() }.add(Answer(MockResponse().setResponseCode(status).setBody(body), gate))
    }

    private fun next(): String = server.takeRequest(GATE_SECONDS, TimeUnit.SECONDS)!!.let { "${it.method} ${it.path}" }

    private fun json(id: String = "a", state: String) =
        """{"id":"$id","name":"세션 $id","workloadType":"claude-code","state":"$state","createdAt":"2026-12-19T00:00:00Z","lastAccess":"2026-12-24T00:00:00Z"}"""

    private fun read(payload: String, next: Long, state: String = "active") =
        """{"session":${json(state = state)},"payload":"$payload","nextOffset":$next}"""

    private fun detail(id: String = "a", state: String = "snapshot"): SessionDetailViewModel {
        val session = ApiClient.json.decodeFromString(AgentSession.serializer(), json(id, state))
        return SessionDetailViewModel(session, AgentSessionWorkloadType(type = "claude-code"), api(), clock = { clockMillis })
    }

    private suspend fun SessionDetailViewModel.tickAfter(millis: Long) {
        clockMillis += millis
        tick()
    }

    private fun assertRestored(vm: SessionDetailViewModel) {
        val state = vm.state.value
        assertEquals(AgentSessionState.ACTIVE, state.session.state)
        assertFalse(state.isRestoring)
        assertNull(state.error)
        assertTrue(state.canSend)
        assertEquals("이전 출력", state.displayText)
    }

    private fun restoreAnsweredWith(status: Int) = runTest {
        val vm = detail()
        on(GET, json(state = "snapshot"))
        vm.tick()
        on(SWITCH, status = status)

        vm.performRestore()

        assertTrue("the restore goes on at the platform", vm.state.value.isRestoring)
        assertNull(vm.state.value.error)

        on(GET, json(state = "snapshot"))
        vm.tickAfter(POLL)
        assertTrue(vm.state.value.isRestoring)

        on(GET, json(state = "active"))
        on(READ, read("이전 출력", 13))
        vm.tickAfter(POLL)
        assertRestored(vm)
    }

    @Test
    fun aRestoreAlreadyRunningIsFollowedToItsEnd() = restoreAnsweredWith(409)

    @Test
    fun aRestoreWhoseAnswerTheProxyGaveUpOnIsFollowedToItsEnd() = restoreAnsweredWith(502)

    @Test
    fun anArchivedSessionLeftOpenNoticesARestoreMadeElsewhere() = runTest {
        val vm = detail()
        on(GET, json(state = "snapshot"))
        vm.tick()
        repeat(15) { vm.tickAfter(POLL) }
        assertEquals("an archived session is asked about sparingly", 1, server.requestCount)

        on(GET, json(state = "active"))
        on(READ, read("이전 출력", 13))
        vm.tickAfter(POLL)

        assertRestored(vm)
    }

    @Test
    fun aStateAskedForBeforeTheRestoreDoesNotUndoIt() = runTest {
        val vm = detail()
        val gate = CountDownLatch(1)
        on(GET, json(state = "snapshot"), gate = gate)
        val older = launch { vm.refreshState() }
        runCurrent()
        assertEquals(GET, next())
        on(SWITCH, json(state = "active"))

        vm.performRestore()
        gate.countDown()
        older.join()

        assertEquals(AgentSessionState.ACTIVE, vm.state.value.session.state)
    }

    @Test
    fun overlappingReadsDoNotRepeatTheOutput() = runTest {
        val vm = detail(state = "active")
        on(READ, read("하나", 6))
        vm.readOutput()
        next()
        val gate = CountDownLatch(1)
        on(READ, read("둘", 9), gate = gate)
        val older = launch { vm.readOutput() }
        runCurrent()
        next()
        on(READ, read("둘", 9))
        vm.readOutput()
        gate.countDown()
        older.join()

        assertEquals("하나둘", vm.state.value.displayText)
    }

    @Test
    fun aListAskedForAgainWhileLoadingEndsOnTheLaterAnswer() = runTest {
        val vm = SessionsViewModel(api())
        on(CONFIG, """{"workloadTypes":[{"type":"claude-code","label":"Claude Code"}]}""")
        val gate = CountDownLatch(1)
        on(LIST, """{"sessions":[${json(state = "snapshot")}]}""", gate = gate)
        on(LIST, """{"sessions":[${json(state = "active")}]}""")
        val older = launch { vm.reload() }
        runCurrent()
        assertEquals(CONFIG, next())
        while (server.requestCount < 2) {
            runCurrent()
            Thread.sleep(1)
        }

        vm.reload()
        gate.countDown()
        older.join()

        assertEquals(listOf(AgentSessionState.ACTIVE), vm.state.value.sessions.map { it.state })
        assertFalse(vm.state.value.isLoading)
    }

    private companion object {
        const val GET = "GET /api/sessions/a"
        const val SWITCH = "POST /api/sessions/a/switch"
        const val READ = "POST /api/sessions/a/read"
        const val LIST = "GET /api/sessions"
        const val CONFIG = "GET /api/sessions/config"
        const val POLL = SessionDetailViewModel.POLL_INTERVAL_MILLIS
        const val GATE_SECONDS = 10L
    }
}
