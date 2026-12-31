package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

/** 보낸 파일의 원본을 다시 읽고 저장하기(PRD-AI채팅 AC1). 합성 파일만 쓴다. */
@OptIn(ExperimentalCoroutinesApi::class)
class ChatSentOriginalsTest {
    private val server = MockWebServer()
    private val key = SentOriginalKey(messageId = 7, position = 2)
    private val body = ByteArray(4096) { (it * 31).toByte() }

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun api() = ApiClient(
        server.url("/").toString(),
        InMemoryTokenStore(TokenBundle("access", "refresh", 3_600_000)),
        clock = { 0 },
    )

    private fun sha256(bytes: ByteArray) =
        MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

    private fun sent(bytes: ByteArray = body, kind: String = "pdf", until: Long = 0) = SentAttachment(
        filename = "report.pdf", kind = kind, bytes = bytes.size.toLong(), sha256 = sha256(bytes),
        original = "available", originalUntil = until,
    )

    private suspend fun errorOf(block: suspend () -> Unit): SentOriginalError {
        try {
            block()
        } catch (e: SentOriginalException) {
            return e.error
        }
        throw AssertionError("expected a refusal")
    }

    @Test
    fun `the file arrives byte for byte, named by its message and position`() = runBlocking {
        server.enqueue(MockResponse().setBody(Buffer().write(body)))

        assertArrayEquals(body, api().chatSentOriginal(key, sent()))

        val request = server.takeRequest()
        assertEquals("/api/chat/messages/7/attachments/2/content", request.path)
        assertEquals("Bearer access", request.getHeader("Authorization"))
    }

    @Test
    fun `a file that is not the one sent is not handed over`() = runBlocking {
        server.enqueue(MockResponse().setBody(Buffer().write(body.reversedArray())))
        assertEquals(SentOriginalError.DAMAGED, errorOf { api().chatSentOriginal(key, sent()) })
    }

    @Test
    fun `gone for good and failed for now are told apart`() = runBlocking {
        val cases = listOf(
            MockResponse().setResponseCode(410).setBody("""{"code":"attachment_expired"}""") to SentOriginalError.EXPIRED,
            MockResponse().setResponseCode(410).setBody("""{"code":"attachment_gone"}""") to SentOriginalError.GONE,
            MockResponse().setResponseCode(404).setBody("""{"code":"attachment_not_found"}""") to SentOriginalError.NOT_FOUND,
            MockResponse().setResponseCode(500).setBody("""{"code":"attachment_failed"}""") to SentOriginalError.FAILED,
            MockResponse().setBody(Buffer().write(body)).setSocketPolicy(SocketPolicy.DISCONNECT_DURING_RESPONSE_BODY) to
                SentOriginalError.NETWORK,
        )
        for ((response, want) in cases) {
            server.enqueue(response)
            assertEquals(want, errorOf { api().chatSentOriginal(key, sent()) })
        }
        assertTrue(SentOriginalError.entries.filter { it.isFinal }.none { it.canRetry })
        assertTrue(SentOriginalError.NETWORK.canRetry && SentOriginalError.FAILED.canRetry)
    }

    @Test
    fun `cancelling lets go of a transfer that is still running`() = runBlocking {
        server.enqueue(MockResponse().setBody(Buffer().write(body)).throttleBody(1, 1, TimeUnit.SECONDS))
        val reading = launch(Dispatchers.Default) { api().chatSentOriginal(key, sent()) }
        server.takeRequest()
        withTimeout(5_000) { reading.cancelAndJoin() }
        assertTrue(reading.isCancelled)
    }

    @Test
    fun `the history says which originals can be read`() {
        val json = Json { ignoreUnknownKeys = true }
        val message = json.decodeFromString<ChatMessage>(
            """{"id":1,"role":"user","content":"","attachments":[
               {"filename":"a.png","kind":"png","bytes":1,"sha256":"a","original":"available","original_until":99},
               {"filename":"b.pdf","kind":"pdf","bytes":1,"sha256":"b","original":"expired"},
               {"filename":"c.txt","kind":"text","bytes":1,"sha256":"c","original":"gone"},
               {"filename":"d.jpg","kind":"jpeg","bytes":1,"sha256":"d"}]}""",
        )
        assertEquals(
            listOf(null, SentOriginalError.EXPIRED, SentOriginalError.GONE, SentOriginalError.UNKNOWN),
            message.attachments.map { it.unavailable },
        )
        assertEquals(99L, message.attachments[0].originalUntil)
        assertEquals(listOf(true, false, false, true), message.attachments.map { it.isPhoto })
    }

