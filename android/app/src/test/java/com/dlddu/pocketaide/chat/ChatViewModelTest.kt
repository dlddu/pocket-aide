package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class ChatViewModelTest {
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

    // What a first read asks for: one page of the conversation, never all of it
    // (PRD-AI채팅.AC1, 2026-11-28 개정).
    private val firstPage = "/api/chat?limit=${ChatViewModel.CHAT_PAGE}"

    private fun message(id: Long, role: String, content: String) =
        """{"id":$id,"role":"$role","content":"$content","created_at":1}"""

    private fun chatJson(
        messages: String = "",
        pending: String = "null",
        queued: String = "null",
        page: String = "",
        sessionId: String = "cx1",
    ) =
        """{"conversation":{"id":7,"title":"첫 질문","created_at":1,"updated_at":2,"session_id":"$sessionId"},""" +
            """"messages":[$messages],"pending":$pending,"queued":$queued$page}"""

    /** The part of a newest-page answer that says the conversation goes on before it. */
    private fun older(prevCursor: Long) = ""","has_more":true,"prev_cursor":$prevCursor"""

    private fun pageJson(messages: String = "", page: String = "") =
        """{"messages":[$messages]$page}"""

    @Test
    fun loadShowsTheConversation() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "안녕") + "," + message(2, "assistant", "네"))))

        vm.load()

        assertEquals(firstPage, server.takeRequest().path)
        val state = vm.state.value
        assertTrue(state.hasLoaded)
        assertEquals("첫 질문", state.conversation?.title)
        assertEquals(listOf(true, false), state.messages.map { it.isMine })
        assertFalse(state.isReplying)
        assertTrue(state.canRefresh)
    }

    // PRD-1 AC1 (2026-11-27 개정): after the first read a poll asks only for
    // what came after the newest message it has, repeats the last ETag, and a
    // 304 leaves the screen as it was.
    @Test
    fun pollsReadOnlyNewerMessagesAndHonourNotModified() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        assertEquals(firstPage, server.takeRequest().path)

        server.enqueue(MockResponse().setHeader("ETag", "\"e1\"").setBody(chatJson(message(2, "assistant", "답"))))
        vm.load()
        val incremental = server.takeRequest()
        assertEquals("/api/chat?after=1", incremental.path)
        assertNull(incremental.getHeader("If-None-Match"))
        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })

        server.enqueue(MockResponse().setResponseCode(304).setHeader("ETag", "\"e1\""))
        vm.load()
        val conditional = server.takeRequest()
        assertEquals("/api/chat?after=2", conditional.path)
        assertEquals("\"e1\"", conditional.getHeader("If-None-Match"))
        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })
        assertNull(vm.state.value.error)
    }

    @Test
    fun aDifferentConversationIsReadInFull() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "옛 대화"))))
        vm.load()
        server.takeRequest()

        val other = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[${message(5, "user", "새 대화")}],"pending":null}"""
        server.enqueue(MockResponse().setBody(other))
        server.enqueue(MockResponse().setBody(other))
        vm.load()
        assertEquals("/api/chat?after=1", server.takeRequest().path)
        assertEquals(firstPage, server.takeRequest().path)
        assertEquals(8L, vm.state.value.conversation?.id)
        assertEquals(listOf("새 대화"), vm.state.value.messages.map { it.content })
    }

    @Test
    fun mergingKeepsEachMessageOnceInIdOrder() {
        val onScreen = listOf(ChatMessage(1, "user", "a"), ChatMessage(4, "user", "d"))
        val polled = listOf(ChatMessage(3, "assistant", "c"), ChatMessage(4, "user", "d"))
        assertEquals(listOf(1L, 3L, 4L), onScreen.merging(polled).map { it.id })
    }

    @Test
    fun sendPostsTrimmedContentAndWaitsForTheReply() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"message":${message(1, "user", "질문")}}"""))

        assertTrue(vm.performSend("  질문  "))

        val request = server.takeRequest()
        assertEquals("/api/chat/messages", request.path)
        assertEquals("""{"content":"질문"}""", request.body.readUtf8())
        val state = vm.state.value
        assertEquals(1, state.messages.size)
        assertTrue(state.isReplying)
        assertTrue(state.canSend)

        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        assertEquals("쓰는 중", vm.state.value.pending?.content)
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문") + "," + message(2, "assistant", "답"))))
        vm.load()
        assertNull(vm.state.value.pending)
        assertTrue(vm.state.value.canSend)
    }

    // PRD-1 AC1 (2026-11-09 개정): a message sent while a reply is in progress
    // is held instead of failing, and can be cancelled before it is sent.
    @Test
    fun sendWhileBusyQueuesInsteadOfFailing() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"queued":{"id":"q1","content":"다음","queued_at":5}}"""))

        assertTrue(vm.performSend("다음"))
        assertEquals("/api/chat/messages", server.takeRequest().path)
        assertEquals("다음", vm.state.value.queued?.content)
        assertEquals("q1", vm.state.value.queued?.id)
        assertFalse(vm.state.value.canSend)

        server.enqueue(MockResponse().setResponseCode(204))
        vm.performCancelQueued()

        val request = server.takeRequest()
        // The cancel names the message on screen, so one that arrives after
        // it went out cannot drop whatever took its place.
        assertEquals("/api/chat/queue?id=q1", request.path)
        assertEquals("DELETE", request.method)
        assertNull(vm.state.value.queued)
        assertTrue(vm.state.value.canSend)
    }

    @Test
    fun cancelQueuedSwallowsAlreadyDispatched() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"queued":{"id":"q1","content":"다음","queued_at":5}}"""))
        vm.performSend("다음")

        server.enqueue(MockResponse().setResponseCode(404).setBody("""{"error":"no message queued"}"""))
        vm.performCancelQueued()

        assertNull(vm.state.value.queued)
        assertNull(vm.state.value.error)
    }

    @Test
    fun busyAndUnreachableMapToMessages() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setResponseCode(409).setBody("""{"error":"a reply is still in progress"}"""))
        assertFalse(vm.performSend("질문"))
        assertEquals(ChatError.BUSY, vm.state.value.error)

        server.enqueue(MockResponse().setResponseCode(502).setBody("""{"error":"session platform unreachable"}"""))
        assertFalse(vm.performSend("질문"))
        assertEquals(ChatError.UNREACHABLE, vm.state.value.error)
        assertTrue(vm.state.value.messages.isEmpty())

        server.enqueue(
            MockResponse().setResponseCode(503)
                .setBody("""{"error":"all login slots are in use","code":"auth_pool_exhausted"}"""),
        )
        assertFalse(vm.performSend("질문"))
        assertEquals(ChatError.SLOTS_BUSY, vm.state.value.error)

        server.enqueue(MockResponse().setResponseCode(503).setBody("""{"error":"feature disabled on the session platform"}"""))
        assertFalse(vm.performSend("질문"))
        assertEquals(ChatError.UNREACHABLE, vm.state.value.error)
    }

    @Test
    fun refreshPluginsReportsWhatChanged() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "q") + "," + message(2, "assistant", "a"))))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setBody("""{"state":"ready","revision":"abc","added":["p--new"],"updated":[],"removed":["p--old"]}"""))

        vm.performRefreshPlugins()

        assertEquals("/api/chat/refresh-plugins", server.takeRequest().path)
        val notice = vm.state.value.notice
        assertNotNull(notice)
        assertTrue(notice!!.contains("추가 1") && notice.contains("삭제 1"))
        assertFalse(vm.state.value.isRefreshing)

        server.enqueue(MockResponse().setResponseCode(409).setBody("""{"error":"a reply is still in progress"}"""))
        vm.performRefreshPlugins()
        assertEquals(ChatError.BUSY, vm.state.value.error)
    }

    // PRD-AI채팅.AC1 (2026-11-28 개정): the button reads the way a poll does —
    // what came after the last read, merged into what is on screen — so a tap on
    // a long conversation costs one poll instead of the whole history.
    @Test
    fun syncPullsHistoryAddedInTheBackground() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()

        // The reply finished server-side while the tab wasn't polling — sync pulls it now.
        server.enqueue(MockResponse().setHeader("ETag", "\"e2\"").setBody(chatJson(message(2, "assistant", "답"))))
        assertTrue(vm.performSync())

        val incremental = server.takeRequest()
        assertEquals("/api/chat?after=1", incremental.path)
        val state = vm.state.value
        assertEquals(listOf("질문", "답"), state.messages.map { it.content })
        assertFalse(state.isSyncing)
        assertTrue(state.canSync)

        // The tag the button's own read answered with is kept, so the next read
        // can be told nothing changed.
        server.enqueue(MockResponse().setResponseCode(304).setHeader("ETag", "\"e2\""))
        assertTrue(vm.performSync())
        val conditional = server.takeRequest()
        assertEquals("/api/chat?after=2", conditional.path)
        assertEquals("\"e2\"", conditional.getHeader("If-None-Match"))
        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })
    }

    // 새 메시지가 0건이어도 답이 시작·끝나거나 대기 메시지가 생기면 응답 본문이
    // 달라져 ETag 도 달라진다 — 200 이 오고, 빈 `messages` 는 화면의 이력을
    // 지우지 않으면서 진행 상태만 갱신한다.
    @Test
    fun syncAppliesProgressChangesThatCarryNoNewMessages() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()
        assertFalse(vm.state.value.isReplying)

        // A reply started and a message was held behind it, both with nothing
        // new to show yet.
        server.enqueue(
            MockResponse().setHeader("ETag", "\"pending\"").setBody(
                chatJson(
                    pending = """{"content":"쓰는 중","started_at":9}""",
                    queued = """{"id":"q1","content":"다음","queued_at":9}""",
                ),
            ),
        )
        assertTrue(vm.performSync())

        assertEquals("/api/chat?after=1", server.takeRequest().path)
        assertEquals("쓰는 중", vm.state.value.pending?.content)
        assertEquals("q1", vm.state.value.queued?.id)
        assertEquals(listOf("질문"), vm.state.value.messages.map { it.content })
        // An empty delta does not move the cursor backwards either.
        server.enqueue(MockResponse().setResponseCode(304).setHeader("ETag", "\"pending\""))
        assertTrue(vm.performSync())
        assertEquals("/api/chat?after=1", server.takeRequest().path)
    }

    // 304 는 「지난 읽기 뒤로 바뀐 게 없다」는 뜻이므로 아무것도 적용하지
    // 않는다 — 빈 본문을 빈 목록으로 읽어 이력·진행 상태를 덮어쓰면 안 된다.
    @Test
    fun syncHonoursNotModifiedWithoutBlankingWhatIsOnScreen() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()
        server.enqueue(
            MockResponse().setHeader("ETag", "\"e1\"").setBody(
                chatJson(message(2, "assistant", "답"), pending = """{"content":"더 쓰는 중","started_at":9}"""),
            ),
        )
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setResponseCode(304).setHeader("ETag", "\"e1\""))
        assertTrue(vm.performSync())

        val conditional = server.takeRequest()
        assertEquals("/api/chat?after=2", conditional.path)
        assertEquals("\"e1\"", conditional.getHeader("If-None-Match"))
        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })
        assertEquals("더 쓰는 중", vm.state.value.pending?.content)
        assertNull(vm.state.value.error)
    }

    // 커서는 그 대화의 것이다 — 버튼이 받은 답이 다른 대화면 그 커서로는
    // 아무것도 말할 수 없으므로 전체를 받는 안전한 경로로 돌아간다.
    @Test
    fun syncFallsBackToAFullReadWhenTheConversationChanged() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "옛 대화"))))
        vm.load()
        server.takeRequest()

        val other = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[${message(5, "user", "새 대화")}],"pending":null,"queued":null}"""
        server.enqueue(MockResponse().setHeader("ETag", "\"other\"").setBody(other))
        server.enqueue(MockResponse().setBody(other))
        assertTrue(vm.performSync())

        assertEquals("/api/chat?after=1", server.takeRequest().path)
        val full = server.takeRequest()
        assertEquals(firstPage, full.path)
        assertNull(full.getHeader("If-None-Match"))
        assertEquals(8L, vm.state.value.conversation?.id)
        // 옛 대화의 메시지는 새 대화에 섞이지 않는다.
        assertEquals(listOf("새 대화"), vm.state.value.messages.map { it.content })
    }

    // 보낸 메시지는 서버가 준 id 로 화면에 붙지만 커서가 되지는 않는다 — 그
    // 사이 끝난 답이 더 작은 id 를 갖고 있으면 그 답을 건너뛰게 되기 때문이다.
    @Test
    fun syncAfterSendAsksFromTheServerCursorNotTheSentMessage() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(5, "assistant", "지난 답"))))
        vm.load()
        server.takeRequest()

        // 보내는 사이 서버에서는 답(6)이 끝나 있었고, 보낸 메시지는 8 을 받았다.
        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"message":${message(8, "user", "질문")}}"""))
        assertTrue(vm.performSend("질문"))
        server.takeRequest()
        assertEquals(listOf(5L, 8L), vm.state.value.messages.map { it.id })

        server.enqueue(
            MockResponse().setBody(
                chatJson(message(6, "assistant", "못 본 답") + "," + message(8, "user", "질문")),
            ),
        )
        assertTrue(vm.performSync())

        assertEquals("/api/chat?after=5", server.takeRequest().path)
        assertEquals(listOf(5L, 6L, 8L), vm.state.value.messages.map { it.id })
        assertEquals(listOf("지난 답", "못 본 답", "질문"), vm.state.value.messages.map { it.content })
    }

    // 폴링과 버튼이 겹치면 두 읽기가 함께 떠 있다. 늦게 도착한 앞 읽기의 답을
    // 적용하면 화면이 이미 지나온 상태로 되돌아가므로(끝난 답이 「쓰는 중」으로)
    // 그 답은 버린다 — 작업 패널의 taskReadSeq 와 같은 방식이다.
    @Test
    fun aSupersededReadDoesNotPutTheScreenBack() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        server.takeRequest()
        assertTrue(vm.state.value.isReplying)

        // 도착 순서가 아니라 **적용 순서**만 보게 한다: 먼저 닿은 읽기(버튼)의
        // 답을 뒤 읽기(폴링)가 적용될 때까지 붙잡아 둔다. 시간에 매달리지
        // 않으므로 러너가 느려도 같은 순서로 돈다.
        val firstArrived = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val arrivals = AtomicInteger()
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse =
                when (arrivals.incrementAndGet()) {
                    1 -> {
                        firstArrived.countDown()
                        releaseFirst.await(5, TimeUnit.SECONDS)
                        MockResponse().setHeader("ETag", "\"stale\"")
                            .setBody(chatJson(pending = """{"content":"쓰는 중","started_at":1}"""))
                    }
                    2 -> MockResponse().setHeader("ETag", "\"fresh\"").setBody(chatJson(message(2, "assistant", "답")))
                    else -> MockResponse().setResponseCode(304).setHeader("ETag", "\"fresh\"")
                }
        }

        val tapped = launch(start = CoroutineStart.UNDISPATCHED) { vm.performSync() }
        assertTrue("버튼의 읽기가 먼저 서버에 닿아야 한다", firstArrived.await(5, TimeUnit.SECONDS))
        vm.load()

        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })
        assertNull(vm.state.value.pending)

        releaseFirst.countDown()
        tapped.join()

        // 늦게 온 앞 읽기의 답은 닿을 곳이 없다 — 끝난 답이 「쓰는 중」으로
        // 돌아가지 않는다.
        assertEquals(listOf("질문", "답"), vm.state.value.messages.map { it.content })
        assertNull(vm.state.value.pending)
        assertFalse(vm.state.value.isSyncing)

        // 버려진 읽기의 ETag 도 남지 않는다 — 다음 읽기는 적용된 쪽의 것을 쓴다.
        server.takeRequest()
        server.takeRequest()
        vm.load()
        val next = server.takeRequest()
        assertEquals("/api/chat?after=2", next.path)
        assertEquals("\"fresh\"", next.getHeader("If-None-Match"))
    }

    // 버려진 읽기는 **아무 요청도 새로 시작하지 않는다**. 겹친 두 증분 읽기가
    // 모두 「대화가 바뀌었다」는 답을 받으면 둘 다 전체 조회로 폴백하려 하는데,
    // 전체 조회는 긴 대화에서 수 MB 다 — 최신 읽기의 한 번만 나가고, 뒤늦게
    // 풀린 구 읽기는 결과를 버리는 데 그치지 않고 요청 자체를 내지 않아야 한다.
    @Test
    fun aSupersededReadThatLandsOnAnotherConversationStartsNoFullRead() = runTest {
        val vm = ChatViewModel(api())
        // 초기 A 전체 읽기 — 아래 요청 셈과는 별도다.
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "옛 대화"))))
        vm.load()
        assertEquals(firstPage, server.takeRequest().path)

        val conversationB = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[${message(5, "user", "새 대화")}],"pending":null,"queued":null}"""
        val paths = CopyOnWriteArrayList<String>()
        val firstArrived = CountDownLatch(1)
        val releaseStale = CountDownLatch(1)
        val arrivals = AtomicInteger()
        // 어떤 요청이든 B 로 전환된 답을 준다. 먼저 닿은 읽기(버튼)의 답만
        // 최신 읽기가 B 전체를 끝낸 뒤로 미뤄, 도착이 아니라 **적용 순서**를
        // 고정한다 — 시간에 기대지 않는다.
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val n = arrivals.incrementAndGet()
                paths += request.path.orEmpty()
                if (n == 1) {
                    firstArrived.countDown()
                    releaseStale.await(5, TimeUnit.SECONDS)
                }
                return MockResponse().setBody(conversationB)
            }
        }

        val stale = launch(start = CoroutineStart.UNDISPATCHED) { vm.performSync() }
        assertTrue("구 읽기가 먼저 서버에 닿아야 한다", firstArrived.await(5, TimeUnit.SECONDS))
        // 최신 읽기: 같은 A 커서로 증분 → B 로 전환 → B 전체 1회.
        vm.load()

        assertEquals(8L, vm.state.value.conversation?.id)
        assertEquals(listOf("새 대화"), vm.state.value.messages.map { it.content })

        // 구 읽기가 끝까지 돌기를 기다린다 — 추가 요청을 냈다면 이 사이에 나간다.
        releaseStale.countDown()
        stale.join()

        assertEquals("두 증분 읽기는 같은 A 커서로 나간다", 2, paths.count { it == "/api/chat?after=1" })
        assertEquals("구 응답이 추가 전체 읽기를 시작했다", 1, paths.count { it == firstPage })
        assertEquals(3, paths.size)
        assertEquals(8L, vm.state.value.conversation?.id)
        assertEquals(listOf("새 대화"), vm.state.value.messages.map { it.content })
        assertNull(vm.state.value.pending)
        assertFalse(vm.state.value.isSyncing)
    }

    @Test
    fun syncFailureSurfacesAnErrorAndCanBeRetried() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setResponseCode(502))
        assertTrue(vm.performSync())
        assertEquals(ChatError.UNREACHABLE, vm.state.value.error)
        assertFalse(vm.state.value.isSyncing)
        assertTrue(vm.state.value.canSync)

        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "재시도"))))
        assertTrue(vm.performSync())
        assertNull(vm.state.value.error)
        assertEquals(listOf("재시도"), vm.state.value.messages.map { it.content })
    }

    @Test
    fun syncIsGuardedAgainstDuplicateDispatchAndAnEmptyConversation() = runTest {
        val vm = ChatViewModel(api())

        // Before the first load, there is nothing to sync yet.
        assertFalse(vm.state.value.canSync)
        assertFalse(vm.performSync())
        assertEquals(0, server.requestCount)

        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()

        // A rapid repeat tap while a sync is already in flight is a no-op.
        assertFalse(ChatUiState(hasLoaded = true, isSyncing = true).canSync)
    }

    @Test
    fun syncStaysAvailableWhileAReplyIsInProgress() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        server.takeRequest()
        assertTrue(vm.state.value.isReplying)
        assertTrue(vm.state.value.canSync)

        server.enqueue(MockResponse().setBody(chatJson(message(2, "assistant", "답"))))
        assertTrue(vm.performSync())
        assertNull(vm.state.value.pending)
        assertEquals(2, vm.state.value.messages.size)
    }

    @Test
    fun refreshNoticeWording() {
        assertEquals("스킬이 이미 최신이에요.", ChatViewModel.refreshNotice(ChatPluginRefresh(state = "ready")))
        assertEquals("이 대화에는 새로 받을 스킬이 없어요.", ChatViewModel.refreshNotice(ChatPluginRefresh(state = "unconfigured")))
    }

    /**
     * Holds the send's POST until it is let go, answering every GET at once.
     *
     * This is what makes the race deterministic instead of a matter of timing:
     * the POST is parked on the server's own thread, the poll runs and comes
     * back while it is parked, and only then is the POST answered. No sleeps,
     * no ordering by luck.
     */
    private class HeldSend(private val postBody: String, private val getBodies: List<String>) : Dispatcher() {
        val postArrived = CountDownLatch(1)
        val release = CountDownLatch(1)
        private val gets = AtomicInteger(0)
        val getPaths = CopyOnWriteArrayList<String>()

        override fun dispatch(request: RecordedRequest): MockResponse {
            if (request.method == "POST") {
                postArrived.countDown()
                release.await(5, TimeUnit.SECONDS)
                return MockResponse().setResponseCode(202).setBody(postBody)
            }
            getPaths += request.path ?: ""
            return MockResponse().setBody(getBodies[minOf(gets.getAndIncrement(), getBodies.lastIndex)])
        }
    }

    /**
     * Runs [block] while the send's POST is parked, then releases it and waits
     * for the send to finish. [block] is where the poll goes.
     */
    private suspend fun ChatViewModel.sendingWhile(
        held: HeldSend,
        content: String,
        block: suspend () -> Unit,
    ) = coroutineScope {
        val sending = launch(start = CoroutineStart.UNDISPATCHED) { performSend(content) }
        assertTrue("보내기의 POST 가 서버에 닿지 않았다", held.postArrived.await(5, TimeUnit.SECONDS))
        block()
        held.release.countDown()
        sending.join()
    }

    // PRD-AI채팅.AC1·완료 기준 5: the server stores the sent message before it
    // answers the send, so a poll can overtake that answer and come back with
    // the message already in it — and with the reply to it, which has a larger
    // id. The late answer must then add nothing: the message once, in id order,
    // the reply still after it, and no 「입력 중」 bubble put back under an
    // answer that has already arrived.
    @Test
    fun aLateSendAnswerDoesNotDuplicateReorderOrUndoTheFinishedReply() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "먼저"))))
        vm.load()
        server.takeRequest()

        // The poll, while the POST is parked, brings back the sent message (2)
        // and the finished reply to it (3) — with no reply in progress.
        val held = HeldSend(
            postBody = """{"message":${message(2, "user", "보낸 것")}}""",
            getBodies = listOf(
                chatJson(message(2, "user", "보낸 것") + "," + message(3, "assistant", "답")),
            ),
        )
        server.dispatcher = held

        vm.sendingWhile(held, "보낸 것") {
            vm.load()
            assertEquals(listOf(1L, 2L, 3L), vm.state.value.messages.map { it.id })
            assertNull("폴링이 끝난 답을 들고 왔는데 진행 중으로 보인다", vm.state.value.pending)
        }

        // The poll in the middle of the race is still the incremental read —
        // the race is not fixed by going back to reading the conversation whole
        // (PRD-AI채팅.AC1 2026-11-27·11-28 개정).
        assertEquals(listOf("/api/chat?after=1"), held.getPaths.toList())
        val state = vm.state.value
        // 진행 상태를 먼저 본다 — 목록과 따로 깨질 수 있는 사실이어서, 한쪽의
        // 실패가 다른 쪽을 가리지 않게 한다.
        assertNull("늦은 보내기 응답이 끝난 답 위에 「입력 중」을 다시 세웠다", state.pending)
        assertEquals("보낸 메시지가 한 번, id 오름차순이어야 한다", listOf(1L, 2L, 3L), state.messages.map { it.id })
        assertEquals(1, state.messages.count { it.id == 2L })
        assertEquals("답이 그대로 남아야 한다", "답", state.messages.last().content)
        assertFalse(state.isSending)
        assertNull(state.error)
    }

    // The same race one step earlier: the poll brings back only the sent
    // message, with no answer yet. Then the send's answer is still the only
    // word that an answer is coming, so the 「입력 중」 bubble stays — the
    // existing contract, unchanged.
    @Test
    fun aLateSendAnswerStillShowsTheReplyComingWhenNothingNewerWasRead() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "먼저"))))
        vm.load()
        server.takeRequest()

        val held = HeldSend(
            postBody = """{"message":${message(2, "user", "보낸 것")}}""",
            getBodies = listOf(chatJson(message(2, "user", "보낸 것"))),
        )
        server.dispatcher = held

        vm.sendingWhile(held, "보낸 것") { vm.load() }

        val state = vm.state.value
        assertEquals(listOf(1L, 2L), state.messages.map { it.id })
        assertTrue("아직 아무 답도 읽지 않았는데 「입력 중」이 사라졌다", state.isReplying)
    }

    // A conversation replaced under a send: the message that comes back belongs
    // to the conversation that has left, so it is not shown under the new one.
    @Test
    fun aLateSendAnswerFromAConversationTheScreenHasLeftIsDropped() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "옛 대화"))))
        vm.load()
        server.takeRequest()

        // Both GETs answer with another conversation, so load() starts its
        // newest page over on that one.
        val other = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[${message(5, "user", "새 대화")}],"pending":null}"""
        val held = HeldSend(
            postBody = """{"message":${message(2, "user", "옛 대화에 보낸 것")}}""",
            getBodies = listOf(other, other),
        )
        server.dispatcher = held

        vm.sendingWhile(held, "옛 대화에 보낸 것") { vm.load() }

        val state = vm.state.value
        assertEquals(8L, state.conversation?.id)
        assertEquals("옛 대화의 보낸 메시지가 새 대화에 섞였다", listOf(5L), state.messages.map { it.id })
        assertNull(state.pending)
    }

    // A message held for after the reply, answered late: by the time the answer
    // lands the poll has read past the turn that was in progress, so the server
    // has already said whether anything is still waiting. The late answer must
    // not put a waiting bubble back under the message's own sent bubble.
    @Test
    fun aLateQueuedAnswerDoesNotPutBackAMessageTheServerHasSent() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "먼저"), """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        server.takeRequest()
        assertTrue(vm.state.value.isReplying)

        // While the POST is parked the turn ends, the waiting message goes out
        // and the poll brings both back with nothing waiting any more.
        val held = HeldSend(
            postBody = """{"queued":{"id":"q1","content":"대기한 것","queued_at":2}}""",
            getBodies = listOf(
                chatJson(message(2, "assistant", "답") + "," + message(3, "user", "대기한 것")),
            ),
        )
        server.dispatcher = held

        vm.sendingWhile(held, "대기한 것") {
            vm.load()
            assertNull(vm.state.value.queued)
        }

        val state = vm.state.value
        assertEquals(listOf(1L, 2L, 3L), state.messages.map { it.id })
        assertNull("서버가 이미 보낸 메시지를 늦은 응답이 대기로 되돌렸다", state.queued)
        assertTrue(state.canSend)
    }

    // And with nothing read since the send, a queued answer is still the only
    // word there is — the existing contract, unchanged.
    @Test
    fun aQueuedAnswerStillShowsTheWaitingMessageWhenNothingWasReadSince() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "먼저"), """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        server.takeRequest()

        server.enqueue(
            MockResponse().setResponseCode(202)
                .setBody("""{"queued":{"id":"q1","content":"대기한 것","queued_at":2}}"""),
        )
        assertTrue(vm.performSend("대기한 것"))
        server.takeRequest()

        assertEquals("대기한 것", vm.state.value.queued?.content)
        assertFalse(vm.state.value.canSend)
    }

    // PRD-AI채팅.AC1 (2026-11-28 개정): entering the conversation reads one
    // page of it and says that there is more before it.
    @Test
    fun enteringReadsOnePageAndSaysTheConversationGoesOnBeforeIt() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(
            MockResponse().setBody(
                chatJson(message(11, "user", "열한째") + "," + message(12, "assistant", "열둘째"), page = older(11)),
            ),
        )

        vm.load()

        assertEquals(firstPage, server.takeRequest().path)
        val state = vm.state.value
        assertEquals(listOf(11L, 12L), state.messages.map { it.id })
        assertTrue(state.hasOlder)
        assertEquals(11L, state.olderCursor)
        assertTrue(state.canLoadOlder)
    }

    // A conversation whose first page is all of it offers no read back.
    @Test
    fun aConversationThatFitsInOnePageOffersNoReadBack() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "하나"))))

        vm.load()

        server.takeRequest()
        assertFalse(vm.state.value.hasOlder)
        assertFalse(vm.state.value.canLoadOlder)
        assertFalse(vm.performLoadOlder())
        assertEquals(0, server.requestCount - 1)
    }

    // AC2: the previous page is asked for by cursor and goes in front of what
    // is held, each message once and in order.
    @Test
    fun theOlderPageIsPrependedInOrder() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(11, "user", "열한째"), page = older(11))))
        vm.load()
        server.takeRequest()

        server.enqueue(
            MockResponse().setBody(
                pageJson(
                    message(9, "user", "아홉째") + "," + message(10, "assistant", "열째",),
                    page = older(9),
                ),
            ),
        )
        assertTrue(vm.performLoadOlder())

        assertEquals(
            "/api/chat/messages?before=11&limit=${ChatViewModel.CHAT_PAGE}",
            server.takeRequest().path,
        )
        val state = vm.state.value
        assertEquals(listOf(9L, 10L, 11L), state.messages.map { it.id })
        assertTrue(state.hasOlder)
        assertEquals(9L, state.olderCursor)
        assertFalse(state.isLoadingOlder)
    }

    // Reading back to the start of the conversation stops offering more.
    @Test
    fun readingBackToTheStartStopsOffering() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(3, "user", "셋째"), page = older(3))))
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setBody(pageJson(message(1, "user", "첫째") + "," + message(2, "assistant", "둘째"))))
        assertTrue(vm.performLoadOlder())
        server.takeRequest()

        assertEquals(listOf(1L, 2L, 3L), vm.state.value.messages.map { it.id })
        assertFalse(vm.state.value.hasOlder)
        assertEquals(0L, vm.state.value.olderCursor)
        assertFalse(vm.state.value.canLoadOlder)
    }

    // AC5: the same page read twice — the retry of a read whose answer never
    // arrived — leaves the conversation exactly once, in order.
    @Test
    fun aRetriedOlderPageDoesNotDuplicateOrReorder() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(11, "user", "열한째"), page = older(11))))
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setResponseCode(503))
        assertFalse(vm.performLoadOlder())
        val failed = server.takeRequest().path
        // The failure is the read's: the conversation and the cursor are as
        // they were, so the same tap retries the same page.
        assertEquals(listOf(11L), vm.state.value.messages.map { it.id })
        assertEquals(11L, vm.state.value.olderCursor)
        assertNotNull(vm.state.value.olderError)
        assertNull(vm.state.value.error)
        assertTrue(vm.state.value.canLoadOlder)

        server.enqueue(
            MockResponse().setBody(
                pageJson(message(9, "user", "아홉째") + "," + message(10, "assistant", "열째"), page = older(9)),
            ),
        )
        assertTrue(vm.performLoadOlder())
        // The retry is the same request — the cursor did not move while the
        // read was failing, so no message between the two can be skipped.
        assertEquals(failed, server.takeRequest().path)
        assertEquals(listOf(9L, 10L, 11L), vm.state.value.messages.map { it.id })
        assertNull(vm.state.value.olderError)

        // And a page that overlaps what is already held — the boundary message
        // coming down twice — leaves each id once, in order.
        server.enqueue(
            MockResponse().setBody(
                pageJson(message(8, "assistant", "여덟째") + "," + message(9, "user", "아홉째")),
            ),
        )
        assertTrue(vm.performLoadOlder())
        assertEquals("/api/chat/messages?before=9&limit=${ChatViewModel.CHAT_PAGE}", server.takeRequest().path)
        assertEquals(listOf(8L, 9L, 10L, 11L), vm.state.value.messages.map { it.id })
        assertFalse(vm.state.value.hasOlder)
    }

    // AC5: a reply landing while the past is being read keeps its place at the
    // end, and the page keeps its place at the front — no gap, nothing twice.
    @Test
    fun aMessageArrivingDuringAReadBackDoesNotDisturbTheOrder() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(11, "user", "열한째"), page = older(11))))
        vm.load()
        server.takeRequest()

        // The poll brings the reply in while the read back is on its way.
        server.enqueue(MockResponse().setBody(chatJson(message(12, "assistant", "열둘째"))))
        vm.load()
        assertEquals("/api/chat?after=11", server.takeRequest().path)
        // An increment says nothing about the far past, so it must not take
        // «이전 대화 더 보기» away.
        assertTrue(vm.state.value.hasOlder)
        assertEquals(11L, vm.state.value.olderCursor)

        server.enqueue(MockResponse().setBody(pageJson(message(10, "assistant", "열째"), page = older(10))))
        assertTrue(vm.performLoadOlder())
        server.takeRequest()

        assertEquals(listOf(10L, 11L, 12L), vm.state.value.messages.map { it.id })
    }

    // A second tap while the first page is still in the air reads nothing: a
    // read back is additive, so two of them would append the same page twice.
    @Test
    fun asecondTapWhileAPageIsInTheAirReadsNothing() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(11, "user", "열한째"), page = older(11))))
        vm.load()
        server.takeRequest()

        val release = CountDownLatch(1)
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                release.await(5, TimeUnit.SECONDS)
                return MockResponse().setBody(pageJson(message(10, "assistant", "열째")))
            }
        }
        val first = launch(start = CoroutineStart.UNDISPATCHED) { vm.performLoadOlder() }
        assertTrue(vm.state.value.isLoadingOlder)
        assertFalse(vm.state.value.canLoadOlder)
        assertFalse(vm.performLoadOlder())
        release.countDown()
        first.join()

        assertEquals(listOf(10L, 11L), vm.state.value.messages.map { it.id })
        assertEquals(2, server.requestCount)
    }

    // The conversation turning out to be another one starts over: the older
    // pages read belonged to the conversation that is no longer on screen.
    @Test
    fun aDifferentConversationDropsThePagesReadOfTheOldOne() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(11, "user", "옛 대화"), page = older(11))))
        vm.load()
        server.takeRequest()
        server.enqueue(MockResponse().setBody(pageJson(message(10, "assistant", "옛 대화의 앞"), page = older(10))))
        assertTrue(vm.performLoadOlder())
        server.takeRequest()
        assertEquals(2, vm.state.value.messages.size)

        val other = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[${message(5, "user", "새 대화")}],"pending":null}"""
        server.enqueue(MockResponse().setBody(other))
        server.enqueue(MockResponse().setBody(other))
        vm.load()
        server.takeRequest()
        server.takeRequest()

        val state = vm.state.value
        assertEquals(listOf(5L), state.messages.map { it.id })
        assertFalse(state.hasOlder)
        assertEquals(0L, state.olderCursor)
        assertNull(state.olderError)
    }

    // PRD-AI채팅.AC14: the unsent message is the view model's, so a trip to
    // another tab — which takes the screen out of composition — comes back to
    // it. Verbatim is the whole point: a line break the person typed is theirs.
    @Test
    fun theDraftIsKeptVerbatimAndClearedOnlyBySendingIt() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()

        vm.editDraft("첫 줄\n둘째 줄 ")
        assertEquals("첫 줄\n둘째 줄 ", vm.draft.value.text)
        assertEquals(7L, vm.draft.value.conversationId)

        // Re-reading the same conversation is what coming back to the tab does,
        // and it leaves the words alone.
        server.enqueue(MockResponse().setBody(chatJson(message(1, "assistant", "답"))))
        vm.load()
        server.takeRequest()
        assertEquals("첫 줄\n둘째 줄 ", vm.draft.value.text)

        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"message":${message(2, "user", "첫 줄")}}"""))
        assertTrue(vm.performSendingDraft())
        assertEquals("/api/chat/messages", server.takeRequest().path)
        assertEquals("", vm.draft.value.text)
    }

    @Test
    fun aFailedSendLeavesTheWordsToRetryAndEmptyingTheFieldSticks() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        server.takeRequest()

        vm.editDraft("보낼 말")
        server.enqueue(MockResponse().setResponseCode(503))
        assertFalse(vm.performSendingDraft())
        server.takeRequest()
        assertEquals("보낼 말", vm.draft.value.text)

        // Cleared by hand is a draft of nothing, not an absent draft — nothing
        // may put the old words back.
        vm.editDraft("")
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        assertEquals("", vm.draft.value.text)
    }

    @Test
    fun theDraftIsNotCarriedIntoAnotherConversation() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "옛 대화"))))
        vm.load()
        server.takeRequest()
        vm.editDraft("옛 대화에 쓰던 말")

        val other = """{"conversation":{"id":8,"title":"새","created_at":3,"updated_at":3},"messages":[],"pending":null}"""
        server.enqueue(MockResponse().setBody(other))
        server.enqueue(MockResponse().setBody(other))
        vm.load()

        assertEquals(8L, vm.state.value.conversation?.id)
        assertEquals("", vm.draft.value.text)
        assertEquals(8L, vm.draft.value.conversationId)
    }

    /**
     * Words typed before the first read have no conversation yet; the first one
     * read adopts them rather than throwing away what was already written.
     */
    @Test
    fun wordsWrittenBeforeTheConversationWasKnownAreAdoptedByIt() = runTest {
        val vm = ChatViewModel(api())
        vm.editDraft("먼저 쓴 말")
        assertNull(vm.draft.value.conversationId)

        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()

        assertEquals("먼저 쓴 말", vm.draft.value.text)
        assertEquals(7L, vm.draft.value.conversationId)
    }

    // PRD-AI채팅.AC14: holding the words and handing them back is not sending
    // them. Nothing but the person's own tap on 보내기 posts a message.
    @Test
    fun keepingAndRestoringTheDraftSendsNothing() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()
        vm.editDraft("보내지 않을 말")
        server.enqueue(MockResponse().setBody(chatJson()))
        vm.load()

        assertEquals("보내지 않을 말", vm.draft.value.text)
        assertEquals(2, server.requestCount)
        repeat(2) {
            val request = server.takeRequest()
            assertEquals("GET", request.method)
        }
    }

    // PRD-1 AC15: 아카이브는 확인창이 지목한 세션 하나를 보내고, 성공하면 대화를
    // 다시 읽는다 — 기록과 담당 세션은 그대로다.
    @Test
    fun archiveSendsTheConfirmedSessionAndKeepsTheConversation() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()
        assertTrue(vm.state.value.canArchive)
        assertEquals("cx1", vm.state.value.sessionId)

        server.enqueue(
            MockResponse().setBody(
                """{"session_id":"cx1","state":"snapshot","archived":true,""" +
                    """"checkpoint":{"createdAt":"2026-11-28T06:00:00Z","sizeBytes":2048}}""",
            ),
        )
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))

        assertTrue(vm.performArchive("cx1"))

        val archive = server.takeRequest()
        assertEquals("/api/chat/archive", archive.path)
        assertEquals("POST", archive.method)
        assertTrue(archive.body.readUtf8().contains(""""session_id":"cx1""""))
        // 성공 뒤 대화를 다시 읽는다.
        assertEquals("/api/chat?after=1", server.takeRequest().path)

        val state = vm.state.value
        assertFalse(state.isArchiving)
        assertNull(state.archiveError)
        assertNotNull(state.notice)
        assertTrue(state.notice!!.contains("아카이브됐어요"))
        // 반납된 것은 환경이고 대화가 아니라는 것을 말한다.
        assertTrue(state.notice!!.contains("복원"))
        assertEquals(listOf("질문"), state.messages.map { it.content })
        assertEquals("cx1", state.sessionId)
    }

    // 첫 메시지 전에는 맡은 세션이 없어 누를 수 없고, 아무것도 보내지 않는다.
    @Test
    fun archiveIsNotOfferedBeforeASessionAnswersTheConversation() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(sessionId = "")))
        vm.load()
        server.takeRequest()

        assertFalse(vm.state.value.canArchive)
        assertFalse(vm.performArchive(""))
        // 읽기 한 번뿐 — 아카이브는 호출되지 않았다.
        assertEquals(1, server.requestCount)
    }

    // 답이 진행 중이거나 대기 메시지가 있으면 서버도 받지 않으므로 앱도 보내지
    // 않는다 — 보내기가 방금 아카이브한 세션을 복원해 버린다.
    @Test
    fun archiveIsHeldWhileAReplyIsInProgressOrAMessageWaits() = runTest {
        val replying = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(pending = """{"content":"쓰는 중","started_at":1}""")))
        replying.load()
        server.takeRequest()
        assertFalse(replying.state.value.canArchive)
        assertFalse(replying.performArchive("cx1"))

        val waiting = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(queued = """{"id":"q1","content":"대기","queued_at":1}""")))
        waiting.load()
        server.takeRequest()
        assertFalse(waiting.state.value.canArchive)
        assertFalse(waiting.performArchive("cx1"))

        // 두 번의 읽기뿐 — 어느 쪽도 아카이브를 호출하지 않았다.
        assertEquals(2, server.requestCount)
    }

    // 확인창을 띄운 뒤 담당이 바뀌면 서버가 거부하고, 앱은 그 거부를 따로 말한
    // 뒤 담당 세션을 다시 읽는다.
    @Test
    fun archiveRefusedWhenAnotherSessionTookOverRereadsTheConversation() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()

        server.enqueue(
            MockResponse().setResponseCode(409)
                .setBody("""{"error":"another session answers this conversation now","code":"chat_archive_session_changed"}"""),
        )
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), sessionId = "cx2")))

        assertFalse(vm.performArchive("cx1"))

        assertEquals("/api/chat/archive", server.takeRequest().path)
        assertEquals("/api/chat?after=1", server.takeRequest().path)
        assertEquals(ChatArchiveError.SESSION_CHANGED, vm.state.value.archiveError)
        assertEquals("cx2", vm.state.value.sessionId)
        assertNull(vm.state.value.notice)
        assertEquals(listOf("질문"), vm.state.value.messages.map { it.content })

        vm.dismissArchiveError()
        assertNull(vm.state.value.archiveError)
    }

    // 거부마다 다른 말을 한다. 아카이브 꺼짐은 실패가 아니고(PRD-11 AC8), 로그인
    // 슬롯 소진은 그와 다른 503 이다.
    @Test
    fun archiveRefusalsAreToldApart() = runTest {
        data class Case(val status: Int, val body: String, val want: ChatArchiveError)
        val cases = listOf(
            Case(409, """{"code":"chat_archive_no_session"}""", ChatArchiveError.NO_SESSION),
            Case(409, """{"code":"chat_archive_queued"}""", ChatArchiveError.QUEUED),
            Case(409, """{"code":"chat_archive_busy"}""", ChatArchiveError.BUSY),
            Case(503, """{"code":"chat_archive_disabled"}""", ChatArchiveError.DISABLED),
            Case(503, """{"error":"auth pool exhausted","code":"auth_pool_exhausted"}""", ChatArchiveError.SLOTS_BUSY),
            Case(500, """{"error":"nope"}""", ChatArchiveError.FAILED),
        )
        for (case in cases) {
            val vm = ChatViewModel(api())
            server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
            vm.load()
            server.takeRequest()
            server.enqueue(MockResponse().setResponseCode(case.status).setBody(case.body))

            assertFalse(vm.performArchive("cx1"))
            server.takeRequest()

            assertEquals("${case.status} ${case.body}", case.want, vm.state.value.archiveError)
            assertNull(vm.state.value.notice)
        }
        // 꺼짐 안내는 손실을 시사하지 않는다.
        assertTrue(ChatArchiveError.DISABLED.message.contains("사라지지 않아요"))
    }

    // 세션이 이미 사라진 경우: 아카이브된 것은 없고 잃은 것도 없다 — 이력은
    // 남고, 담당 세션을 다시 읽는다.
    @Test
    fun archiveOfAGoneSessionKeepsTheHistoryAndRereads() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setResponseCode(404).setBody("""{"code":"chat_archive_session_gone"}"""))
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), sessionId = "")))

        assertFalse(vm.performArchive("cx1"))
        server.takeRequest()
        server.takeRequest()

        assertEquals(ChatArchiveError.GONE, vm.state.value.archiveError)
        assertEquals(listOf("질문"), vm.state.value.messages.map { it.content })
        // 맡은 세션이 없어졌으니 버튼도 다시 꺼진다 — 다음 메시지가 새로 연다.
        assertFalse(vm.state.value.canArchive)
    }

    // 플랫폼이 요청만 받고 레코드가 아직 아카이브로 읽히지 않을 때는 접수까지만
    // 말한다 — 환경이 이미 반납됐다고 주장하지 않는다.
    @Test
    fun archiveNotYetConfirmedSaysOnlyThatItWasAccepted() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()

        server.enqueue(MockResponse().setBody("""{"session_id":"cx1","archived":false}"""))
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))

        assertTrue(vm.performArchive("cx1"))
        server.takeRequest()
        server.takeRequest()

        val notice = vm.state.value.notice
        assertNotNull(notice)
        assertTrue(notice!!.contains("요청했어요"))
        assertFalse(notice.contains("아카이브됐어요"))
        assertNull(vm.state.value.archiveError)
    }

    // 연속 탭: 하나가 도는 동안 두 번째는 아무것도 보내지 않는다.
    @Test
    fun archiveDoesNotRunTwiceWhileOneIsInFlight() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.takeRequest()

        val arrived = CountDownLatch(1)
        val release = CountDownLatch(1)
        val archives = AtomicInteger()
        val paths = CopyOnWriteArrayList<String>()
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                paths.add(request.path ?: "")
                if (request.path == "/api/chat/archive") {
                    archives.incrementAndGet()
                    arrived.countDown()
                    release.await(5, TimeUnit.SECONDS)
                    return MockResponse().setBody("""{"session_id":"cx1","state":"snapshot","archived":true}""")
                }
                return MockResponse().setBody(chatJson(message(1, "user", "질문")))
            }
        }

        val first = launch(start = CoroutineStart.UNDISPATCHED) { vm.performArchive("cx1") }
        assertTrue("첫 아카이브가 서버에 닿아야 한다", arrived.await(5, TimeUnit.SECONDS))
        assertTrue(vm.state.value.isArchiving)

        // 도는 중의 두 번째 탭은 요청을 만들지 않는다.
        assertFalse(vm.performArchive("cx1"))

        release.countDown()
        first.join()

        assertEquals(1, archives.get())
        assertFalse(vm.state.value.isArchiving)
    }

    // PRD-1 AC17: 세션만 지운다 — 대화·대기 메시지·초안은 그대로다.
    @Test
    fun deleteSessionKeepsTheConversationAndTheWaitingMessage() = runTest {
        val vm = ChatViewModel(api())
        val waiting = """{"id":"q1","content":"대기","queued_at":1}"""
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"), queued = waiting)))
        vm.load()
        server.takeRequest()
        vm.editDraft("쓰던 말")
        assertTrue(vm.state.value.canDeleteSession)

        server.enqueue(MockResponse().setBody("""{"session_id":"cx1","already_gone":false}"""))
        server.enqueue(MockResponse().setBody(chatJson(queued = waiting, sessionId = "")))
        assertTrue(vm.performDeleteSession("cx1"))

        val request = server.takeRequest()
        assertEquals("/api/chat/delete-session", request.path)
        assertEquals("""{"session_id":"cx1"}""", request.body.readUtf8())
        assertEquals("/api/chat?after=1", server.takeRequest().path)
        val state = vm.state.value
        assertEquals(listOf("질문"), state.messages.map { it.content })
        assertEquals("대기", state.queued?.content)
        assertEquals("쓰던 말", vm.draft.value.text)
        assertEquals(ChatViewModel.SESSION_DELETED_NOTICE, state.notice)
        assertEquals("", state.sessionId)
        assertFalse(state.isDeletingSession)
        // 맡은 세션이 없으니 다시 누를 수 없다.
        assertFalse(state.canDeleteSession)
        assertFalse(vm.performDeleteSession("cx1"))
        assertEquals(3, server.requestCount)
    }

    @Test
    fun deleteSessionIsHeldWhileAReplyIsInProgress() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(pending = """{"content":"쓰는 중","started_at":1}""")))
        vm.load()
        assertFalse(vm.state.value.canDeleteSession)
        assertFalse(vm.performDeleteSession("cx1"))
        assertEquals(1, server.requestCount)
    }

    @Test
    fun deleteSessionRefusalsAreToldApartAndKeepTheConversation() = runTest {
        val cases = listOf(
            Triple(409, """{"code":"chat_delete_session_none"}""", ChatDeleteSessionError.NO_SESSION),
            Triple(409, """{"code":"chat_delete_session_changed"}""", ChatDeleteSessionError.SESSION_CHANGED),
            Triple(409, """{"code":"chat_delete_session_busy"}""", ChatDeleteSessionError.BUSY),
            Triple(502, """{"error":"down"}""", ChatDeleteSessionError.UNREACHABLE),
            Triple(500, """{"error":"nope"}""", ChatDeleteSessionError.FAILED),
        )
        for ((status, body, want) in cases) {
            val vm = ChatViewModel(api())
            server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
            vm.load()
            server.enqueue(MockResponse().setResponseCode(status).setBody(body))
            if (want.rereadsConversation) server.enqueue(MockResponse().setBody(chatJson(sessionId = "cx2")))

            assertFalse(vm.performDeleteSession("cx1"))
            assertEquals(want, vm.state.value.deleteSessionError)
            assertEquals(listOf("질문"), vm.state.value.messages.map { it.content })
            assertNull(vm.state.value.notice)
            if (want.rereadsConversation) assertEquals("cx2", vm.state.value.sessionId)
            vm.dismissDeleteSessionError()
            assertNull(vm.state.value.deleteSessionError)
        }
    }

    @Test
    fun deleteSessionSaysWhenItWasAlreadyGone() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(chatJson(message(1, "user", "질문"))))
        vm.load()
        server.enqueue(MockResponse().setBody("""{"session_id":"cx1","already_gone":true}"""))
        server.enqueue(MockResponse().setBody(chatJson(sessionId = "")))
        assertTrue(vm.performDeleteSession("cx1"))
        assertEquals(ChatViewModel.SESSION_GONE_NOTICE, vm.state.value.notice)
    }
}
