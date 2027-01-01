package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** PRD-AI채팅 AC17~AC20: topics over one conversation, against the backend's own answers. */
class ChatTopicsTest {
    private val server = MockWebServer()
    private val now = 1_000_000L
    private val asked = mutableListOf<Pair<String, String>>()
    private val answers = mutableMapOf<String, ArrayDeque<MockResponse>>()
    private val store = InMemoryChatTopicStore()

    @Before
    fun setUp() {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = synchronized(asked) {
                val line = request.method + " " + request.path
                asked += line to request.body.readUtf8()
                val queue = answers[line] ?: return MockResponse().setResponseCode(599).setBody("unexpected $line")
                if (queue.size > 1) queue.removeFirst() else queue.first()
            }
        }
        server.start()
    }

    @After
    fun tearDown() = server.shutdown()

    private fun vm() = ChatViewModel(
        ApiClient(
            server.url("/").toString(),
            InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000)),
            clock = { now },
        ),
        topicStore = store,
    )

    private fun on(line: String, vararg bodies: String, code: Int = 200) {
        answers[line] = ArrayDeque(bodies.map { MockResponse().setResponseCode(code).setBody(it) })
    }

    private fun refuse(line: String, code: Int, name: String) = on(line, """{"error":"no","code":"$name"}""", code = code)

    private fun bodies(line: String): List<JsonObject> =
        asked.filter { it.first == line }.map { Json.parseToJsonElement(it.second).jsonObject }

    private fun JsonObject.text(name: String) = this[name]?.jsonPrimitive?.content

    private fun message(id: Long, role: String, content: String, topic: Long = 0) =
        """{"id":$id,"role":"$role","content":"$content","created_at":1""" + (if (topic > 0) ""","topic_id":$topic}""" else "}")

    private fun chat(
        messages: String = "",
        active: Long = 0,
        rev: Long = 1,
        conversation: Long = 7,
        pending: String = "null",
        queued: String = "null",
    ) = """{"conversation":{"id":$conversation,"title":"대화","session_id":"cx1"},"messages":[$messages],""" +
        """"pending":$pending,"queued":$queued,""" +
        """"topics":{"active_id":$active,"active_title":"진행","waiting":1,"held":0,"rev":$rev}}"""

    private fun topic(id: Long, state: String, last: Long = 0) =
        """{"id":$id,"title":"주제$id","title_source":"auto","state":"$state","position":$id,"tasks":[],""" +
            """"note_count":0,"pending_notes":0,"last_message_id":$last,"created_at":1,"updated_at":1}"""

    private fun list(vararg topics: String) = """{"topics":[${topics.joinToString(",")}]}"""

    private fun page(vararg messages: String, more: String = "") = """{"messages":[${messages.joinToString(",")}]$more}"""

    private val latest = "GET /api/chat?limit=${ChatViewModel.CHAT_PAGE}"
    private val topics = "GET /api/chat/topics"
    private val create = "POST /api/chat/topics"
    private val send = "POST /api/chat/messages"
    private fun messagesOf(id: Long) = "GET /api/chat/topics/$id/messages?limit=${ChatViewModel.CHAT_PAGE}"

    /** Topic 1 active, 2 and 3 waiting; one message in each of the general conversation, 1 and 2. */
    private fun serveTopics() {
        on(latest, chat(listOf(message(1, "user", "일반"), message(2, "user", "하나", 1), message(3, "user", "둘", 2)).joinToString(","), active = 1))
        on(topics, list(topic(1, "active", 2), topic(2, "waiting", 3), topic(3, "waiting")))
        on("GET /api/chat/topics/1", topic(1, "active", 2))
        on("GET /api/chat/topics/2", topic(2, "waiting", 3))
        on(messagesOf(1), page(message(2, "user", "하나", 1)))
        on(messagesOf(2), page(message(3, "user", "둘", 2)))
    }

    private fun shown(vm: ChatViewModel) = vm.topics.state.value.view(vm.state.value)

    @Test
    fun aServerWithoutTopicsIsAskedNothingAboutThem() = runTest {
        on(latest, """{"conversation":{"id":7,"title":"","session_id":"cx1"},"messages":[],"pending":null,"queued":null}""")
        on(send, """{"message":${message(1, "user", "안녕")}}""")
        val vm = vm()
        vm.load()
        vm.performSend("안녕")

        assertFalse(vm.topics.state.value.isOffered)
        assertEquals(listOf(latest, send), asked.map { it.first })
        assertEquals("""{"content":"안녕"}""", asked.last().second)
    }

    @Test
    fun aTopicShowsOnlyItsOwnAndLookingDoesNotSwitch() = runTest {
        serveTopics()
        val vm = vm()
        vm.load()
        assertEquals(listOf(1L, 2L, 3L), shown(vm).messages.map { it.id })

        vm.topics.performOpen(2)

        assertEquals(listOf(3L), shown(vm).messages.map { it.id })
        assertEquals(1L, vm.topics.state.value.status?.activeId)
        assertTrue(asked.none { it.first.endsWith("/activate") })
        assertEquals(ChatComposes.NOTE, vm.topics.state.value.composes)
    }

    @Test
    fun anAnswerForSomewhereElseIsCountedNotShown() = runTest {
        serveTopics()
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        on(
            "GET /api/chat?after=3",
            chat(
                message(4, "assistant", "일반 답") + "," + message(5, "assistant", "하나 답", 1),
                active = 1, pending = """{"content":"쓰는 중","started_at":1,"topic_id":2}""",
            ),
        )
        vm.load()

        assertEquals(listOf(2L, 5L), shown(vm).messages.map { it.id })
        assertNull(shown(vm).pending)
        assertEquals(1, vm.topics.state.value.elsewhere)
        vm.topics.performOpen(0)
        assertEquals(listOf(1L, 2L, 3L, 4L, 5L), shown(vm).messages.map { it.id })
        assertEquals(0, vm.topics.state.value.elsewhere)
    }

    @Test
    fun aPageOfATopicNeverHidesAGap() = runTest {
        serveTopics()
        on(messagesOf(1), page(message(9, "user", "새것", 1), more = ""","has_more":true,"prev_cursor":9"""))
        on(messagesOf(1) + "&before=9", page(message(2, "user", "하나", 1), message(5, "user", "중간", 1)))
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        // 2 is held by the whole conversation, 5 by nobody: showing 2 over 9 would hide that.
        assertEquals(listOf(9L), shown(vm).messages.map { it.id })
        assertTrue(vm.topics.performLoadOlder())
        assertEquals(listOf(2L, 5L, 9L), shown(vm).messages.map { it.id })
    }

    private val reaching = "limit=${ChatViewModel.REACH_PAGE}"

    @Test
    fun aReadingFurtherBackThanTheFirstPageIsReadBackTo() = runTest {
        serveTopics()
        on(latest, chat(message(90, "user", "새것"), active = 1).dropLast(1) + ""","has_more":true,"prev_cursor":90}""")
        on("GET /api/chat/messages?before=90&$reaching", page(message(60, "user", "가"), more = ""","has_more":true,"prev_cursor":60"""))
        on("GET /api/chat/messages?before=60&$reaching", page(message(40, "user", "나"), message(50, "user", "다"), more = ""","has_more":true,"prev_cursor":40"""))
        on(messagesOf(1), page(message(80, "user", "하나", 1), more = ""","has_more":true,"prev_cursor":80"""))
        on("GET /api/chat/topics/1/messages?$reaching&before=80", page(message(20, "user", "하나 앞", 1)))
        val vm = vm()
        vm.load()

        assertEquals(ChatReach.FOUND, vm.reach(50))
        assertEquals(listOf(40L, 50L, 60L, 90L), shown(vm).messages.map { it.id })
        assertEquals(ChatReach.GONE, vm.reach(55))

        vm.topics.performOpen(1)
        assertEquals(ChatReach.FOUND, vm.reach(20))
        assertEquals(listOf(20L, 80L), shown(vm).messages.map { it.id })
        // Nothing older is left, so a message that is not there is gone, and nothing more is asked.
        val before = asked.size
        assertEquals(ChatReach.GONE, vm.reach(10))
        assertEquals(before, asked.size)
    }

    private fun more(before: Long, hasNewer: Boolean = false) =
        ""","has_more":true,"prev_cursor":$before""" + if (hasNewer) ""","has_newer":true""" else ""

    /** Far enough back that reading everything in between would not do. */
    private suspend fun TestScope.farBack(): ChatViewModel {
        serveTopics()
        on(latest, chat(message(9000, "user", "새것"), active = 1).dropLast(1) + more(9000) + "}")
        on("GET /api/chat/messages?before=9000&$reaching", page(message(8000, "user", "가"), more = more(8000)))
        on("GET /api/chat/messages?before=8000&$reaching", page(message(7000, "user", "나"), more = more(7000)))
        val vm = vm()
        vm.load()
        return vm
    }

    @Test
    fun aReadingThousandsBackIsShownFromAroundIt() = runTest {
        val vm = farBack()
        on("GET /api/chat/messages?around=50&$reaching", page(message(40, "user", "앞"), message(50, "user", "여기"), message(60, "user", "뒤"), more = more(40, hasNewer = true)))
        val before = asked.size
        assertEquals(ChatReach.FOUND, vm.reach(50))
        assertEquals("three reads, however far back it is", 3, asked.size - before)
        assertEquals(listOf(40L, 50L, 60L), shown(vm).messages.map { it.id })
        assertTrue(shown(vm).hasNewer)

        // Reading on in both directions, over a failure, until it meets the newest messages.
        on("GET /api/chat/messages?before=40&limit=${ChatViewModel.CHAT_PAGE}", page(message(30, "user", "더 앞")))
        assertTrue(vm.topics.readPast(after = false))
        val next = "GET /api/chat/messages?after=60&limit=${ChatViewModel.CHAT_PAGE}"
        on(next, "down", code = 503)
        assertFalse(vm.topics.readPast(after = true))
        assertEquals(listOf(30L, 40L, 50L, 60L), shown(vm).messages.map { it.id })
        assertTrue(shown(vm).newerError != null && !shown(vm).isLoadingNewer)
        on(next, page(message(6999, "user", "사이"), message(7000, "user", "나")))
        assertTrue(vm.topics.readPast(after = true))
        assertEquals(listOf(30L, 40L, 50L, 60L, 6999L, 7000L, 8000L, 9000L), shown(vm).messages.map { it.id })
        assertFalse(shown(vm).hasNewer || shown(vm).hasOlder)
    }

    @Test
    fun theNewestMessagesAreStillThereBehindAFarReading() = runTest {
        val vm = farBack()
        on("GET /api/chat/messages?around=50&$reaching", page(message(50, "user", "여기"), more = more(50, hasNewer = true)))
        assertEquals(ChatReach.FOUND, vm.reach(50))
        vm.topics.leavePast()
        assertEquals(listOf(7000L, 8000L, 9000L), shown(vm).messages.map { it.id })

        on("GET /api/chat/messages?before=7000&$reaching", page(more = more(7000)))
        // Gone, or not for this person any more: the end, and nothing else in its place.
        on("GET /api/chat/messages?around=49&$reaching", "message not found", code = 404)
        on("GET /api/chat/messages?around=48&$reaching", "down", code = 503)
        assertEquals(ChatReach.GONE, vm.reach(49))
        assertEquals(ChatReach.MISSED, vm.reach(48))
        assertEquals(listOf(7000L, 8000L, 9000L), shown(vm).messages.map { it.id })

        // Another place on screen starts at its own newest messages.
        assertEquals(ChatReach.FOUND, vm.reach(50))
        on(messagesOf(1), page(message(80, "user", "하나", 1)))
        vm.topics.performOpen(1)
        assertEquals(listOf(80L), shown(vm).messages.map { it.id })
    }

    @Test
    fun aReadingThatCannotBeReadIsKeptForTheNextVisit() = runTest {
        serveTopics()
        on(messagesOf(1), page(message(80, "user", "하나", 1), more = ""","has_more":true,"prev_cursor":80"""))
        val older = "GET /api/chat/topics/1/messages?$reaching&before=80"
        on(older, "down", code = 503)
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        assertEquals(ChatReach.MISSED, vm.reach(20))
        assertEquals(listOf(80L), shown(vm).messages.map { it.id })

        vm.topics.memory(1, vm.scrollMemory).missed = ChatScrollAnchor(20, 7)
        vm.keepReading()
        val again = vm()
        again.load()
        assertEquals(ChatScrollAnchor(20, 7), again.topics.memory(1, again.scrollMemory).anchor)
        on(older, page(message(20, "user", "하나 앞", 1)))
        // The conversation's own page brought 2, and between it and 80 is what nobody has read.
        assertEquals(listOf(80L), shown(again).messages.map { it.id })
        assertEquals(ChatReach.FOUND, again.reach(20))
    }

    @Test
    fun readingTheTopicAgainDoesNotStrandAPageBeingRead() = runTest {
        serveTopics()
        on(messagesOf(1), page(message(80, "user", "하나", 1), more = ""","has_more":true,"prev_cursor":80"""))
        answers[messagesOf(1) + "&before=80"] =
            ArrayDeque(listOf(MockResponse().setBody(page(message(20, "user", "하나 앞", 1))).setBodyDelay(300, java.util.concurrent.TimeUnit.MILLISECONDS)))
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        val older = launch(start = CoroutineStart.UNDISPATCHED) { vm.topics.performLoadOlder() }
        on("GET /api/chat?after=3", chat(active = 1, rev = 2))
        vm.load()
        older.join()

        assertFalse(shown(vm).isLoadingOlder)
        assertEquals(listOf(20L, 80L), shown(vm).messages.map { it.id })
    }

    @Test
    fun sendingInATopicNamesItAndAOneOffGoesToTheGeneralConversation() = runTest {
        serveTopics()
        on(
            send,
            """{"message":${message(10, "user", "가", 1)},"send":{"client_key":"k","state":"sent","replayed":false}}""",
            """{"message":${message(11, "user", "나")},"send":{"client_key":"k","state":"sent","replayed":false}}""",
        )
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        vm.editDraft("가")
        assertTrue(vm.performSendingDraft())
        vm.editDraft("나")
        assertTrue(vm.performSendingDraft(topicId = 0))

        val (first, second) = bodies(send)
        assertEquals("1", first.text("topic_id"))
        assertNull(second.text("topic_id"))
        assertNotEquals(first.text("client_key"), second.text("client_key"))
        assertEquals(listOf(2L, 10L), shown(vm).messages.map { it.id })
        assertEquals("", vm.draft.value.text)
    }

    @Test
    fun aLostAnswerIsRetriedWithTheSameKeyAcrossARestart() = runTest {
        serveTopics()
        on(send, "upstream", code = 502)
        val first = vm()
        first.load()
        first.editDraft("중요한 말")
        assertFalse(first.performSendingDraft())

        val again = vm()
        again.load()
        assertEquals("중요한 말", again.draft.value.text)
        again.performSendingDraft()
        again.editDraft("중요한 말!")
        again.performSendingDraft()

        val keys = bodies(send).map { it.text("client_key") }
        assertEquals(keys[0], keys[1])
        assertNotEquals(keys[1], keys[2])
    }

    @Test
    fun theSameWordsAfterASendOrAfterClearingAreANewMessage() = runTest {
        serveTopics()
        on(send, """{"message":${message(10, "user", "응")},"send":{"state":"sent"}}""")
        val vm = vm()
        vm.load()
        repeat(2) {
            vm.editDraft("응")
            vm.performSendingDraft()
        }
        on(send, "upstream", code = 504)
        vm.editDraft("응")
        vm.performSendingDraft()
        vm.editDraft("")
        vm.editDraft("응")
        vm.performSendingDraft()
        assertEquals(4, bodies(send).map { it.text("client_key") }.toSet().size)
    }

    @Test
    fun anUnconfirmedMessageIsAskedAboutWithItsOwnKey() = runTest {
        serveTopics()
        val held = """{"id":"q1","content":"둘까","queued_at":1,"state":"unconfirmed"}"""
        on(
            send,
            """{"queued":$held,"send":{"state":"unconfirmed"}}""",
            """{"message":${message(10, "user", "둘까")},"send":{"state":"sent","replayed":true}}""",
        )
        val vm = vm()
        vm.load()
        vm.editDraft("둘까")
        assertTrue(vm.performSendingDraft())
        assertTrue(vm.state.value.queued!!.isUnconfirmed)
        assertFalse(vm.state.value.canSend)

        vm.performRecheckQueued()

        val (a, b) = bodies(send)
        assertEquals(a, b)
        assertNull(vm.state.value.queued)
        assertEquals(10L, vm.state.value.messages.last().id)
    }

    @Test
    fun anUnconfirmedAnswerWithNothingToShowKeepsTheWords() = runTest {
        serveTopics()
        on(send, """{"send":{"state":"unconfirmed"}}""", """{"send":{"state":"canceled"}}""")
        val vm = vm()
        vm.load()
        vm.editDraft("말")
        assertFalse(vm.performSendingDraft())
        assertEquals(ChatError.UNCONFIRMED, vm.state.value.error)
        assertFalse(vm.performSendingDraft())
        assertEquals(ChatError.CANCELED, vm.state.value.error)
        assertFalse(vm.performSendingDraft())

        assertEquals("말", vm.draft.value.text)
        val keys = bodies(send).map { it.text("client_key") }
        assertEquals(keys[0], keys[1])
        assertNotEquals(keys[1], keys[2])
    }

    @Test
    fun aRefusedSendKeepsTheWordsAndTheTopic() = runTest {
        serveTopics()
        refuse(send, 409, "topic_not_active")
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        vm.editDraft("아직")
        assertFalse(vm.performSendingDraft())

        assertEquals(ChatError.TOPIC_NOT_ACTIVE, vm.state.value.error)
        assertEquals("아직", vm.draft.value.text)
        assertEquals(1L, vm.topics.state.value.topicId)
    }

    private fun file(id: String) = ChatAttachment(id, "$id.png", "png", 10, "h$id")

    private val gone = """{"error":"첨부를 찾을 수 없습니다.","code":"attachments_gone","attachment_ids":["old"]}"""

    @Test
    fun anExpiredFileIsNamedAndTheRestOfTheDraftStaysAcrossARestart() = runTest {
        serveTopics()
        on(send, gone, code = 404)
        val first = vm()
        first.load()
        first.topics.performOpen(1)
        first.editDraft("사진 두 장")
        first.topics.editComposer(1) { it.copy(attachments = listOf(file("old"), file("new"))) }
        assertFalse(first.performSendingDraft())
        assertEquals(ChatError.ATTACHMENT_GONE, first.state.value.error)

        val vm = vm()
        vm.load()
        assertEquals("사진 두 장", vm.draft.value.text)
        assertEquals(listOf("old" to true, "new" to false), vm.state.value.attachments.map { it.id to it.gone })
        // It is not asked for again until the person has dealt with it.
        assertFalse(vm.performSendingDraft())
        assertEquals(1, bodies(send).size)

        on("DELETE /api/chat/attachments/old", "", code = 404)
        vm.performRemoveAttachment("old")
        on(send, """{"message":${message(10, "user", "사진 두 장", 1)},"send":{"client_key":"k","state":"sent","replayed":false}}""")
        assertTrue(vm.performSendingDraft())
        val (refused, sent) = bodies(send)
        assertEquals("[\"new\"]", sent["attachment_ids"].toString())
        assertNotEquals(refused.text("client_key"), sent.text("client_key"))
        assertEquals(emptyList<ChatAttachment>(), vm.state.value.attachments)
    }

    @Test
    fun anExpiredFileOnANoteOrARegistrationIsNamedToo() = runTest {
        serveTopics()
        on("POST /api/chat/topics/2/notes", gone, code = 404)
        on(create, gone, code = 404)
        val vm = vm()
        vm.load()
        vm.topics.performOpen(2)
        vm.editDraft("메모")
        vm.topics.editComposer(2) { it.copy(attachments = listOf(file("old"), file("new"))) }
        vm.topics.openRegister(lifts = true)
        assertFalse(vm.topics.performRegister())
        assertEquals(listOf(true, false), vm.topics.state.value.register?.attachments?.map { it.gone })
        assertEquals(listOf(true, false), vm.state.value.attachments.map { it.gone })
        assertFalse(vm.topics.performRegister())
        assertEquals(1, bodies(create).size)

        vm.topics.cancelRegister()
        vm.topics.editComposer(2) { it.copy(attachments = listOf(file("old"), file("new"))) }
        assertFalse(vm.topics.performAddNote())
        assertEquals(ChatTopicError.ATTACHMENT_GONE, vm.topics.state.value.error)
        assertEquals("메모", vm.draft.value.text)
        assertEquals(listOf(true, false), vm.state.value.attachments.map { it.gone })
    }

    @Test
    fun draftsArePerTopicAndPerConversation() = runTest {
        serveTopics()
        val vm = vm()
        vm.load()
        vm.editDraft("일반 초안")
        vm.topics.performOpen(2)
        assertEquals("", vm.draft.value.text)
        vm.editDraft("둘 메모")
        vm.topics.performOpen(0)
        assertEquals("일반 초안", vm.draft.value.text)
        vm.topics.performOpen(2)

        val back = vm()
        back.load()
        assertEquals(2L, back.topics.state.value.topicId)
        assertEquals("둘 메모", back.draft.value.text)

        on("GET /api/chat?after=3", chat(conversation = 8))
        on(latest, chat(conversation = 8))
        back.load()
        assertEquals(0L, back.topics.state.value.topicId)
        assertEquals("", back.draft.value.text)
    }

    @Test
    fun registeringFromTheComposerEmptiesItOnlyOnceSaved() = runTest {
        serveTopics()
        on(create, "upstream", code = 502)
        val vm = vm()
        vm.load()
        vm.editDraft("나중에 볼 것")
        vm.topics.openRegister(lifts = true, front = true)
        assertFalse(vm.topics.performRegister())
        assertEquals("나중에 볼 것", vm.draft.value.text)
        assertEquals("나중에 볼 것", vm.topics.state.value.register?.note)

        on(create, topic(4, "waiting"), code = 201)
        assertTrue(vm.topics.performRegister())

        val (a, b) = bodies(create)
        assertEquals(a, b)
        assertEquals("true", b.text("front"))
        assertEquals("", vm.draft.value.text)
        assertNull(vm.topics.state.value.register)
        assertEquals(0L, vm.topics.state.value.topicId)
    }

    @Test
    fun cancellingARegistrationLeavesTheComposerAlone() = runTest {
        serveTopics()
        val vm = vm()
        vm.load()
        vm.editDraft("쓰던 말")
        vm.topics.openRegister(lifts = true)
        vm.topics.cancelRegister()
        assertEquals("쓰던 말", vm.draft.value.text)
        assertNull(vm.topics.state.value.register)
        assertTrue(asked.none { it.first == create })
    }

    @Test
    fun aSheetClosedOverASaveComesBackOnlyIfTheSaveFails() = runTest {
        serveTopics()
        answers[create] = ArrayDeque(listOf(MockResponse().setResponseCode(502).setBodyDelay(200, java.util.concurrent.TimeUnit.MILLISECONDS).setBody("upstream")))
        val vm = vm()
        vm.load()
        vm.topics.openRegister()
        vm.topics.editRegister { it.copy(title = "지킬 제목") }
        val saving = launch(start = CoroutineStart.UNDISPATCHED) { vm.topics.performRegister() }
        vm.topics.cancelRegister()
        assertNull(vm.topics.state.value.register)
        saving.join()
        assertEquals("지킬 제목", vm.topics.state.value.register?.title)
        assertEquals(ChatTopicError.UNREACHABLE.message, vm.topics.state.value.registerError)
    }

    @Test
    fun aNoteStaysWithTheTopicAndOutOfTheConversation() = runTest {
        serveTopics()
        val note = "POST /api/chat/topics/2/notes"
        on(note, topic(2, "waiting", 3), code = 201)
        val vm = vm()
        vm.load()
        vm.topics.performOpen(2)
        vm.editDraft("참고")
        assertTrue(vm.topics.performAddNote())
        assertEquals("참고", bodies(note).single().text("content"))
        assertEquals("", vm.draft.value.text)
        assertTrue(asked.none { it.first == send })
    }

    @Test
    fun startingATopicAsksAboutTheActiveOneAndAFailureChangesNothing() = runTest {
        serveTopics()
        val activate = "POST /api/chat/topics/2/activate"
        refuse(activate, 409, "topic_active_changed")
        val vm = vm()
        vm.load()
        vm.topics.requestActivate(2)
        assertEquals(1L, vm.topics.state.value.switching?.activeId)
        assertTrue(bodies(activate).isEmpty())
        vm.topics.cancelSwitch()

        assertFalse(vm.topics.performActivate(2, 1, "held"))
        assertEquals(ChatTopicError.ACTIVE_CHANGED, vm.topics.state.value.error)
        assertEquals(1L, vm.topics.state.value.status?.activeId)
        assertEquals(0L, vm.topics.state.value.topicId)

        on(activate, topic(2, "active", 3))
        on("GET /api/chat/topics/2", topic(2, "active", 3))
        on(topics, list(topic(2, "active", 3), topic(3, "waiting"), topic(1, "held", 2)))
        assertTrue(vm.topics.performActivate(2, 1, "held"))
        assertEquals("1", bodies(activate).last().text("expected_active_id"))
        assertEquals("held", bodies(activate).last().text("resolution"))
        assertEquals(2L, vm.topics.state.value.topicId)
        assertEquals(ChatComposes.MESSAGE, vm.topics.state.value.composes)
    }

    private fun linked(id: Long, state: String, vararg tasks: String) = topic(id, state).replace(
        """"tasks":[]""",
        """"tasks":[${tasks.joinToString(",") { """{"task_id":"$it","title":"일 $it","source":"user"}""" }}]""",
    )

    private fun links(vm: ChatViewModel) = vm.topics.state.value.topics.associate { t -> t.id to t.tasks.map { it.taskId } }

    @Test
    fun aTaskIsLinkedToSeveralTopicsAndMovingOneKeepsTheOthers() = runTest {
        serveTopics()
        on(topics, list(linked(1, "active", "t1"), linked(2, "waiting", "t1"), linked(3, "waiting")))
        on("GET /api/chat/topics/1", linked(1, "active", "t1"))
        val move = "PUT /api/chat/topics/3/tasks/t1"
        on(move, linked(3, "waiting", "t1"))
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        on(topics, list(linked(1, "active"), linked(2, "waiting", "t1"), linked(3, "waiting", "t1")))
        on("GET /api/chat/topics/1", linked(1, "active"))

        assertTrue(vm.topics.performMoveTask(1, 3, "t1"))

        assertEquals("1", bodies(move).single().text("from_topic_id"))
        assertEquals(mapOf(1L to emptyList(), 2L to listOf("t1"), 3L to listOf("t1")), links(vm))
        assertEquals(emptyList<ChatTopicTask>(), vm.topics.state.value.topic?.tasks)
        assertEquals(1L, vm.topics.state.value.topicId)
        assertEquals(listOf(move), asked.map { it.first }.filterNot { it.startsWith("GET") })
    }

    @Test
    fun aMoveThatFailsLeavesTheLinkWhereItWas() = runTest {
        serveTopics()
        on(topics, list(linked(1, "active", "t1"), linked(2, "waiting")))
        on("GET /api/chat/topics/1", linked(1, "active", "t1"))
        val move = "PUT /api/chat/topics/2/tasks/t1"
        on(move, "down", code = 502)
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)

        assertFalse(vm.topics.performMoveTask(1, 2, "t1"))
        assertEquals(ChatTopicError.UNREACHABLE, vm.topics.state.value.error)
        assertEquals(mapOf(1L to listOf("t1"), 2L to emptyList()), links(vm))

        // Another device moved it first: what is there now is shown.
        refuse(move, 409, "topic_task_moved")
        on(topics, list(linked(1, "active"), linked(2, "waiting")))
        on("GET /api/chat/topics/1", linked(1, "active"))
        assertFalse(vm.topics.performMoveTask(1, 2, "t1"))
        assertEquals(ChatTopicError.TASK_MOVED, vm.topics.state.value.error)
        assertEquals(mapOf(1L to emptyList(), 2L to emptyList<String>()), links(vm))
        assertEquals(emptyList<ChatTopicTask>(), vm.topics.state.value.topic?.tasks)
    }

    @Test
    fun aTaskWaitingForAReviewIsCountedOnItsTopics() {
        val tasks = ChatTasksUiState(
            tasks = listOf(ChatTask(id = "t1", status = ChatTaskStatus.REVIEW), ChatTask(id = "t2", status = ChatTaskStatus.RUNNING)),
        )
        val topic = ChatTopic(id = 1, tasks = listOf(ChatTopicTask("t1"), ChatTopicTask("t2"), ChatTopicTask("gone")))
        assertEquals(setOf("t1"), tasks.reviews)
        assertEquals(1, topic.reviewsWaiting(tasks.reviews))
        assertEquals(0, ChatTopic(id = 2).reviewsWaiting(tasks.reviews))
    }

    @Test
    fun aStaleOrderIsPutBackAndReadAgain() = runTest {
        serveTopics()
        val order = "PUT /api/chat/topics/order"
        refuse(order, 409, "topic_order_changed")
        val vm = vm()
        vm.load()
        val reads = asked.count { it.first == topics }
        assertFalse(vm.topics.performMove(3, -1))
        assertEquals("""{"ids":[3,2]}""", asked.last { it.first == order }.second)
        assertEquals(listOf(2L, 3L), vm.topics.state.value.waiting.map { it.id })
        assertEquals(reads + 1, asked.count { it.first == topics })
        assertEquals(ChatTopicError.ORDER_CHANGED, vm.topics.state.value.error)
    }

    @Test
    fun theTopicListIsReadAgainOnlyWhenItMoved() = runTest {
        serveTopics()
        on("GET /api/chat?after=3", chat(active = 1, rev = 1), chat(active = 1, rev = 2))
        val vm = vm()
        vm.load()
        vm.load()
        assertEquals(1, asked.count { it.first == topics })
        vm.load()
        assertEquals(2, asked.count { it.first == topics })
    }

    @Test
    fun aMessageWaitingElsewhereHoldsTheComposerWithoutShowingHere() = runTest {
        serveTopics()
        on(latest, chat(message(2, "user", "하나", 1), active = 1, queued = """{"id":"q","content":"일반","queued_at":1}"""))
        val vm = vm()
        vm.load()
        vm.topics.performOpen(1)
        val here = shown(vm)
        assertNull(here.queued)
        assertTrue(here.waitsElsewhere)
        assertFalse(here.canSend)
        assertFalse(here.canArchive)
    }

    @Test
    fun whatIsNewToReadIsPerTopic() = runTest {
        serveTopics()
        val vm = vm()
        vm.load()
        assertTrue(vm.topics.state.value.unread.isEmpty())
        on(topics, list(topic(1, "active", 2), topic(2, "waiting", 9), topic(3, "waiting")))
        on("GET /api/chat?after=3", chat(active = 1, rev = 2))
        vm.load()
        assertEquals(setOf(2L), vm.topics.state.value.unread)
        on("GET /api/chat/topics/2", topic(2, "waiting", 9))
        vm.topics.performOpen(2)
        assertTrue(vm.topics.state.value.unread.isEmpty())
    }

    @Test
    fun onlyAWaitingTopicIsOfferedNext() {
        val status = ChatTopicStatus()
        val held = ChatTopic(1, state = ChatTopic.HELD)
        val waiting = ChatTopic(2)
        assertNull(ChatTopicsUiState(status = status, topics = listOf(held)).next)
        assertEquals(waiting, ChatTopicsUiState(status = status, topics = listOf(held, waiting)).next)
        assertNull(ChatTopicsUiState(status = status.copy(activeId = 9), topics = listOf(waiting)).next)
    }

    @Test
    fun anUnreadableBookIsAnEmptyOne() {
        assertEquals(ChatTopicBook(), decodeChatTopicBook("{broken"))
        val book = ChatTopicBook(topicId = 3, shelf = ChatShelf.ARCHIVE, composers = mapOf(3L to ChatComposerSave("글")))
        assertEquals(book, decodeChatTopicBook(encodeChatTopicBook(book)))
    }
}
