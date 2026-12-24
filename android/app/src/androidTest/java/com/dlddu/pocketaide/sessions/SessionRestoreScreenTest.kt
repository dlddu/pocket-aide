package com.dlddu.pocketaide.sessions

import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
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
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.util.concurrent.ConcurrentHashMap

@RunWith(AndroidJUnit4::class)
class SessionRestoreScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val states = ConcurrentHashMap(mapOf("a" to "snapshot", "b" to "snapshot"))

    @Volatile private var switchStatus = 409

    private fun sessionJson(id: String) =
        """{"id":"$id","name":"세션 $id","workloadType":"claude-code","model":"opus","state":"${states[id]}","createdAt":"2026-12-19T00:00:00Z","lastAccess":"2026-12-24T00:00:00Z"}"""

    private fun answer(method: String, path: String, body: String): Pair<Int, String> {
        val id = path.removePrefix("/api/sessions/").substringBefore('/')
        val unread = if (body.contains("\"offset\":0}")) "이전 출력 $id" else ""
        return when {
            path == "/api/sessions/config" -> 200 to """{"workloadTypes":[{"type":"claude-code","label":"Claude Code"}]}"""
            path == "/api/sessions" -> 200 to """{"sessions":[${sessionJson("a")},${sessionJson("b")}]}"""
            path.endsWith("/read") -> 200 to """{"session":${sessionJson(id)},"payload":"$unread","nextOffset":15}"""
            path.endsWith("/switch") -> {
                if (switchStatus == 200) states[id] = "active"
                switchStatus to if (switchStatus == 200) sessionJson(id) else """{"error":"x"}"""
            }
            method == "GET" -> 200 to sessionJson(id)
            else -> 404 to """{"error":"unexpected"}"""
        }
    }

    private val fake = Interceptor { chain ->
        val request = chain.request()
        val body = Buffer().also { request.body?.writeTo(it) }.readUtf8()
        val (status, text) = answer(request.method, request.url.encodedPath, body)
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
        compose.setContent { SessionsScreen(api) }
    }

    private fun shown(tag: String) = compose.onAllNodesWithTag(tag, useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()

    private fun waitFor(what: () -> Boolean) = compose.waitUntil(WAIT_MILLIS, what)

    private fun waitForRow(id: String, label: String) = waitFor {
        compose.onAllNodes(hasTestTag("sessions.row.$id") and hasText(label, substring = true)).fetchSemanticsNodes().isNotEmpty()
    }

    private fun enter(id: String, label: String) {
        waitForRow(id, label)
        compose.onNodeWithTag("sessions.row.$id").performClick()
        waitFor { shown("sessions.detail.screen") }
    }

    private fun back() {
        compose.onNodeWithTag("sessions.detail.back.button").performClick()
        waitFor { shown("sessions.screen") }
    }

    private fun waitForText(text: String) = waitFor { compose.onAllNodes(hasText(text)).fetchSemanticsNodes().isNotEmpty() }

    private fun waitUntilRestored(id: String) {
        waitFor { !shown(RESTORE) && shown("sessions.detail.output") }
        waitForText("이전 출력 $id")
        waitFor { !shown("sessions.error.retry") }
        compose.onNodeWithTag("sessions.detail.prompt.field").performTextInput("이어서")
        compose.onNodeWithTag("sessions.detail.send.button").assertIsEnabled()
    }

    @Test
    fun aConflictingRestoreIsFollowedOnTheOpenDetailAndTheList() {
        open()
        enter("a", ARCHIVED)
        waitFor { shown(RESTORE) }
        compose.onNodeWithTag(RESTORE).performClick()
        waitForText("복원하는 중…")

        states["a"] = "active"
        waitUntilRestored("a")

        back()
        waitForRow("a", RUNNING)
        waitForRow("b", ARCHIVED)
    }

    @Test
    fun enteringAgainFromTheListShowsTheRestoredSession() {
        open()
        enter("a", ARCHIVED)
        waitFor { shown(RESTORE) }
        back()

        states["a"] = "active"
        enter("a", RUNNING)

        waitUntilRestored("a")
    }

    @Test
    fun aRestoreLeftBehindShowsOnTheListAndNotOnAnotherSession() {
        open()
        enter("a", ARCHIVED)
        waitFor { shown(RESTORE) }
        compose.onNodeWithTag(RESTORE).performClick()
        back()

        enter("b", ARCHIVED)
        waitFor { shown(RESTORE) }
        compose.onNodeWithTag(RESTORE).assertIsEnabled()
        waitForText("세션 b")
        back()

        waitForRow("a", ARCHIVED)
        states["a"] = "active"
        waitForRow("a", RUNNING)
        waitForRow("b", ARCHIVED)
    }

    @Test
    fun aFailedRestoreSaysWhyAndItsRetryRestores() {
        switchStatus = 500
        open()
        enter("a", ARCHIVED)
        waitFor { shown(RESTORE) }
        compose.onNodeWithTag(RESTORE).performClick()
        waitForText(AgentSessionError.RESTORE_FAILED.message)

        switchStatus = 200
        compose.onNodeWithTag("sessions.error.retry").performClick()

        waitUntilRestored("a")
    }

    private companion object {
        const val RESTORE = "sessions.detail.restore.button"
        const val ARCHIVED = "환경 반납됨"
        const val RUNNING = "환경이 떠 있어요"
        const val WAIT_MILLIS = 40_000L
    }
}
