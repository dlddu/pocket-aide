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
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// The three readings this surface exists to keep apart, read through the real
// client against the real wire shape. Each test is one reading, because the
// failure mode is always the same: one of them quietly becoming "nothing is
// happening".
class ChatMonitorTest {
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

    private val pairedBody = """
        {"session_id":"cx1","paired":true,
         "lane":{"observed":true,"run":"e7","working":true,"finished":12},
         "activity":{"this_run_only":true,"observed":true,"kept":4,
           "turns":[
             {"receipt":"e7-9","state":"running","turn":9},
             {"receipt":"e7-8","state":"done","turn":8,"ended":true,"failed":true,"status":"error"}
           ]}}
    """.trimIndent()

    // What a backend that has not been redeployed still sends: the requests
    // owed to the monitor and their counts. The platform keeps no such list any
    // more (2026-12-13), so the app reads past them.
    private val olderBackendBody = pairedBody.replaceFirst(
        "\"activity\":",
        "\"requests\":[{\"turn_id\":41,\"task_id\":\"t-a\",\"outcome\":\"waiting\"}]," +
            "\"counts\":{\"waiting\":1,\"total\":1},\"truncated\":true,\"activity\":",
    )

    // A session that runs one conversation has no separate monitor. The line
    // says so, and the sentence cannot be mistaken for "nothing to do".
    @Test
    fun `no separate monitor is its own sentence`() = runTest {
        reply("""{"session_id":"cx1","paired":false}""")
        val view = api().chatMonitor()

        assertEquals(ChatMonitorSummary.NotPaired, view.summary())
        val said = monitorSummaryText(view.summary(), null)
        assertTrue(said, said.contains("분리된 모니터가 없어요"))
        assertFalse(said, said.contains("대기"))
    }

    // A monitor that did not answer about itself is not an idle monitor, and the
    // line must not let a person read it as one.
    @Test
    fun `a monitor that did not answer is not shown as resting`() = runTest {
        reply(
            """{"session_id":"cx1","paired":true,
                "lane":{"observed":false,"unobserved":"503"},
                "activity":{"this_run_only":true,"observed":false,"unobserved":"503","turns":[]}}""",
        )
        val view = api().chatMonitor()

        assertEquals(ChatMonitorSummary.Unobserved, view.summary())
        val said = monitorSummaryText(view.summary(), null)
        assertTrue(said, said.contains("알 수 없어요"))
        assertFalse(said, said.contains("쉬는 중이에요"))
        assertFalse(said, said.contains("대기 중"))
        // Still paired: the pair exists, it is the observation that is missing.
        assertTrue(view.paired)
    }

    // A monitor that answered says only whether it is busy. There is no count
    // of requests owed to it to report.
    @Test
    fun `the summary says whether the monitor is busy and nothing more`() = runTest {
        reply(pairedBody)
        val view = api().chatMonitor()

        assertEquals(ChatMonitorSummary.Standing(working = true), view.summary())
        assertEquals("모니터 실행 중", monitorSummaryText(view.summary(), null))
        assertEquals(
            "모니터 대기 중",
            monitorSummaryText(ChatMonitorSummary.Standing(working = false), null),
        )
    }

    // A backend that has not been redeployed still sends the old request list.
    // It is read past, and the answer is the same as the current one.
    @Test
    fun `an older backend's request list is read past`() = runTest {
        reply(olderBackendBody)
        val view = api().chatMonitor()

        assertEquals(ChatMonitorSummary.Standing(working = true), view.summary())
        assertEquals(2, view.activity?.turns?.size)
    }

    // A failed read marks the reading as stale. It does not blank it: the last
    // answer is still the last thing known to be true.
    @Test
    fun `a failed read is said beside the last answer, not instead of it`() = runTest {
        reply(pairedBody)
        val view = api().chatMonitor()

        val said = monitorSummaryText(view.summary(), ChatMonitorError.UNREACHABLE)
        assertTrue(said, said.contains("모니터 실행 중"))
        assertTrue(said, said.contains("방금 읽기는 실패했어요"))
    }

    // The activity list covers this run of the monitor and says so, and a turn
    // that ended badly is shown as a result.
    @Test
    fun `the activity list says it covers only this run`() = runTest {
        reply(pairedBody)
        val view = api().chatMonitor()

        val activity = view.activity
        assertTrue(activity!!.thisRunOnly)
        assertTrue(activity.observed)
        assertEquals(4, activity.kept)
        val failed = activity.turns.first { it.receipt == "e7-8" }
        val said = monitorTurnText(failed)
        assertTrue(said, said.contains("잘 끝나지 못했어요"))
        assertTrue(said, said.contains("error"))
        val running = monitorTurnText(activity.turns.first { it.receipt == "e7-9" })
        assertTrue(running, running.contains("하고 있어요"))
    }