    @Test
    fun `a photo is read once, and not from memory after it expired`() = runTest {
        var now = 10L
        var reads = 0
        val originals = SentOriginals(this, fetch = { _, _ -> reads++; body }, nowSeconds = { now })
        val photo = sent(kind = "png", until = 100)

        originals.read(key, photo)
        originals.read(key, photo)
        assertEquals(1, reads)

        now = 100
        originals.read(key, photo)
        assertEquals(2, reads)
    }

    private fun TestScope.originals(fetch: suspend (SentOriginalKey, SentAttachment) -> ByteArray) =
        SentOriginals(this, fetch)

    @Test
    fun `a save reads first, asks once, then writes the same bytes`() = runTest {
        val originals = originals { _, _ -> body }
        originals.startSave(key, sent())
        assertEquals(SentSavePhase.READING, originals.save.value?.phase)
        advanceUntilIdle()
        assertEquals(SentSavePhase.CHOOSING, originals.save.value?.phase)
        assertTrue(originals.takePrompt())
        assertFalse(originals.takePrompt())

        var written: ByteArray? = null
        originals.finishSave(key, "content://picked", write = { written = it; true }, discard = { fail("kept file discarded") })
        advanceUntilIdle()

        assertArrayEquals(body, written)
        assertEquals(SentSaveUiState(key, SentSavePhase.SAVED, savedUri = "content://picked"), originals.save.value)
    }

    @Test
    fun `leaving the save screen saves nothing and says nothing`() = runTest {
        val originals = originals { _, _ -> body }
        originals.startSave(key, sent())
        advanceUntilIdle()
        originals.finishSave(key, null, write = { fail("nothing was picked"); true }, discard = {})
        advanceUntilIdle()
        assertNull(originals.save.value)
    }

    @Test
    fun `a file that could not be filled is removed again`() = runTest {
        val originals = originals { _, _ -> body }
        originals.startSave(key, sent())
        advanceUntilIdle()
        var discarded = 0
        originals.finishSave(key, "content://picked", write = { false }, discard = { discarded++ })
        advanceUntilIdle()
        assertEquals(1, discarded)
        assertEquals(SentOriginalError.NOT_SAVED, originals.save.value?.error)

        // The process died behind the save screen: the answer comes back to nothing to write.
        val restarted = originals { _, _ -> body }
        restarted.finishSave(key, "content://picked", write = { true }, discard = { discarded++ })
        advanceUntilIdle()
        assertEquals(2, discarded)
        assertEquals(SentSavePhase.FAILED, restarted.save.value?.phase)
    }

    @Test
    fun `a cancelled save never comes back, and a failed one can be retried`() = runTest {
        val gate = CompletableDeferred<ByteArray>()
        var failing = true
        val originals = originals { _, _ ->
            if (failing) throw SentOriginalException(SentOriginalError.NETWORK) else gate.await()
        }
        originals.startSave(key, sent())
        advanceUntilIdle()
        assertEquals(SentOriginalError.NETWORK, originals.save.value?.error)

        failing = false
        originals.startSave(key, sent())
        advanceUntilIdle()
        originals.cancelSave()
        gate.complete(body)
        advanceUntilIdle()
        assertNull(originals.save.value)
        assertFalse(originals.takePrompt())
    }

    @Test
    fun `the save screen is asked for the name's own type`() {
        val known = mapOf("pdf" to "application/pdf", "md" to "text/markdown", "jpg" to "image/jpeg")
        assertEquals("application/pdf", saveMimeType("보고서.PDF", known::get))
        assertEquals("text/markdown", saveMimeType("notes.md", known::get))
        assertEquals("application/octet-stream", saveMimeType("trace.zzz", known::get))
        assertEquals("application/octet-stream", saveMimeType("README", known::get))
    }
}
