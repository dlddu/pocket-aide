package com.dlddu.pocketaide.chat

import androidx.compose.material3.Text
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.espresso.Espresso
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.math.abs

// PRD-AI채팅.AC10 — 넓은 창의 목록·상세에서 한 단계 더 가면 상세만 남고, 뒤로 가면
// 같은 자리의 목록·상세로 돌아온다. 답변 초안과 이력의 펼침은 `ChatScreen` 이
// 들고 있으므로 칸만 세우지 않고 그 화면을 대역 서버에 붙여 처음부터 눌러 간다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskDetailOnlyTest {
    @get:Rule
    val compose = createComposeRule()

    private val server = MockWebServer()
    private val sent = CopyOnWriteArrayList<String>()
    private val width = mutableStateOf(WIDE)
    private val showsChat = mutableStateOf(true)

    @Before
    fun serve() {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val path = request.path.orEmpty()
                if (request.method == "POST") sent += path
                return when {
                    path == "/api/chat/tasks" -> json(LEDGER)
                    path.endsWith("/materials") -> json(
                        """{"artifacts":[{"ref":"dlddu/pocket-aide#440","repo":"dlddu/pocket-aide","number":440}]}""",
                    )
                    path.endsWith("/manual-approval") -> json("""{"status":"review","in_review":true}""")
                    "/turns" in path -> json("""{"turns":[{"id":7,"request":"지난번에 부탁한 일"}]}""")
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }
        server.start()
    }

    @After
    fun stop() = server.shutdown()

    private fun json(body: String) =
        MockResponse().setHeader("Content-Type", "application/json").setBody(body)

    private fun start() {
        val api = ApiClient(
            "http://127.0.0.1:${server.port}",
            InMemoryTokenStore(TokenBundle("access", null, Long.MAX_VALUE)),
        )
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(width.value, 900.dp))) {
                if (showsChat.value) ChatScreen(api) else Text("다른 탭", Modifier.testTag("other.tab"))
            }
        }
        compose.onNodeWithTag("chat.rail.toList").performClick()
        waitFor("chat.tasks.list")
    }

    private fun waitFor(tag: String) {
        compose.waitUntil(TIMEOUT_MILLIS) { compose.onAllNodesWithTag(tag).fetchSemanticsNodes().isNotEmpty() }
        compose.waitForIdle()
    }

    private fun openTheTask() {
        compose.onNodeWithTag("chat.tasks.list").performScrollToNode(hasText(TITLE))
        row().performClick()
        waitFor("chat.tasks.detail.title")
    }

    private fun expand() {
        compose.onNodeWithTag("chat.rail.toDetailOnly").performClick()
        compose.waitForIdle()
    }

    private fun row() = compose.onNode(hasTestTag("chat.tasks.item") and hasText(TITLE))

    private fun SemanticsNodeInteraction.top(): Dp = getUnclippedBoundsInRoot().top

    private fun assertNear(what: String, want: Dp, got: Dp) =
        assertTrue("$what: $want → $got", abs((want - got).value) <= 2f)

    private fun assertOnlyTheDetailStands() {
        compose.onAllNodesWithTag("chat.tasks.panel").assertCountEquals(0)
        compose.onAllNodesWithTag("chat.messages.pane").assertCountEquals(0)
        compose.onNodeWithTag("chat.tasks.detail").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextContains(TITLE)
        val window = compose.onNodeWithTag("chat.screen").getUnclippedBoundsInRoot()
        val detail = compose.onNodeWithTag("chat.tasks.detail").getUnclippedBoundsInRoot()
        assertNear("상세의 왼쪽 끝", window.left, detail.left)
        assertNear("상세의 오른쪽 끝", window.right, detail.right)
    }

    private fun assertTheListAndTheDetailStand() {
        compose.onNodeWithTag("chat.tasks.panel").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextContains(TITLE)
        compose.onAllNodesWithTag("chat.messages.pane").assertCountEquals(0)
    }

    private fun answersSent() = sent.count { it.endsWith("/review-answers") }

    @Test
    fun theWholeWindowGoesToTheDetailAndBackKeepsEveryPlace() {
        start()
        compose.onNodeWithTag("chat.tasks.filter.review").performClick()
        openTheTask()
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").performScrollTo().performClick()
        waitFor("chat.tasks.detail.turn.7")
        compose.onNodeWithTag("chat.tasks.detail.field").performScrollTo().performTextInput("쓰다 만 답변")
        Espresso.closeSoftKeyboard()
        compose.onNodeWithText(READING).performScrollTo()
        compose.waitForIdle()
        val rowTop = row().top()
        val readingTop = compose.onNodeWithText(READING).top()

        expand()

        assertOnlyTheDetailStands()
        compose.onNodeWithText(READING).assertIsDisplayed()
        assertNear("넓힌 뒤 읽던 자리", readingTop, compose.onNodeWithText(READING).top())
        compose.onNodeWithTag("chat.tasks.detail.field").assertTextContains("쓰다 만 답변")
        compose.onNodeWithTag("chat.tasks.detail.turn.7").assertExists()

        Espresso.pressBack()
        compose.waitForIdle()

        assertTheListAndTheDetailStand()
        compose.onNodeWithTag("chat.tasks.filter.review").assertIsSelected()
        assertNear("목록의 스크롤", rowTop, row().top())
        assertNear("돌아온 뒤 읽던 자리", readingTop, compose.onNodeWithText(READING).top())
        compose.onNodeWithTag("chat.tasks.detail.field").assertTextContains("쓰다 만 답변")
        compose.onNodeWithTag("chat.tasks.detail.turn.7").assertExists()
        assertEquals("단계를 오간 것만으로는 아무 답변도 나가지 않는다", 0, answersSent())
    }

    // 넓은 폭에서는 본문이 짧아져 끝에 걸린다. 그 잘린 값을 읽던 자리로 삼으면
    // 되돌아왔을 때 위로 밀려나 있다.
    @Test
    fun readingTheVeryEndSurvivesTheShorterWideBody() {
        start()
        openTheTask()
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").performScrollTo()
        compose.waitForIdle()
        val before = compose.onNodeWithTag("chat.tasks.detail.turns.toggle").top()

        expand()
        compose.onNodeWithTag("chat.tasks.detail.back").performClick()
        compose.waitForIdle()

        assertTheListAndTheDetailStand()
        assertNear("끝에서 읽던 자리", before, compose.onNodeWithTag("chat.tasks.detail.turns.toggle").top())
    }

    @Test
    fun theDetailAloneStillShowsItsMaterialsAndSendsOnlyWhenTold() {
        start()
        openTheTask()
        expand()

        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.0").performScrollTo().assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.field").performScrollTo().performTextInput("이대로 진행해 주세요")
        Espresso.closeSoftKeyboard()
        assertEquals(0, answersSent())

        compose.onNodeWithTag("chat.tasks.detail.store").performScrollTo().performClick()
        compose.waitUntil(TIMEOUT_MILLIS) { answersSent() == 1 }
        assertOnlyTheDetailStands()
    }

    @Test
    fun aTripToAnotherTabComesBackToTheDetailAlone() {
        start()
        openTheTask()
        expand()

        compose.runOnIdle { showsChat.value = false }
        compose.onNodeWithTag("other.tab").assertIsDisplayed()
        compose.runOnIdle { showsChat.value = true }
        waitFor("chat.tasks.detail.title")

        assertOnlyTheDetailStands()
        Espresso.pressBack()
        compose.waitForIdle()
        assertTheListAndTheDetailStand()
    }

    @Test
    fun aNarrowedWindowNeedsNoExtraStepBack() {
        start()
        openTheTask()
        expand()

        compose.runOnIdle { width.value = NARROW }
        compose.waitForIdle()
        assertOnlyTheDetailStands()
        compose.onAllNodesWithTag("chat.rail.toDetailOnly").assertCountEquals(0)

        compose.runOnIdle { width.value = WIDE }
        compose.waitForIdle()
        assertOnlyTheDetailStands()

        compose.runOnIdle { width.value = NARROW }
        compose.waitForIdle()
        Espresso.pressBack()
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.panel").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.detail").assertCountEquals(0)
    }

    private companion object {
        const val TIMEOUT_MILLIS = 10_000L
        const val TITLE = "작업 20"
        const val READING = "선택 12"
        val WIDE = 1200.dp
        val NARROW = 500.dp

        val LEDGER: String = (1..30).joinToString(
            prefix = """{"session_id":"cx1","counts":{"review":15,"running":15},"tasks":[""",
            postfix = "]}",
        ) { n ->
            val status = if (n % 2 == 0) "review" else "running"
            val long = "넓어지면 줄 수가 달라지는 긴 설명이다. ".repeat(60)
            val choices = (1..30).joinToString { """{"label":"선택 $it","request_text":"선택 $it 로 해 주세요"}""" }
            """{"id":"t$n","title":"작업 $n","status":"$status","description":"$long","turns_total":1,""" +
                """"choice_turn_id":7,"choices":[$choices]}"""
        }
    }
}
