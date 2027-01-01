package com.dlddu.pocketaide.chat

import android.content.Context
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import androidx.compose.ui.unit.width
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import java.util.concurrent.CopyOnWriteArrayList
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// PRD-AI채팅 AC17~AC20 — 주제 표시줄·목록·등록창을 실제 화면으로 본다.
@RunWith(AndroidJUnit4::class)
class ChatTopicScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private var type by mutableFloatStateOf(1f)
    private var height by mutableStateOf(Dp.Unspecified)

    // 0 이면 에뮬레이터의 폭 그대로다.
    private var width by mutableFloatStateOf(0f)

    private val asked = CopyOnWriteArrayList<String>()

    private val topics =
        """{"topics":[{"id":1,"title":"배포 점검","state":"active","tasks":[],"last_message_id":2},""" +
            """{"id":2,"title":"요금 비교","state":"waiting","tasks":[]}]}"""

    private fun answer(line: String): String? = when {
        line == "GET /api/chat/topics" -> topics
        line.startsWith("GET /api/chat/topics/1/messages") ->
            """{"messages":[{"id":2,"role":"user","content":"주제 말","topic_id":1}]}"""
        line == "GET /api/chat/topics/1" -> """{"id":1,"title":"배포 점검","state":"active","tasks":[],"last_message_id":2}"""
        line.startsWith("GET /api/chat/topics/2/messages") -> """{"messages":[]}"""
        line == "GET /api/chat/topics/2" -> """{"id":2,"title":"요금 비교","state":"waiting","tasks":[]}"""
        line.startsWith("GET /api/chat?") ->
            """{"conversation":{"id":71,"title":"대화","session_id":"cx1"},"messages":[""" +
                """{"id":1,"role":"user","content":"일반 말"},{"id":2,"role":"user","content":"주제 말","topic_id":1}],""" +
                """"topics":{"active_id":1,"active_title":"배포 점검","waiting":1,"held":0,"rev":1}}"""
        else -> null
    }

    @Before
    fun setUp() {
        // 앞 테스트가 쓰다 만 초안이 기기에 남아 있다.
        InstrumentationRegistry.getInstrumentation().targetContext
            .getSharedPreferences("pocketaide.chat.topics", Context.MODE_PRIVATE).edit().clear().commit()
        val http = OkHttpClient.Builder().addInterceptor { chain ->
            val url = chain.request().url
            val line = chain.request().method + " " + url.encodedPath + url.encodedQuery?.let { "?$it" }.orEmpty()
            asked += line
            val body = answer(line)
            Response.Builder()
                .request(chain.request())
                .protocol(Protocol.HTTP_1_1)
                .code(if (body == null) 503 else 200)
                .message("")
                .body(body.orEmpty().toResponseBody("application/json".toMediaType()))
                .build()
        }.build()
        val api = ApiClient("http://127.0.0.1:1", InMemoryTokenStore(TokenBundle("access", null, Long.MAX_VALUE)), http)
        compose.setContent {
            val zoom = if (width == 0f) 1f else LocalConfiguration.current.screenWidthDp / width
            CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density * zoom, type)) {
                Box(Modifier.height(height)) { ChatScreen(api = api) }
            }
        }
        compose.waitUntil(WAIT) { compose.onAllNodesWithTag("chat.topic.list").fetchSemanticsNodes().isNotEmpty() }
    }

    @Test
    fun lookingAtATopicShowsItAloneAndStartsNothing() {
        compose.onNodeWithTag("chat.topic.list").performClick()
        compose.onNodeWithTag("chat.topic.row.2").performClick()
        compose.waitUntil(WAIT) { compose.onAllNodesWithText("일반 말").fetchSemanticsNodes().isEmpty() }
        compose.onNodeWithTag("chat.topic.title").assertTextContains("요금 비교")
        compose.onNodeWithTag("chat.topic.all").assertIsDisplayed()
        assertTrue(asked.none { it.contains("/activate") })
    }

    @Test
    fun holdingSendOffersARegistrationAndCancellingKeepsTheWords() {
        compose.onNodeWithTag("chat.composer.field").performTextInput("나중에 볼 것")
        compose.onNodeWithTag("chat.composer.send").performTouchInput { longClick() }
        compose.onNodeWithTag("chat.send.topic").performClick()
        compose.onNodeWithTag("chat.register.note").assertTextContains("나중에 볼 것")
        compose.onNodeWithTag("chat.register.cancel").performScrollTo().performClick()
        compose.onNodeWithTag("chat.composer.field").assertTextContains("나중에 볼 것")
        assertTrue(asked.none { it.startsWith("POST /api/chat/") && !it.contains("diagnostics") })
    }

    @Test
    fun largeTypeLeavesRoomForTheMessagesAndEveryAction() {
        openTheActiveTopic()
        type = 1.5f
        seesTheMessageAndEveryAction()
    }

    // 키보드가 올라온 작은 화면의 높이다.
    @Test
    fun aShortWindowLeavesRoomForTheMessagesAndEveryAction() {
        openTheActiveTopic()
        height = 360.dp
        seesTheMessageAndEveryAction()
    }

    @Test
    fun theLargestTypeLeavesRoomForTheMessagesAndEveryAction() {
        openTheActiveTopic()
        val before = titleHeight()
        type = 2f
        assertTrue("글씨가 두 배가 아니다: $before → ${titleHeight()}", titleHeight() > before * 1.8f)
        seesTheMessageAndEveryAction()
        seesTheWholeHeader()
        compose.onNodeWithTag("chat.composer.topic").performClick()
        compose.onNodeWithTag("chat.register.cancel").performScrollTo().performClick()
        compose.onNodeWithTag("chat.composer.field").performTextInput("이어서")
        compose.onNodeWithTag("chat.composer.send").assertIsEnabled()
    }

    @Test
    fun theTopicDetailOpensInTheLargestType() {
        openTheActiveTopic()
        type = 2f
        compose.onNodeWithTag("chat.topic.detail").performScrollTo().performClick()
        compose.onNodeWithTag("chat.topic.rename").assertIsDisplayed()
    }

    // 흔한 폭의 폰에 키보드가 올라온 높이를 흉내 낸다. 실제 키보드는 아니다.
    @Test
    fun theLargestTypeInAShortWindowLeavesRoomForTheMessagesAndEveryAction() {
        openTheActiveTopic()
        width = 411f
        height = 500.dp
        type = 2f
        seesTheMessageAndEveryAction()
    }

    // 가장 작은 화면에 키보드 높이까지 겹친 것을 흉내 낸다. 실제 키보드는 아니다.
    @Test
    fun theLargestTypeInTheShortestWindowLeavesRoomForTheMessagesAndEveryAction() {
        openTheActiveTopic()
        height = 360.dp
        type = 2f
        seesTheMessageAndEveryAction()
        seesTheWholeHeader()
        compose.onNodeWithTag("chat.composer.field").performTextInput("이어서")
        compose.onNodeWithTag("chat.composer.send").assertIsEnabled()
    }

    private fun titleHeight() = compose.onNodeWithTag("chat.topic.title").getUnclippedBoundsInRoot().height

    @Test
    fun aNarrowScreenKeepsTheTitleAndTheHeaderButtons() {
        openTheActiveTopic()
        seesTheWholeHeader()
        sees(ACTIONS - "chat.topic.detail" + MESSAGE)
    }

    private fun openTheActiveTopic() {
        compose.onNodeWithTag("chat.topic.list").performClick()
        compose.onNodeWithTag("chat.topic.row.1").performClick()
        compose.waitUntil(WAIT) { compose.onAllNodesWithText("주제 말").fetchSemanticsNodes().isNotEmpty() }
    }

    private fun seesTheMessageAndEveryAction() {
        compose.onNodeWithTag("chat.topic.detail").performScrollTo()
        sees(ACTIONS + MESSAGE)
    }

    // 좁은 폭에서 제목이 밀려나거나 버튼이 찌그러지지 않는다.
    private fun seesTheWholeHeader() {
        HEADER.forEach { tag ->
            val node = compose.onNodeWithTag(tag)
            runCatching { node.performScrollTo() }
            node.assertIsDisplayed()
            val box = node.getUnclippedBoundsInRoot()
            assertTrue("$tag: $box", box.width >= 30.dp && box.right <= 320.dp)
        }
    }

    private fun sees(parts: List<String>) {
        val sizes = "type=$type height=$height width=$width " + AREAS.joinToString { tag ->
            tag + "=" + compose.onNodeWithTag(tag).getUnclippedBoundsInRoot()
        }
        println("ChatTopicScreenTest $sizes")
        parts.forEach { part ->
            val node = if (part == MESSAGE) compose.onNodeWithText(part) else compose.onNodeWithTag(part)
            runCatching { node.assertIsDisplayed() }.onFailure { throw AssertionError("$part: $sizes", it) }
        }
    }

    private companion object {
        const val WAIT = 10_000L
        const val MESSAGE = "주제 말"
        val ACTIONS = listOf("chat.topic.detail", "chat.composer.topic", "chat.composer.field", "chat.composer.send")
        val HEADER = listOf("chat.header.title", "chat.header.count", "chat.stop.button", "chat.sync.button", "chat.refresh.button", "chat.archive.button")
        val AREAS = listOf("chat.screen", "chat.header.title", "chat.header.count", "chat.archive.button", "chat.topic.bar", "chat.messages", "chat.composer.field", "chat.composer.send")
    }
}
