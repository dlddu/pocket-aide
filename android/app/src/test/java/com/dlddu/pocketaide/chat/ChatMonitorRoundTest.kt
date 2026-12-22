package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// The monitor's regular round and its switch (platform AC-P5), read through the
// real client against the real wire shape.
//
// Every test here is about one property: what the row says is what the server
// answered. So none of them assert on a value the app kept — the on/off cases
// read the row from a body, and the switch cases read it from the answer the
// server gave the switch.
class ChatMonitorRoundTest {
    private val server = MockWebServer()
    private val now = 1_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { now })
    }

    private fun reply(body: String, status: Int = 200) {
        server.enqueue(MockResponse().setResponseCode(status).setBody(body))
    }

    private fun paired(round: String) = """
        {"session_id":"cx1","paired":true,
         "lane":{"observed":true,"run":"e1","working":false,"finished":3},
         "activity":{"this_run_only":true,"observed":true,"kept":0,"turns":[]},
         "round":$round}
    """.trimIndent()

    @Test
    fun `an on round says how often and when next`() = runTest {
        reply(
            paired(
                """{"observed":true,"enabled":true,"interval":"PT30M",
                    "next_run_at":"2026-12-17T03:00:00Z","runs":4}""",
            ),
        )

        val view = api().chatMonitor()
        val state = view.roundState()

        assertTrue("round state = $state", state is ChatMonitorRoundState.On)
        val on = state as ChatMonitorRoundState.On
        assertEquals("PT30M", on.interval)
        assertEquals(4, on.runs)
        assertTrue(monitorRoundText(state).contains("켜짐"))
        assertTrue(monitorRoundText(state).contains("30분마다"))
    }

    @Test
    fun `an off round says off and names no interval`() = runTest {
        reply(paired("""{"observed":true,"enabled":false}"""))

        val state = api().chatMonitor().roundState()

        assertEquals(ChatMonitorRoundState.Off, state)
        val text = monitorRoundText(state)
        assertTrue(text, text.contains("꺼짐"))
        // A remembered period beside an off switch reads as a paused round.
        assertFalse(text, text.contains("마다"))
    }

    // The one reading this whole shape exists to prevent: a round nobody could
    // ask about must never read as a round that is off, because "off" is what a
    // person acts on by pressing 켜기.
    @Test
    fun `an unobserved round is not an off round`() = runTest {
        reply(
            paired(
                """{"observed":false,"unobserved":"채팅 세션이 깨어 있지 않아 정기 확인을 읽지 못했어요."}""",
            ),
        )

        val state = api().chatMonitor().roundState()

        assertTrue("round state = $state", state is ChatMonitorRoundState.Unobserved)
        val text = monitorRoundText(state)
        assertFalse(text, text.contains("꺼짐"))
        assertTrue(text, text.contains("깨어 있지 않아"))
    }

    // A body with no round half at all — an older backend — is unobserved for
    // the same reason, not off.
    @Test
    fun `a body without a round half is unobserved`() = runTest {
        reply(
            """
            {"session_id":"cx1","paired":true,
             "lane":{"observed":true,"run":"e1","working":false,"finished":3},
             "activity":{"this_run_only":true,"observed":true,"kept":0,"turns":[]}}
            """.trimIndent(),
        )

        val state = api().chatMonitor().roundState()

        assertTrue("round state = $state", state is ChatMonitorRoundState.Unobserved)
    }

    @Test
    fun `a session with no separate monitor has no round to switch`() = runTest {
        reply("""{"session_id":"cx1","paired":false}""")

        val state = api().chatMonitor().roundState()

        assertEquals(ChatMonitorRoundState.NotPaired, state)
    }

    // The switch states what it wants and reads the answer back, so the row
    // after a press is the server's state rather than a flip of the row before.
    @Test
    fun `turning the round on sends the wanted state and shows what came back`() = runTest {
        reply(
            paired(
                """{"observed":true,"enabled":true,"interval":"PT30M",
                    "next_run_at":"2026-12-17T03:00:00Z"}""",
            ),
        )

        val view = api().setChatMonitorRound(enabled = true)

        val request = server.takeRequest()
        assertEquals("PUT", request.method)
        assertEquals("/api/chat/monitor/round", request.path)
        val body = request.body.readUtf8()
        assertTrue(body, body.contains("\"enabled\":true"))
        assertTrue("round state = ${view.roundState()}", view.roundState() is ChatMonitorRoundState.On)
    }

    @Test
    fun `turning the round off sends the wanted state and shows off`() = runTest {
        reply(paired("""{"observed":true,"enabled":false}"""))

        val view = api().setChatMonitorRound(enabled = false)

        val body = server.takeRequest().body.readUtf8()
        assertTrue(body, body.contains("\"enabled\":false"))
        assertEquals(ChatMonitorRoundState.Off, view.roundState())
    }

    // The switch names the state it wants, so the same press repeated is the
    // same request — never a toggle.
    @Test
    fun `pressing on twice asks for on twice`() = runTest {
        val on = paired("""{"observed":true,"enabled":true,"interval":"PT30M"}""")
        reply(on)
        reply(on)

        api().setChatMonitorRound(enabled = true)
        api().setChatMonitorRound(enabled = true)

        assertTrue(server.takeRequest().body.readUtf8().contains("\"enabled\":true"))
        assertTrue(server.takeRequest().body.readUtf8().contains("\"enabled\":true"))
    }

    @Test
    fun `the switch tells its refusals apart`() {
        val cases = mapOf(
            ChatMonitorRoundError.NO_MONITOR to
                com.dlddu.pocketaide.api.ApiException.BadStatus(409, """{"code":"monitor_round_unavailable"}"""),
            ChatMonitorRoundError.UNAVAILABLE to
                com.dlddu.pocketaide.api.ApiException.BadStatus(409, """{"code":"task_ledger_unavailable"}"""),
            ChatMonitorRoundError.UNSUPPORTED to
                com.dlddu.pocketaide.api.ApiException.BadStatus(501, """{"code":"task_ledger_unsupported"}"""),
            ChatMonitorRoundError.INVALID to
                com.dlddu.pocketaide.api.ApiException.BadStatus(400, """{"code":"monitor_round_invalid"}"""),
            ChatMonitorRoundError.UNREACHABLE to
                com.dlddu.pocketaide.api.ApiException.BadStatus(500, "boom"),
        )
        for ((want, thrown) in cases) {
            assertEquals(thrown.body, want, ChatMonitorRoundError.from(thrown))
        }
    }

    // An interval this build does not know is shown as itself. A wrong
    // "30분마다" is worse than an unfamiliar PT45M.
    @Test
    fun `an unknown interval is shown rather than guessed at`() {
        assertEquals("30분마다", monitorRoundIntervalText("PT30M"))
        assertEquals("하루마다", monitorRoundIntervalText("P1D"))
        assertEquals("PT45M", monitorRoundIntervalText("PT45M"))
        assertEquals("", monitorRoundIntervalText(""))
    }

    @Test
    fun `an unparseable next run time is shown rather than blanked`() {
        assertEquals("nonsense", monitorRoundNextText("nonsense"))
    }

    // Running and enabled are different facts: an enabled round is usually
    // between rounds, and the row must not report a resting one as idle.
    @Test
    fun `a round in flight says so without stopping being on`() = runTest {
        reply(paired("""{"observed":true,"enabled":true,"interval":"PT30M","running":true}"""))

        val state = api().chatMonitor().roundState()

        assertTrue("round state = $state", state is ChatMonitorRoundState.On)
        assertTrue((state as ChatMonitorRoundState.On).running)
        val text = monitorRoundText(state)
        assertTrue(text, text.contains("켜짐"))
        assertTrue(text, text.contains("지금 확인 중"))
    }
}
