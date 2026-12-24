package com.dlddu.pocketaide.sessions

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.util.concurrent.CopyOnWriteArrayList

@RunWith(AndroidJUnit4::class)
class SessionDetailControlsTest {
    @get:Rule
    val compose = createComposeRule()

    private val requests = CopyOnWriteArrayList<String>()

    @Volatile private var workload = "codex-task"

    @Volatile private var supports = """["refresh-plugins","stop-turn"]"""

    @Volatile private var state = "active"

    @Volatile private var running = false

    @Volatile private var archiveStatus = 200

    private fun sessionJson() =
        """{"id":"chosen","name":"고른 세션","workloadType":"$workload","state":"$state","supports":$supports}"""

    private fun answer(line: String): Pair<Int, String> = when (line) {
        "GET /api/sessions/chosen" -> 200 to sessionJson()
        "POST /api/sessions/chosen/read" -> {
            val turn = if (running) ""","runningTurn":{"ticket":"run1-7","seq":7}""" else ""
            200 to """{"session":${sessionJson()},"payload":"","nextOffset":0$turn}"""
        }
        "POST /api/sessions/chosen/snapshot" -> {
            if (archiveStatus == 200) state = "snapshot"
            archiveStatus to if (archiveStatus == 200) sessionJson() else """{"error":"x"}"""
        }
        "POST /api/sessions/chosen/refresh-plugins" -> 200 to """{"state":"ready","added":[],"updated":[],"removed":[]}"""
        "POST /api/sessions/chosen/stop" -> 200 to """{"delivery":"delivered","turnState":"running"}"""
        else -> 404 to """{"error":"unexpected"}"""
    }

    private val fake = Interceptor { chain ->
        val request = chain.request()
        val line = "${request.method} ${request.url.encodedPath}"
        val body = Buffer().also { request.body?.writeTo(it) }.readUtf8()
        requests += if (line.endsWith("/stop")) "$line $body" else line
        val (status, text) = answer(line)
        Response.Builder()
            .request(request)
            .protocol(Protocol.HTTP_1_1)
            .code(status)
            .message("fake")
            .body(text.toResponseBody("application/json".toMediaType()))
            .build()
    }

    private fun open() {
        val api = ApiClient(
            "http://sessions.invalid",
            InMemoryTokenStore(TokenBundle("access", null, Long.MAX_VALUE)),
            OkHttpClient.Builder().addInterceptor(fake).build(),
        )
        val session = ApiClient.json.decodeFromString(AgentSession.serializer(), sessionJson())
        compose.setContent {
            SessionDetailScreen(session = session, type = AgentSessionWorkloadType(type = workload), api = api, onClose = {})
        }
    }

    private fun count(prefix: String) = requests.count { it.startsWith(prefix) }

    private fun waitFor(what: () -> Boolean) = compose.waitUntil(WAIT_MILLIS, what)

    private fun waitForTag(tag: String) = waitFor { shown(tag) > 0 }

    private fun shown(tag: String) = compose.onAllNodesWithTag(tag, useUnmergedTree = true).fetchSemanticsNodes().size

    private fun openMenu() {
        compose.onNodeWithTag("sessions.detail.actions.menu").performClick()
        waitForTag("sessions.detail.archive.button")
    }

    private fun pick(tag: String) = compose.onNodeWithTag(tag).performClick()

    @Test
    fun archivingAsksFirstAndActsOnTheOpenSession() {
        open()
        waitFor { count(READ) > 0 }
        openMenu()
        pick("sessions.detail.archive.button")
        waitForTag("sessions.detail.archive.confirm")
        pick("sessions.detail.archive.cancel")
        waitFor { shown("sessions.detail.archive.confirm") == 0 }
        assertEquals(0, count(SNAPSHOT))

        openMenu()
        pick("sessions.detail.archive.button")
        waitForTag("sessions.detail.archive.confirm")
        pick("sessions.detail.archive.confirm")
        waitForTag("sessions.detail.restore.button")

        assertEquals(1, count(SNAPSHOT))
        assertTrue(requests.all { it.contains("/api/sessions/chosen") })
    }

