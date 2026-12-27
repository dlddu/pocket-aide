package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test
import java.time.Instant

// 고정은 이 기기의 메모다: 어느 요청에도 실리지 않고, 원장·백엔드·같은 계정의
// 다른 기기로 가지 않으며, 목록의 구성이 아니라 읽는 순서만 바꾼다. 아래 테스트는
// 그 세 가지를 각각 고정한다.
class ChatTaskPinsTest {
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

    private fun tasksJson(sessionId: String, vararg ids: String) =
        """{"session_id":"$sessionId","tasks":[""" +
            ids.joinToString(",") { """{"id":"$it","title":"작업 $it","status":"running"}""" } +
            """],"counts":{},"truncated":false}"""

    private fun task(id: String) = ChatTask(id = id, title = "작업 $id")

    // ── 핀 책 ───────────────────────────────────────────────────────────────

    @Test
    fun pinsAreKeptApartBySession() {
        val book = ChatTaskPinBook()
            .with("cx1", setOf("t1", "t2"))
            .with("cx2", setOf("t9"))

        assertEquals(setOf("t1", "t2"), book.pins("cx1"))
        assertEquals(setOf("t9"), book.pins("cx2"))
        assertEquals("한 번도 쓴 적 없는 세션은 없는 것이다", emptySet<String>(), book.pins("cx3"))
    }

    // 전부 풀린 세션은 행을 남기지 않는다 — 기억할 것이 없고, 빈 행이 핀을
    // 가진 세션의 자리를 가져가서는 안 된다.
    @Test
    fun aSessionPinnedDownToNothingKeepsNoRow() {
        val book = ChatTaskPinBook().with("cx1", setOf("t1")).with("cx1", emptySet())

        assertEquals(emptyList<ChatTaskSessionPins>(), book.sessions)
        assertEquals(emptySet<String>(), book.pins("cx1"))
    }

    // 세션을 많이 지나온 기기는 마지막으로 고정한 세션들을 남기고 가장 오래된
    // 것을 잊는다 — 무한히 자라지 않는다.
    @Test
    fun theOldestSessionIsForgottenRatherThanGrowingWithoutBound() {
        var book = ChatTaskPinBook()
        repeat(ChatTaskPinBook.MAX_SESSIONS + 5) { i -> book = book.with("cx$i", setOf("t$i")) }

        val newest = ChatTaskPinBook.MAX_SESSIONS + 4
        assertEquals(ChatTaskPinBook.MAX_SESSIONS, book.sessions.size)
        assertEquals("가장 최근에 고정한 세션이 맨 앞", "cx$newest", book.sessions.first().sessionId)
        assertEquals("가장 오래된 다섯은 잊혔다", emptySet<String>(), book.pins("cx0"))
        assertEquals(setOf("t$newest"), book.pins("cx$newest"))
    }

    // 다시 고정한 세션은 맨 앞으로 와서, 쓰는 중인 세션이 다른 세션들에 밀려
    // 잊히지 않는다.
    @Test
    fun pinningAgainMovesThatSessionToTheFront() {
        val book = ChatTaskPinBook()
            .with("cx1", setOf("t1"))
            .with("cx2", setOf("t2"))
            .with("cx1", setOf("t1", "t3"))

        assertEquals("cx1", book.sessions.first().sessionId)
        assertEquals(setOf("t1", "t3"), book.pins("cx1"))
        assertEquals("다른 세션은 그대로", setOf("t2"), book.pins("cx2"))
    }

    // ── 저장된 문서 ─────────────────────────────────────────────────────────

    @Test
    fun theBookSurvivesBeingWrittenAndReadBack() {
        val book = ChatTaskPinBook().with("cx1", setOf("t1", "t2"))

        assertEquals(book.pins("cx1"), decodeChatTaskPins(encodeChatTaskPins(book)).pins("cx1"))
    }

    // 이 빌드가 읽을 수 없는 문서는 던지지 않고 버린다: 고정은 목록 위의
    // 편의이므로 핀 없이 시작하는 것이 가장 정직한 최악이고, 설정 파일 때문에
    // 패널이 안 그려지면 사용자가 아직 할 수 있는 일까지 가린다.
    @Test
    fun anUnreadableDocumentStartsWithNoPinsInsteadOfThrowing() {
        assertEquals(emptyList<ChatTaskSessionPins>(), decodeChatTaskPins(null).sessions)
        assertEquals(emptyList<ChatTaskSessionPins>(), decodeChatTaskPins("").sessions)
        assertEquals(emptyList<ChatTaskSessionPins>(), decodeChatTaskPins("   ").sessions)
        assertEquals(emptyList<ChatTaskSessionPins>(), decodeChatTaskPins("{").sessions)
        assertEquals(emptyList<ChatTaskSessionPins>(), decodeChatTaskPins("""{"sessions":7}""").sessions)
    }

    // 뒤 버전이 더한 칸이 있는 문서도 이 빌드가 아는 만큼은 읽는다.
    @Test
    fun aDocumentWithFieldsThisBuildDoesNotKnowStillReads() {
        val stored = """{"sessions":[{"session_id":"cx1","task_ids":["t1"],"colour":"red"}],"nextThing":1}"""

        assertEquals(setOf("t1"), decodeChatTaskPins(stored).pins("cx1"))
    }

    // ── 순서 ────────────────────────────────────────────────────────────────

