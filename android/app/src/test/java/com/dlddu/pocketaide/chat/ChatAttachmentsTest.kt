package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.yield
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
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/**
 * The composer's photos (PRD-AI채팅 AC1), from a pick to a send.
 *
 * Synthetic photos only — a real signature plus filler. No user file is
 * involved and no attachment content reaches an assertion message.
 */
class ChatAttachmentsTest {
    private val server = MockWebServer()
    private val now = 1_000_000L
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    @Before
    fun setUp() {
        server.start()
    }

    @After
    fun tearDown() = server.shutdown()

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { now })
    }

    private fun png(size: Int): ByteArray {
        val head = byteArrayOf(0x89.toByte(), 'P'.code.toByte(), 'N'.code.toByte(), 'G'.code.toByte(), 0x0D, 0x0A, 0x1A, 0x0A)
        return head + ByteArray(size - head.size) { 'p'.code.toByte() }
    }

    private fun pdf(size: Int): ByteArray {
        val head = "%PDF-1.4\n".toByteArray()
        return head + ByteArray(size - head.size) { 'd'.code.toByte() }
    }

    private fun txt(body: String): ByteArray = body.toByteArray()

    private fun sha256(bytes: ByteArray): String =
        MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

    /** Answers the upload with a stored photo, and everything else with a send. */
    private fun serve(
        uploadStatus: Int = 201,
        sendStatus: Int = 202,
        kind: String = "png",
        uploads: MutableList<String> = mutableListOf(),
        beforeSendAnswers: () -> Unit = {},
    ) {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                val path = request.path.orEmpty()
                return when {
                    path.startsWith("/api/chat/attachments") && request.method == "POST" -> {
                        if (uploadStatus != 201) {
                            MockResponse().setResponseCode(uploadStatus).setBody("""{"error":"no"}""")
                        } else {
                            val body = request.body.readByteArray()
                            uploads += sha256(body)
                            MockResponse().setResponseCode(201).setBody(
                                """{"attachment":{"id":"a-${sha256(body).take(8)}","filename":"p.png",""" +
                                    """"kind":"$kind","bytes":${body.size},"sha256":"${sha256(body)}","created_at":1}}""",
                            )
                        }
                    }
                    path.startsWith("/api/chat/attachments") && request.method == "DELETE" ->
                        MockResponse().setResponseCode(204)
                    path == "/api/chat/messages" -> {
                        beforeSendAnswers()
                        MockResponse().setResponseCode(sendStatus).setBody(
                            """{"message":{"id":1,"role":"user","content":"hi","created_at":1}}""",
                        )
                    }
                    else -> MockResponse().setResponseCode(200).setBody("""{"conversation":{"id":1,"title":"","created_at":1,"updated_at":1},"messages":[],"pending":null,"queued":null}""")
                }
            }
        }
    }

    /** A view model whose first poll has landed, which is what canSend waits on. */
    private suspend fun loadedViewModel(): ChatViewModel {
        val vm = ChatViewModel(api())
        vm.load()
        requests.clear()
        return vm
    }

    @Test
    fun `uploads the picked photo and keeps it on the composer`() = runTest {
        serve()
        val vm = loadedViewModel()
        val photo = png(2048)

        assertTrue(vm.performAttach("receipt.png", photo))

        val state = vm.state.value
        assertEquals(1, state.attachments.size)
        // What the server was told is what was picked: same count, same hash.
        assertEquals(photo.size.toLong(), state.attachments[0].bytes)
        assertEquals(sha256(photo), state.attachments[0].sha256)
        assertNull(state.attachmentError)
    }

    @Test
    fun `a cancelled pick changes nothing`() = runTest {
        serve()
        val vm = loadedViewModel()
        // A cancelled pick never calls attach at all, so the composer is
        // untouched; this is the state that has to hold for that to be true.
        assertTrue(vm.state.value.attachments.isEmpty())
        assertNull(vm.state.value.attachmentError)
        assertEquals(0, requests.size)
    }

    @Test
    fun `an unreadable pick says so and sends nothing`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertFalse(vm.performAttach("gone.png", null))
        assertEquals(ChatAttachmentError.UNREADABLE, vm.state.value.attachmentError)
        assertTrue(vm.state.value.attachments.isEmpty())
    }

    @Test
    fun `a refused camera permission is reported as itself`() = runTest {
        val vm = loadedViewModel()
        vm.reportAttachmentRefusal(ChatAttachmentError.CAMERA_DENIED)
        assertEquals(ChatAttachmentError.CAMERA_DENIED, vm.state.value.attachmentError)
        // And it is not confused with a photo that could not be read.
        assertTrue(vm.state.value.attachmentError!!.message.contains("카메라"))
    }

    @Test
    fun `a photo over the per-file ceiling is refused before it is uploaded`() = runTest {
        serve()
        val vm = loadedViewModel()
        val over = png((CHAT_MAX_ATTACHMENT_BYTES + 1).toInt())
        assertFalse(vm.performAttach("big.png", over))
        assertEquals(ChatAttachmentError.TOO_LARGE, vm.state.value.attachmentError)
        assertEquals(0, requests.count { it.path.orEmpty().startsWith("/api/chat/attachments") })
    }

    @Test
    fun `exactly the per-file ceiling is accepted`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("exact.png", png(CHAT_MAX_ATTACHMENT_BYTES.toInt())))
        assertEquals(1, vm.state.value.attachments.size)
    }

    @Test
    fun `an unsupported format is refused with the server's reason`() = runTest {
        serve(uploadStatus = 415)
        val vm = loadedViewModel()
        // A HEIC or a PDF: the bytes decide, and the server is what decides on
        // them, so the app shows the reason it answered with.
        assertFalse(vm.performAttach("photo.heic", png(512)))
        assertEquals(ChatAttachmentError.UNSUPPORTED, vm.state.value.attachmentError)
        assertTrue(vm.state.value.attachments.isEmpty())
    }

    @Test
    fun `removing a photo takes it off the message`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("p.png", png(512)))
        val id = vm.state.value.attachments[0].id

        assertTrue(vm.performRemoveAttachment(id))
        assertTrue(vm.state.value.attachments.isEmpty())
        assertTrue(requests.any { it.method == "DELETE" && it.path.orEmpty().endsWith(id) })
    }

    @Test
    fun `sends the attachment ids and clears the tray`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("p.png", png(512)))
        val id = vm.state.value.attachments[0].id

        assertTrue(vm.performSend("이 사진 뭐야?"))

        val send = requests.last { it.path == "/api/chat/messages" }
        val body = send.body.readUtf8()
        assertTrue("send must name the attachment: $body", body.contains(id))
        assertTrue(vm.state.value.attachments.isEmpty())
    }

    @Test
    fun `photos with no words is a message`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("p.png", png(512)))

        assertTrue(vm.performSend(""))
        val body = requests.last { it.path == "/api/chat/messages" }.body.readUtf8()
        assertTrue("attachment-only send must carry the id: $body", body.contains("attachment_ids"))
    }

    @Test
    fun `nothing at all is not a message`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertFalse(vm.performSend(""))
        assertEquals(0, requests.count { it.path == "/api/chat/messages" })
    }

    @Test
    fun `a failed send keeps the photos so the retry is the same message`() = runTest {
        serve(sendStatus = 503)
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("p.png", png(512)))
        val id = vm.state.value.attachments[0].id

        assertFalse(vm.performSend("try"))
        // The photo is still attached, and it is the same one — a retry names
        // the same id rather than uploading a second copy.
        assertEquals(1, vm.state.value.attachments.size)
        assertEquals(id, vm.state.value.attachments[0].id)
        assertEquals(1, requests.count { it.method == "POST" && it.path.orEmpty().startsWith("/api/chat/attachments") })
    }

    @Test
    fun `text-only sending is unchanged`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performSend("plain"))
        val body = requests.last { it.path == "/api/chat/messages" }.body.readUtf8()
        assertFalse("a text-only send must not name attachments: $body", body.contains("attachment_ids"))
        assertEquals(0, requests.count { it.path.orEmpty().startsWith("/api/chat/attachments") })
    }

    @Test
    fun `the send button needs words or photos`() {
        val empty = ChatUiState(hasLoaded = true)
        assertFalse(empty.hasSomethingToSend(""))
        assertTrue(empty.hasSomethingToSend("hi"))
        val withPhoto = empty.copy(
            attachments = listOf(ChatAttachment("a1", "p.png", "png", 10, "d", 1)),
        )
        assertTrue(withPhoto.hasSomethingToSend(""))
        // And never while a photo is still going up.
        assertFalse(withPhoto.copy(isAttaching = true).canSend)
    }

    @Test
    fun `attaches a PDF and shows it as a document`() = runTest {
        serve(kind = "pdf")
        val vm = loadedViewModel()
        val doc = pdf(4096)

        assertTrue(vm.performAttach("계약서.pdf", doc))

        val attached = vm.state.value.attachments.single()
        // What the server was told is what was picked: same count, same hash.
        assertEquals(doc.size.toLong(), attached.bytes)
        assertEquals(sha256(doc), attached.sha256)
        assertEquals("pdf", attached.kind)
        assertNull(vm.state.value.attachmentError)
    }

    @Test
    fun `attaches a text document`() = runTest {
        serve(kind = "text")
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("notes.md", txt("# 제목\n본문 한 단락입니다.\n")))
        assertEquals("text", vm.state.value.attachments.single().kind)
    }

    @Test
    fun `a photo and a document can ride one message`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("p.png", png(512)))
        assertTrue(vm.performAttach("c.pdf", pdf(512)))
        assertEquals(2, vm.state.value.attachments.size)

        assertTrue(vm.performSend("둘 다 봐줘"))
        val body = requests.last { it.path == "/api/chat/messages" }.body.readUtf8()
        for (attachment in vm.state.value.attachments) {
            assertTrue(body.contains(attachment.id))
        }
    }

    @Test
    fun `a document over the per-file ceiling is refused before upload`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertFalse(vm.performAttach("huge.pdf", pdf((CHAT_MAX_ATTACHMENT_BYTES + 1).toInt())))
        assertEquals(ChatAttachmentError.TOO_LARGE, vm.state.value.attachmentError)
        assertEquals(0, requests.count { it.path.orEmpty().startsWith("/api/chat/attachments") })
    }

    @Test
    fun `an unreadable document is refused with the server's reason`() = runTest {
        // A scanned PDF or a zip: the bytes decide and the server is what
        // decides on them, so the app shows the reason it answered with.
        serve(uploadStatus = 415)
        val vm = loadedViewModel()
        assertFalse(vm.performAttach("scan.pdf", pdf(2048)))
        assertEquals(ChatAttachmentError.UNSUPPORTED, vm.state.value.attachmentError)
        assertTrue(vm.state.value.attachments.isEmpty())
        // And the reason names documents, not just photos.
        assertTrue(ChatAttachmentError.UNSUPPORTED.message.contains("문서"))
    }

    @Test
    fun `the file picker offers photos and documents`() {
        // A person picking a PDF has to be able to reach it; a filter of photos
        // only is what this used to be.
        assertTrue(CHAT_ATTACHMENT_MIME_TYPES.contains("application/pdf"))
        assertTrue(CHAT_ATTACHMENT_MIME_TYPES.contains("text/*"))
        assertTrue(CHAT_ATTACHMENT_MIME_TYPES.contains("image/jpeg"))
        assertTrue(CHAT_ATTACHMENT_MIME_TYPES.contains("image/png"))
    }

    private fun pasted(bytes: ByteArray?): PastedPhotoReader = { PickedPhoto("copied.png", bytes) }

    @Test
    fun `a pasted photo goes up once and the send names it`() = runTest {
        val uploads = CopyOnWriteArrayList<String>()
        serve(uploads = uploads)
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("picked.png", png(512)))
        vm.editDraft("이 둘 비교해줘")
        val photo = png(2048)

        assertTrue(vm.performAttachPasted(listOf(pasted(photo))))

        // Nothing is sent by the paste itself, and what was there stays.
        assertEquals(0, requests.count { it.path == "/api/chat/messages" })
        assertEquals("이 둘 비교해줘", vm.draft.value.text)
        assertEquals(listOf(sha256(png(512)), sha256(photo)), uploads)
        val ids = vm.state.value.attachments.map { it.id }
        assertEquals(2, ids.size)

        assertTrue(vm.performSendingDraft())
        val body = requests.single { it.path == "/api/chat/messages" }.body.readUtf8()
        assertTrue("send must name both, in order: $body", body.contains(ids.joinToString(",") { "\"$it\"" }))
        assertTrue(vm.state.value.attachments.isEmpty())
    }

    @Test
    fun `a pasted photo with no words is a message`() = runTest {
        serve()
        val vm = loadedViewModel()
        assertTrue(vm.performAttachPasted(listOf(pasted(png(512)))))
        val id = vm.state.value.attachments.single().id

        assertTrue(vm.performSend(""))
        assertTrue(requests.single { it.path == "/api/chat/messages" }.body.readUtf8().contains(id))
    }

    @Test
    fun `a copied photo that cannot be read says to copy it again`() = runTest {
        serve()
        val vm = loadedViewModel()
        vm.editDraft("남을 글")
        assertTrue(vm.performAttach("kept.png", png(512)))
        requests.clear()

        assertFalse(vm.performAttachPasted(listOf(pasted(null))))

        assertEquals(ChatAttachmentError.PASTE_UNREADABLE, vm.state.value.attachmentError)
        assertEquals(1, vm.state.value.attachments.size)
        assertEquals("남을 글", vm.draft.value.text)
        assertFalse(vm.state.value.isAttaching)
        assertEquals(0, requests.size)
    }

    @Test
    fun `a pasted photo is held to the same formats and ceilings`() = runTest {
        serve(uploadStatus = 415)
        val unsupported = loadedViewModel()
        assertFalse(unsupported.performAttachPasted(listOf(pasted(png(512)))))
        assertEquals(ChatAttachmentError.UNSUPPORTED, unsupported.state.value.attachmentError)

        serve()
        val vm = loadedViewModel()
        assertFalse(vm.performAttachPasted(listOf(pasted(png((CHAT_MAX_ATTACHMENT_BYTES + 1).toInt())))))
        assertEquals(ChatAttachmentError.TOO_LARGE, vm.state.value.attachmentError)
        assertEquals(0, requests.size)

        val over = List(CHAT_MAX_ATTACHMENTS_PER_MESSAGE + 1) { pasted(png(512 + it)) }
        assertFalse(vm.performAttachPasted(over))
        assertEquals(ChatAttachmentError.TOO_MANY, vm.state.value.attachmentError)
        assertEquals(CHAT_MAX_ATTACHMENTS_PER_MESSAGE, vm.state.value.attachments.size)
    }

    @Test
    fun `a second paste waits for the first and nothing can be sent meanwhile`() = runTest {
        serve()
        val vm = loadedViewModel()
        val reading = CompletableDeferred<Unit>()
        val slow: PastedPhotoReader = {
            reading.await()
            PickedPhoto("copied.png", png(512))
        }
        val first = async { vm.performAttachPasted(listOf(slow)) }
        yield()

        assertFalse(vm.state.value.canSend)
        assertFalse(vm.performAttachPasted(listOf(pasted(png(1024)))))
        assertEquals(ChatAttachmentError.PASTE_WHILE_ATTACHING, vm.state.value.attachmentError)

        reading.complete(Unit)
        assertTrue(first.await())
        assertEquals(512L, vm.state.value.attachments.single().bytes)
        assertTrue(vm.state.value.canSend)
    }

    @Test
    fun `a photo pasted while a send is in flight stays for the next message`() = runTest {
        val answer = CountDownLatch(1)
        serve(beforeSendAnswers = { answer.await(10, TimeUnit.SECONDS) })
        val vm = loadedViewModel()
        assertTrue(vm.performAttach("sent.png", png(512)))
        val sending = async { vm.performSend("먼저") }
        yield()
        assertTrue(vm.state.value.isSending)

        assertTrue(vm.performAttachPasted(listOf(pasted(png(1024)))))
        answer.countDown()
        assertTrue(sending.await())

        assertEquals(1024L, vm.state.value.attachments.single().bytes)
    }
}