    // The three refusals are three sentences. 501 and 409 are the same two the
    // task panel reads, so one fact has one wording.
    @Test
    fun `the refusals keep the task panel's own distinctions`() {
        assertSame(ChatMonitorError.UNSUPPORTED, ChatMonitorError.from(badStatus(501)))
        assertSame(ChatMonitorError.UNAVAILABLE, ChatMonitorError.from(badStatus(409)))
        assertSame(ChatMonitorError.UNREACHABLE, ChatMonitorError.from(badStatus(500)))
        assertSame(ChatMonitorLogError.GONE, ChatMonitorLogError.from(badStatus(404)))
        assertSame(ChatMonitorLogError.UNSUPPORTED, ChatMonitorLogError.from(badStatus(501)))
        assertSame(ChatMonitorLogError.UNAVAILABLE, ChatMonitorLogError.from(badStatus(409)))
        assertSame(ChatMonitorLogError.UNREACHABLE, ChatMonitorLogError.from(badStatus(503)))
        // The record being gone is not the work being gone, and the sentence has
        // to carry that or a person reads a restart as lost work.
        assertTrue(ChatMonitorLogError.GONE.message.contains("요청 자체는 그대로"))
        assertEquals(ChatTaskTurnsError.UNSUPPORTED.message, ChatMonitorError.UNSUPPORTED.message)
        assertEquals(ChatTaskTurnsError.UNSUPPORTED.message, ChatMonitorLogError.UNSUPPORTED.message)
        assertFalse(ChatMonitorError.UNSUPPORTED.message.contains("분리된 모니터"))
        assertFalse(ChatMonitorLogError.UNSUPPORTED.message.contains("분리된 모니터"))
    }

    // One turn's log: the monitor's own account, with a running turn marked as
    // still changing rather than presented as its last word.
    @Test
    fun `one turn's log says whether it is the monitor's last word`() = runTest {
        reply(
            """{"session_id":"cx1","receipt":"e7-8","run":"e7","turn":8,"state":"done",
                "ended":true,"failed":true,"status":"error","answer":"CI 가 실패했어요"}""",
        )
        val finished = api().chatMonitorLog("e7-8")
        assertEquals("/api/chat/monitor/turns/e7-8", server.takeRequest().path)
        assertTrue(monitorLogTitle(ChatMonitorLogUiState(receipt = "e7-8", log = finished))
            .contains("8번째 회차"))
        val endedText = monitorLogStateText(finished)
        assertTrue(endedText, endedText.contains("잘 끝나지 못했어요"))

        reply(
            """{"session_id":"cx1","receipt":"e7-9","run":"e7","turn":9,"state":"running",
                "answer":"훑고 있어요","partial":true}""",
        )
        val running = api().chatMonitorLog("e7-9")
        val runningText = monitorLogStateText(running)
        assertTrue(runningText, runningText.contains("아직 하고 있어요"))
        assertFalse(runningText, runningText.contains("끝났어요"))
    }

    // What the monitor did in one turn, as the app reads and words it. The two
    // kinds stay two kinds: a tool row must never read as something the monitor
    // said.
    @Test
    fun `one turn's steps are the monitor's words and the tool names`() = runTest {
        reply(
            """
            {"session_id":"cx1","receipt":"e7-9","run":"e7","turn":9,"state":"running",
             "partial":true,"collected":true,"dropped":3,
             "steps":[
               {"kind":"message","text":"테스트를 돌리고 있어요","at":"t1"},
               {"kind":"tool","tool":"k3s.pod_list","status":"started","at":"t2"},
               {"kind":"tool","tool":"skills.read_skill","status":"failed","at":"t3"},
               {"kind":"message","text":"앞부분만","truncated":true,"at":"t4"}
             ]}
            """.trimIndent(),
        )
        val log = api().chatMonitorLog("e7-9")

        assertTrue(log.collected)
        assertEquals(4, log.steps.size)
        assertEquals("테스트를 돌리고 있어요", monitorStepText(log.steps[0]))
        assertEquals("도구 k3s.pod_list", monitorStepText(log.steps[1]))
        assertEquals("도구 skills.read_skill · 실패", monitorStepText(log.steps[2]))
        val cut = monitorStepText(log.steps[3])
        assertTrue(cut, cut.contains("줄임"))
        // A kind this build does not know draws nothing rather than a blank row.
        assertEquals("", monitorStepText(ChatMonitorStep(kind = "something_new", text = "x")))

        val note = monitorStepsNote(log)
        assertTrue(note, note.contains("4개"))
        assertTrue(note, note.contains("3개는 생략"))
    }

    // The reading this whole surface exists for: a turn nobody recorded is not a
    // turn in which nothing happened, and the sentence has to carry that.
    @Test
    fun `a turn nobody recorded says it cannot be determined`() = runTest {
        reply(
            """
            {"session_id":"cx1","receipt":"e7-1","run":"e7","turn":1,"state":"done",
             "ended":true,"collected":false,"steps":[],"answer":"다 봤어요"}
            """.trimIndent(),
        )
        val log = api().chatMonitorLog("e7-1")

        val note = monitorStepsNote(log)
        assertTrue(note, note.contains("확인할 수 없어요"))
        assertFalse(note, note.contains("없었어요"))
        // What the turn did say is still shown — the missing part is the steps.
        assertEquals("다 봤어요", log.answer)

        // A recorded turn with nothing to show says that instead, and the two
        // sentences are different.
        val quietNote = monitorStepsNote(log.copy(collected = true))
        assertTrue(quietNote, quietNote.contains("없었어요"))
        assertFalse(quietNote, quietNote.contains("확인할 수 없어요"))
    }

    private fun badStatus(status: Int) =
        com.dlddu.pocketaide.api.ApiException.BadStatus(status, "")
}
