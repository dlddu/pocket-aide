package com.dlddu.pocketaide.debug

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.CopyOnWriteArrayList

/**
 * The app's half of the loop, against a backend that answers like the real one.
 *
 * What each test is really asking is whether the phone does the right amount:
 * nothing when no agent asked, one pass when one did, and not a log of the same
 * readings for as long as the session lives.
 */
class DebugSessionPollerTest {
    private val server = MockWebServer()
    private val now = 1_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private var clock = now

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { clock })
    }

    /** Answers the poll with [session] and records what the app asked for. */
    private fun serve(session: String?, paths: MutableList<String>) {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val path = request.path.orEmpty()
                paths += "${request.method} $path"
                return when {
                    path == "/api/debug-sessions/active" -> MockResponse()
                        .setBody("""{"session":${session ?: "null"}}""")
                    path.endsWith("/activate") -> MockResponse()
                        .setBody("""{"id":"abc","status":"active","requester":"agent","aspects":["app_build"]}""")
                    path.endsWith("/observations") -> MockResponse()
                        .setBody("""{"kept":2,"dropped":0,"status":"active"}""")
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }
    }

    private fun pending(id: String = "abc", aspects: String = """["app_build"]""") =
        """{"id":"$id","status":"pending","requester":"Claude Code","aspects":$aspects}"""

    /** Probes that answer with a fixed pass, so the test is about the loop. */
    private class FakeProbes : DebugProbes {
        val asked = CopyOnWriteArrayList<Set<String>>()
        val reaches = CopyOnWriteArrayList<DebugReachability>()
        override fun observe(aspects: Set<String>, reach: DebugReachability): List<DebugObservation> {
            asked += aspects
            reaches += reach
            return listOf(
                DebugObservation(at = 1, item = "platform", value = "android"),
                DebugObservation(at = 1, item = "app_version", value = "1.0"),
            )
        }
    }

    // The whole app-side pass, in the order it happens: the app asks, finds a
    // session nobody told it about, says debugging mode is on, and writes what
    // it saw into that id. Debugging mode becomes visible to the person only
    // once there is really a session to be in it for.
    @Test
    fun `finds a session on its own poll and answers it`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(pending(), paths)
        val probes = FakeProbes()
        val poller = DebugSessionPoller(api(), probes, clock = { clock })

        assertNull("nothing is on before a poll", poller.active.value)
        poller.tick()

        assertEquals(
            listOf(
                "GET /api/debug-sessions/active",
                "POST /api/debug-sessions/abc/activate",
                "POST /api/debug-sessions/abc/observations",
            ),
            paths.toList(),
        )
        assertEquals(setOf("app_build"), probes.asked.single())
        assertTrue("the poll that found it is the reachability measurement", probes.reaches.single().reachable)
        assertEquals("Claude Code", poller.active.value?.requester)
    }

    // A phone nobody is debugging costs one small request and nothing else — no
    // activate, no write, and no banner on a screen the person is using.
    @Test
    fun `asks and stops when no agent opened anything`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(null, paths)
        val probes = FakeProbes()
        val poller = DebugSessionPoller(api(), probes, clock = { clock })

        poller.tick()

        assertEquals(listOf("GET /api/debug-sessions/active"), paths.toList())
        assertTrue("nothing was probed", probes.asked.isEmpty())
        assertNull(poller.active.value)
    }

    // The second pass is the one that would turn a fifteen-minute session into
    // a log of the same dozen readings, so it waits.
    @Test
    fun `collects again only after the re-collect wait`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(pending(), paths)
        val probes = FakeProbes()
        val poller = DebugSessionPoller(api(), probes, clock = { clock }, recollectMillis = 60_000)

        poller.tick()
        clock += 30_000
        poller.tick()
        assertEquals("one write so far", 1, paths.count { it.endsWith("/observations") })
        assertEquals("and debugging mode stayed on", "Claude Code", poller.active.value?.requester)

        clock += 31_000
        poller.tick()
        assertEquals("a fresh pass once the wait is up", 2, paths.count { it.endsWith("/observations") })
        assertEquals("activated once, not again", 1, paths.count { it.endsWith("/activate") })
    }

    // An expired session stops the collecting and takes the banner down: the
    // ttl is what bounds how long the phone answers without the agent asking
    // again.
    @Test
    fun `turns debugging mode off when the session expires`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(pending(), paths)
        val poller = DebugSessionPoller(api(), FakeProbes(), clock = { clock })
        poller.tick()
        assertNotNull(poller.active.value)

        serve("""{"id":"abc","status":"expired","requester":"Claude Code","aspects":["app_build"]}""", paths)
        poller.tick()

        assertNull("debugging mode is off", poller.active.value)
        assertEquals("and nothing more was written", 1, paths.count { it.endsWith("/observations") })
    }

    // An unreachable backend is not the person's problem and not a state to
    // show them. The next tick tries again.
    @Test
    fun `a failed poll changes nothing`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(pending(), paths)
        val poller = DebugSessionPoller(api(), FakeProbes(), clock = { clock })
        poller.tick()

        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest) = MockResponse().setResponseCode(503)
        }
        poller.tick()

        assertEquals("the session the app knew about is still the one", "abc", poller.active.value?.id)
    }

    // Asking for one aspect gets one aspect probed — an agent that knows what
    // it is chasing does not make the phone read everything.
    @Test
    fun `probes only the aspects the agent asked for`() = runTest {
        val paths = CopyOnWriteArrayList<String>()
        serve(pending(aspects = """["display","connectivity"]"""), paths)
        val probes = FakeProbes()

        DebugSessionPoller(api(), probes, clock = { clock }).tick()

        assertEquals(setOf("display", "connectivity"), probes.asked.single())
    }
}

/**
 * A reading the backend would refuse whole is worth keeping as something — a
 * dropped model name reads as "this phone did not answer", which is a different
 * and wrong story from "its name has a comma in it".
 */
class DebugProbeValueTest {
    @Test
    fun `keeps what the backend accepts and replaces the rest`() {
        assertEquals("Pixel 8 Pro", sanitize("Pixel 8 Pro"))
        assertEquals("SM-G991N", sanitize("SM-G991N"))
        assertEquals("Redmi-Note-11", sanitize("Redmi,Note(11"))
        assertEquals("galaxy", sanitize("갤럭시 galaxy"))
    }

    @Test
    fun `never offers more than the backend will hold`() {
        assertTrue(sanitize("x".repeat(200)).length <= 64)
    }
}
