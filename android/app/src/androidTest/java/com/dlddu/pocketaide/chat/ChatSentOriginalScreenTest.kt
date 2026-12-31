package com.dlddu.pocketaide.chat

import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import androidx.activity.compose.LocalActivityResultRegistryOwner
import androidx.activity.result.ActivityResultRegistry
import androidx.activity.result.ActivityResultRegistryOwner
import androidx.activity.result.contract.ActivityResultContract
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import androidx.core.app.ActivityOptionsCompat
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.ByteArrayOutputStream
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 보낸 사진 보기와 파일 저장을 실제 목록에서 본다(PRD-AI채팅 AC1). 합성 파일만 쓴다.
@RunWith(AndroidJUnit4::class)
class ChatSentOriginalScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val list = LazyListState()
    private val asked = mutableListOf<Intent>()
    private var picked: File? = null

    // Stands in for the system's save screen, which belongs to another app.
    private val saveScreen = object : ActivityResultRegistryOwner {
        override val activityResultRegistry = object : ActivityResultRegistry() {
            override fun <I, O> onLaunch(
                requestCode: Int,
                contract: ActivityResultContract<I, O>,
                input: I,
                options: ActivityOptionsCompat?,
            ) {
                asked += contract.createIntent(context, input)
                @Suppress("UNCHECKED_CAST")
                dispatchResult(requestCode, picked?.let(Uri::fromFile) as O)
            }
        }
    }

    private fun photo(color: Int): ByteArray {
        val bitmap = Bitmap.createBitmap(64, 48, Bitmap.Config.ARGB_8888).apply { eraseColor(color) }
        return ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    }

    private fun sent(name: String, kind: String, original: String = "available") =
        SentAttachment(name, kind, 10, sha256 = name, original = original)

    private fun mine(id: Long, vararg files: SentAttachment) =
        ChatMessage(id, ChatMessage.ROLE_USER, "", attachments = files.toList())

    private fun start(messages: List<ChatMessage>, fetch: suspend (SentOriginalKey) -> ByteArray) {
        compose.setContent {
            val scope = rememberCoroutineScope()
            val originals = remember { SentOriginals(scope, { key, _ -> fetch(key) }) }
            CompositionLocalProvider(
                LocalSentOriginals provides originals,
                LocalActivityResultRegistryOwner provides saveScreen,
            ) {
                Box(Modifier.size(width = 360.dp, height = 640.dp)) {
                    Messages(ChatUiState(hasLoaded = true, messages = messages), Modifier.fillMaxSize(), listState = list)
                }
            }
        }
        awaitTag("chat.messages")
    }

    private fun awaitTag(tag: String) = compose.waitUntil(TIMEOUT_MS) {
        runCatching { compose.onAllNodesWithTag(tag).fetchSemanticsNodes().isNotEmpty() }.getOrDefault(false)
    }

    private fun centreOf(tag: String): Int =
        compose.onNodeWithTag(tag).captureToImage().asAndroidBitmap()
            .copy(Bitmap.Config.ARGB_8888, false).let { it.getPixel(it.width / 2, it.height / 2) }

    @Test
    fun eachPhotoShowsItsOwnPictureAndOpensOverTheConversation() {
        val messages = listOf(mine(1, sent("same.png", "png"), sent("same.png", "png"))) +
            (2L..12L).map { ChatMessage(it, "assistant", "답 $it") }
        start(messages) { key -> photo(if (key.position == 0) Color.RED else Color.BLUE) }
        compose.runOnIdle { runBlocking { list.scrollToItem(0) } }
        awaitTag("chat.sent.photo.1.0")
        awaitTag("chat.sent.photo.1.1")
        assertEquals(Color.RED, centreOf("chat.sent.photo.1.0"))
        assertEquals(Color.BLUE, centreOf("chat.sent.photo.1.1"))

        val before = compose.runOnIdle { list.firstVisibleItemIndex to list.firstVisibleItemScrollOffset }
        compose.onNodeWithTag("chat.sent.photo.1.1").performClick()
        awaitTag("chat.photo.full")
        assertEquals(Color.BLUE, centreOf("chat.photo.full"))
        compose.onNodeWithTag("chat.photo.close").performClick()
        compose.waitUntil(TIMEOUT_MS) { compose.onAllNodesWithTag("chat.photo.viewer").fetchSemanticsNodes().isEmpty() }
        assertEquals(before, compose.runOnIdle { list.firstVisibleItemIndex to list.firstVisibleItemScrollOffset })
    }

    @Test
    fun savingWritesTheChosenFilesOwnBytesUnderItsOwnName() {
        val target = File.createTempFile("saved", ".bin", context.cacheDir).also { picked = it }
        target.writeBytes(ByteArray(9000) { 1 })
        val bodies = listOf("첫 메모\n".toByteArray(), "이름만 같은 둘째\r\n".toByteArray())
        start(listOf(mine(1, sent("notes.md", "text"), sent("notes.md", "text")))) { bodies[it.position] }

        compose.onNodeWithTag("chat.sent.save.1.1").performClick()
        awaitTag("chat.sent.save.1.1.saved")

        assertArrayEquals(bodies[1], target.readBytes())
        val request = asked.single()
        assertEquals(Intent.ACTION_CREATE_DOCUMENT, request.action)
        assertEquals("notes.md", request.getStringExtra(Intent.EXTRA_TITLE))
        compose.onNodeWithTag("chat.sent.save.1.0").assertIsDisplayed()
        target.delete()
    }

    @Test
    fun aFileThatIsGoneKeepsItsNameAndSaysWhy() {
        start(
            listOf(mine(1, sent("old.png", "png", "expired"), sent("lost.pdf", "pdf", "gone"), sent("before.txt", "text", ""))),
        ) { error("nothing may be read") }

        for ((name, error) in listOf(
            "old.png · PNG · 10 B" to SentOriginalError.EXPIRED,
            "lost.pdf · PDF · 10 B" to SentOriginalError.GONE,
            "before.txt · TEXT · 10 B" to SentOriginalError.UNKNOWN,
        )) {
            compose.onNodeWithText(name).assertIsDisplayed()
            compose.onNodeWithText(error.message).assertIsDisplayed()
        }
        assertTrue(compose.onAllNodesWithTag("chat.sent.save.1.0").fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun aFailedPhotoCanBeTriedAgainAndAnExpiredOneCannot() {
        var answer: () -> ByteArray = { throw SentOriginalException(SentOriginalError.NETWORK) }
        start(listOf(mine(1, sent("shot.png", "png")))) { answer() }
        awaitTag("chat.sent.photo.1.0.retry")

        answer = { throw SentOriginalException(SentOriginalError.EXPIRED) }
        compose.onNodeWithTag("chat.sent.photo.1.0.retry").performClick()
        awaitTag("chat.sent.unavailable")
        compose.onNodeWithText("shot.png · PNG · 10 B").assertIsDisplayed()
        assertTrue(compose.onAllNodesWithTag("chat.sent.photo.1.0.retry").fetchSemanticsNodes().isEmpty())
    }

    private companion object {
        const val TIMEOUT_MS = 10_000L
    }
}