    // 고정은 순서일 뿐이다: 두 묶음은 각각 세션이 준 순서를 지키고, 무엇도
    // 더해지거나 빠지지 않는다.
    @Test
    fun pinnedRowsComeFirstAndNothingElseChanges() {
        val tasks = listOf(task("t1"), task("t2"), task("t3"), task("t4"))

        val ordered = chatTasksPinnedFirst(tasks, setOf("t3", "t1"))

        assertEquals(listOf("t1", "t3", "t2", "t4"), ordered.map { it.id })
        assertEquals("같은 작업들, 같은 개수", tasks.size, ordered.size)
        assertEquals(tasks.toSet(), ordered.toSet())
    }

    @Test
    fun withoutPinsTheListIsLeftAlone() {
        val tasks = listOf(task("t1"), task("t2"))

        assertEquals(tasks, chatTasksPinnedFirst(tasks, emptySet()))
    }

    // 목록에 없는 작업의 핀은 아무 일도 하지 않는다 — 필터가 걸러낸 줄이나
    // 원장에서 사라진 작업의 핀이 남아 있어도 목록이 멀쩡하다.
    @Test
    fun aPinForARowThatIsNotHereDoesNothing() {
        val tasks = listOf(task("t1"), task("t2"))

        assertEquals(tasks, chatTasksPinnedFirst(tasks, setOf("gone")))
        assertEquals(listOf("t2", "t1"), chatTasksPinnedFirst(tasks, setOf("t2", "gone")).map { it.id })
    }

    // ── 뷰모델 ──────────────────────────────────────────────────────────────

    // 고정은 기기의 저장소에만 쓰인다. 어떤 요청도 나가지 않는다 — 이 테스트가
    // 끝날 때 서버는 목록 조회 하나만 받았다.
    @Test
    fun pinningWritesOnlyToTheDeviceAndSendsNothing() = runTest {
        val store = InMemoryChatTaskPinStore()
        val vm = ChatViewModel(api(), store)
        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1", "t2")))
        vm.loadTasks()
        assertEquals("/api/chat/tasks", server.takeRequest().path)
        val readsSoFar = server.requestCount

        vm.toggleTaskPin(task("t2"))

        assertEquals(setOf("t2"), vm.tasks.value.pinned)
        assertEquals("기기에 적혔다", setOf("t2"), store.load("cx1"))
        assertEquals("고정으로 나가는 요청은 없다", readsSoFar, server.requestCount)

        vm.toggleTaskPin(task("t2"))

        assertEquals(emptySet<String>(), vm.tasks.value.pinned)
        assertEquals(emptySet<String>(), store.load("cx1"))
        assertEquals("해제도 마찬가지다", readsSoFar, server.requestCount)
    }

    // 패널이 아직 세션을 모르면 고정할 수 없다: 걸어 둘 세션이 없는 핀은 다시
    // 읽어 올 수 없어, 조용히 버려진 핀처럼 보인다.
    @Test
    fun aPinNeedsASessionToHangOn() {
        val store = InMemoryChatTaskPinStore()
        val vm = ChatViewModel(api(), store)

        vm.toggleTaskPin(task("t1"))

        assertEquals(emptySet<String>(), vm.tasks.value.pinned)
        assertEquals(emptySet<String>(), store.load(""))
    }

    // 다른 세션의 목록이 오면 그 세션의 핀을 읽는다 — 한 세션의 핀이 다른
    // 세션의 줄에 붙지 않는다.
    @Test
    fun anotherSessionBringsItsOwnPins() = runTest {
        val store = InMemoryChatTaskPinStore()
        store.save("cx2", setOf("t9"))
        val vm = ChatViewModel(api(), store)

        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1")))
        vm.loadTasks()
        vm.toggleTaskPin(task("t1"))
        assertEquals(setOf("t1"), vm.tasks.value.pinned)

        server.enqueue(MockResponse().setBody(tasksJson("cx2", "t9")))
        vm.loadTasks()

        assertEquals("cx2", vm.tasks.value.sessionId)
        assertEquals(setOf("t9"), vm.tasks.value.pinned)
        assertEquals("cx1 의 핀은 cx1 에 남아 있다", setOf("t1"), store.load("cx1"))
    }

    // 같은 세션을 다시 읽는 폴링은 설정을 되묻지 않는다 — 두 폴링 사이에 만든
    // 핀이 먼저 나간 조회의 답에 지워지지 않는다.
    @Test
    fun aPollForTheSameSessionDoesNotUndoAPinMadeMeanwhile() = runTest {
        val store = InMemoryChatTaskPinStore()
        val vm = ChatViewModel(api(), store)
        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1", "t2")))
        vm.loadTasks()

        vm.toggleTaskPin(task("t1"))
        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1", "t2")))
        vm.loadTasks()

        assertEquals(setOf("t1"), vm.tasks.value.pinned)
    }

    // 고정은 읽기가 아니므로 「마지막 갱신」을 움직이지 않고, 다음 읽기는 시각만
    // 새로 적을 뿐 고정을 지우지 않는다.
    @Test
    fun pinningAndTheReadTimeLeaveEachOtherAlone() = runTest {
        val first = Instant.parse("2026-12-24T01:00:00Z")
        val second = Instant.parse("2026-12-24T01:05:00Z")
        var read = first
        val vm = ChatViewModel(api(), InMemoryChatTaskPinStore(), clock = { read })
        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1", "t2")))
        vm.loadTasks()

        read = second
        vm.toggleTaskPin(task("t2"))
        assertEquals(first, vm.tasks.value.lastRefreshedAt)

        server.enqueue(MockResponse().setBody(tasksJson("cx1", "t1", "t2")))
        vm.loadTasks()
        assertEquals(second, vm.tasks.value.lastRefreshedAt)
        assertEquals(setOf("t2"), vm.tasks.value.pinned)
    }
}