    @Test
    fun anArchiveWithoutAnAnswerStopsReadingUntilResumed() {
        archiveStatus = 502
        open()
        waitFor { count(READ) > 0 }
        openMenu()
        pick("sessions.detail.archive.button")
        waitForTag("sessions.detail.archive.confirm")
        pick("sessions.detail.archive.confirm")
        waitForTag("sessions.detail.archive.unconfirmed")

        val reads = count(READ)
        val checks = count(STATE)
        waitFor { count(STATE) >= checks + 2 }
        assertEquals(reads, count(READ))

        pick("sessions.detail.archive.unconfirmed.action")
        waitFor { count(READ) > reads }
    }

    @Test
    fun refreshingTheStateLeavesAnArchivedSessionArchived() {
        state = "snapshot"
        open()
        waitFor { count(STATE) == 1 }
        openMenu()
        compose.onNodeWithTag("sessions.detail.plugins.refresh.button").assertIsNotEnabled()
        compose.onNodeWithTag("sessions.detail.stop.button").assertIsNotEnabled()
        compose.onNodeWithTag("sessions.detail.archive.button").assertIsNotEnabled()
        pick("sessions.detail.state.refresh.button")
        waitFor { count(STATE) == 2 }

        compose.onNodeWithTag("sessions.detail.restore.button").assertIsDisplayed()
        assertEquals(0, count("POST"))
    }

    @Test
    fun aCodexSessionBetweenTurnsRefreshesItsSkills() {
        open()
        waitForTag("sessions.detail.output.empty")
        openMenu()
        compose.onNodeWithTag("sessions.detail.stop.button").assertIsNotEnabled()
        compose.onNodeWithTag("sessions.detail.plugins.refresh.button").assertIsEnabled()
        pick("sessions.detail.plugins.refresh.button")
        waitForTag("sessions.detail.notice")

        compose.onNodeWithTag("sessions.detail.notice").assertTextEquals("스킬이 이미 최신이에요.")
        assertEquals(1, count("POST /api/sessions/chosen/refresh-plugins"))
    }

    @Test
    fun aRunningTurnIsToldToStopByName() {
        running = true
        open()
        waitForTag("sessions.detail.output.empty")
        openMenu()
        compose.onNodeWithTag("sessions.detail.plugins.refresh.button").assertIsNotEnabled()
        pick("sessions.detail.stop.button")
        waitForTag("sessions.stop.send")
        compose.onNodeWithTag("sessions.stop.send").assertIsNotEnabled()
        compose.onNodeWithTag("sessions.stop.field").performTextInput("그만해 주세요")
        compose.onNodeWithTag("sessions.stop.send").assertIsEnabled()
        pick("sessions.stop.send")
        waitForTag("sessions.stop.outcome")

        compose.onNodeWithTag("sessions.stop.outcome")
            .assertTextEquals("이 턴에 전했어요. 실제로 멈추는지는 그 턴이 정해요.")
        assertEquals(
            listOf("""POST /api/sessions/chosen/stop {"ticket":"run1-7","seq":7,"text":"그만해 주세요"}"""),
            requests.filter { it.contains("/stop") },
        )

        running = false
        waitFor { shown("sessions.stop.send") == 0 }
        compose.onNodeWithTag("sessions.stop.state").assertTextEquals("7번째 턴 · 실행이 끝났어요")
    }

    @Test
    fun aTypeWithoutTheControlsDoesNotShowThem() {
        workload = "claude-code"
        supports = "[]"
        running = true
        open()
        waitForTag("sessions.detail.output.empty")
        openMenu()

        assertEquals(0, shown("sessions.detail.plugins.refresh.button"))
        assertEquals(0, shown("sessions.detail.stop.button"))
        compose.onNodeWithTag("sessions.detail.state.refresh.button").assertIsEnabled()
        compose.onNodeWithTag("sessions.detail.archive.button").assertIsEnabled()
    }

    private companion object {
        const val WAIT_MILLIS = 20_000L
        const val STATE = "GET /api/sessions/chosen"
        const val READ = "POST /api/sessions/chosen/read"
        const val SNAPSHOT = "POST /api/sessions/chosen/snapshot"
    }
}
