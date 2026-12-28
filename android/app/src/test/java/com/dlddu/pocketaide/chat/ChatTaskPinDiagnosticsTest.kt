package com.dlddu.pocketaide.chat

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException
import java.util.Base64

// 진단은 지켜보기만 한다: 고정이 어디서 어긋났는지 적되, 고정의 동작도 저장된
// 값도 바꾸지 않고, 기록이 실패해도 고정은 그대로 된다.
@OptIn(ExperimentalCoroutinesApi::class)
class ChatTaskPinDiagnosticsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val server = MockWebServer()
    private var now = 1_800_000_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private class Recorded : ChatTaskPinDiagnostics {
        val events = mutableListOf<ChatTaskPinEvent>()

        override fun record(event: ChatTaskPinEvent) {
            events += event
        }

        fun of(kind: String) = events.filter { it.kind == kind }
    }

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { now })
    }

    private fun task(id: String, status: String = "running") = ChatTask(id = id, title = "작업 $id", status = status)

    private fun ids(vararg raw: String) = raw.map(::chatTaskPinDigest).sorted()

    private suspend fun ChatViewModel.read(sessionId: String, vararg ids: String, status: String = "running") {
        server.enqueue(
            MockResponse().setBody(
                """{"session_id":"$sessionId","tasks":[""" +
                    ids.joinToString(",") { """{"id":"$it","title":"작업 $it","status":"$status"}""" } +
                    """],"counts":{},"truncated":false}""",
            ),
        )
        loadTasks()
    }

    // ── 조작·쓰기 ───────────────────────────────────────────────────────────

    // 신고된 모양: 여럿을 고정했는데 하나만 남는다. 오래된 목록을 쥔 다른
    // 뷰모델이 쓰면, 쓰기 직전의 저장값과 쓴 값이 함께 남아 무엇을 누가
    // 떨어뜨렸는지 보인다. 덮어쓰기 자체는 고치지 않는다.
    @Test
    fun aStaleViewModelWritingOverFourPinsLeavesTheEvidence() = runTest {
        val store = InMemoryChatTaskPinStore()
        val log = Recorded()
        val stale = ChatViewModel(api(), store, pinDiagnostics = log)
        stale.read("cx1", "t1", "t2", "t3", "t4")
        val current = ChatViewModel(api(), store, pinDiagnostics = log)
        current.read("cx1", "t1", "t2", "t3", "t4")
        listOf("t1", "t2", "t3", "t4").forEach { current.toggleTaskPin(task(it)) }

        stale.toggleTaskPin(task("t1"))

        assertEquals("계측은 동작을 바꾸지 않는다", setOf("t1"), store.load("cx1"))
        val tap = log.of("pin_toggled").last()
        assertEquals("그 뷰모델은 아무것도 고정되지 않은 줄 알았다", emptyList<String>(), tap.before)
        val write = log.of("store_write").last()
        assertEquals("toggle_task_pin", write.source)
        assertEquals("pin", write.action)
        assertEquals(chatTaskPinDigest("t1"), write.target)
        assertEquals(ids("t1", "t2", "t3", "t4"), write.before)
        assertEquals(ids("t1"), write.after)
        assertEquals(ids("t1"), write.stored)
        assertEquals(true, write.ok)
        assertNotEquals("두 뷰모델이 구분된다", log.of("store_write").first().vm, write.vm)

        current.read("cx1", "t1", "t2", "t3", "t4")
        val shown = log.of("list_refreshed").last()
        assertEquals("저장값", ids("t1"), shown.stored)
        assertEquals("화면이 쥔 값", ids("t1", "t2", "t3", "t4"), shown.shown)
    }

    @Test
    fun quickSuccessiveTapsEachStartFromTheLastOnesResult() = runTest {
        val store = InMemoryChatTaskPinStore()
        val log = Recorded()
        val vm = ChatViewModel(api(), store, pinDiagnostics = log)
        vm.read("cx1", "t1", "t2", "t3")

        listOf("t1", "t2", "t3", "t2").forEach { vm.toggleTaskPin(task(it)) }

        assertEquals(setOf("t1", "t3"), store.load("cx1"))
        val writes = log.of("store_write")
        assertEquals(listOf("pin", "pin", "pin", "unpin"), writes.map { it.action })
        writes.zipWithNext { earlier, later -> assertEquals(earlier.stored, later.before) }
    }

    @Test
    fun theSessionsAWritePushesOutAreNamed() {
        var book = ChatTaskPinBook()
        repeat(ChatTaskPinBook.MAX_SESSIONS) { book = book.with("cx$it", setOf("t$it")) }
        val store = InMemoryChatTaskPinStore(book)
        val log = Recorded()

        ChatTaskPinProbe(store, log).toggle("new", "t", emptySet(), setOf("t")) { store.save("new", setOf("t")) }

        assertEquals(ids("cx0"), log.of("store_write").single().evicted)
    }

    // ── 재시작·복원·세션 교체 ───────────────────────────────────────────────

    @Test
    fun aRestartRecordsANewViewModelAndWhatItReadBack() = runTest {
        val store = InMemoryChatTaskPinStore()
        val log = Recorded()
        ChatViewModel(api(), store, pinDiagnostics = log).apply {
            read("cx1", "t1", "t2")
            toggleTaskPin(task("t1"))
            toggleTaskPin(task("t2"))
        }
        val before = log.events.size

        val restarted = ChatViewModel(api(), store, pinDiagnostics = log)
        restarted.pinProbe.screenEntered(restarted.tasks.value)
        restarted.read("cx1", "t1", "t2")

        val after = log.events.drop(before)
        assertEquals(
            listOf("view_model_created", "screen_entered", "store_read", "session_changed", "list_refreshed"),
            after.map { it.kind },
        )
        assertEquals("초기값은 비어 있다", emptyList<String>(), after.first().after)
        val read = after[2]
        assertEquals(true, read.ok)
        assertEquals(ids("t1", "t2"), read.after)
        assertEquals(read.after, after.last().shown)
        assertEquals("한 번의 생애는 한 식별자", 1, after.map { it.vm }.toSet().size)
    }

    // 매니저가 다시 만들어지면 새 세션의 고정은 비어 있다. 여전히 목록에 있는데
    // 표시만 사라진 작업을 이름으로 남긴다 — 앱이 다시 떠서 이전 세션을 모를
    // 때도 마찬가지다.
    @Test
    fun aNewSessionNamesTheTasksStillListedWithoutTheirPin() = runTest {
        val store = InMemoryChatTaskPinStore()
        store.save("cx2", setOf("t1"))
        val log = Recorded()
        val vm = ChatViewModel(api(), store, pinDiagnostics = log)
        vm.read("cx1", "t1", "t2", "t3")
        listOf("t1", "t2", "t3").forEach { vm.toggleTaskPin(task(it)) }

        vm.read("cx2", "t1", "t2")

        val moved = log.of("session_changed").last()
        assertEquals(chatTaskPinDigest("cx1"), moved.previousSession)
        assertEquals(chatTaskPinDigest("cx2"), moved.session)
        assertEquals(ids("t1", "t2", "t3"), moved.before)
        assertEquals(ids("t1"), moved.after)
        assertEquals(ids("t2"), moved.carried)
        assertEquals("세션별 저장은 그대로다", setOf("t1", "t2", "t3"), store.load("cx1"))

        val restarted = ChatViewModel(api(), store, pinDiagnostics = log)
        restarted.read("cx2", "t1", "t2")
        val again = log.of("session_changed").last()
        assertNull(again.previousSession)
        assertNull("모르는 것을 없다고 적지 않는다", again.before)
        assertEquals(ids("t2"), again.carried)
    }

    @Test
    fun leavingTheScreenForGoodIsRecorded() {
        val log = Recorded()
        val owner = ViewModelStore()
        ViewModelProvider(
            owner,
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T =
                    ChatViewModel(api(), pinDiagnostics = log) as T
            },
        )[ChatViewModel::class.java]

        owner.clear()

        assertEquals(listOf("view_model_created", "view_model_cleared"), log.events.map { it.kind })
    }

    // ── 필터·일시적 누락 ────────────────────────────────────────────────────

    @Test
    fun hiddenAndMissingRowsAreToldApartFromLostPins() = runTest {
        val store = InMemoryChatTaskPinStore()
        store.save("cx1", setOf("t1", "t2"))
        val log = Recorded()
        val vm = ChatViewModel(api(), store, pinDiagnostics = log)
        vm.read("cx1", "t1", status = "completed")
        assertEquals("목록이 빠뜨린 작업", ids("t2"), log.of("list_refreshed").last().absent)

        vm.narrowTasks(ChatTaskFilter(hideFinished = true))

        val narrowed = log.of("list_refreshed").last()
        assertEquals("narrow_tasks", narrowed.source)
        assertEquals("필터가 가린 작업", ids("t1"), narrowed.hidden)
        assertEquals(ids("t1", "t2"), narrowed.stored)
        assertEquals(narrowed.stored, narrowed.shown)
        assertEquals(setOf("t1", "t2"), store.load("cx1"))
    }

    @Test
    fun aPollThatChangedNothingAboutThePinsWritesNothing() = runTest {
        val log = Recorded()
        val vm = ChatViewModel(api(), InMemoryChatTaskPinStore(), pinDiagnostics = log)
        vm.read("cx1", "t1")
        val seen = log.events.size

        repeat(3) { vm.read("cx1", "t1", "t$it") }
        assertEquals(seen, log.events.size)

        repeat(2) {
            server.enqueue(MockResponse().setResponseCode(503))
            vm.loadTasks()
        }
        assertEquals("읽지 못한 목록은 한 번만 적는다", 1, log.of("list_unavailable").size)
        vm.read("cx1", "t1")
        assertEquals("돌아온 목록은 다시 적는다", "list_refreshed", log.events.last().kind)
    }

    // ── 고정에 영향을 주지 않는다 ───────────────────────────────────────────

    @Test
    fun aRecorderThatThrowsLeavesThePinsWorking() = runTest {
        val store = InMemoryChatTaskPinStore()
        val broken = object : ChatTaskPinDiagnostics {
            override fun record(event: ChatTaskPinEvent) = error("진단이 고장났다")
        }
        val vm = ChatViewModel(api(), store, pinDiagnostics = broken)
        vm.read("cx1", "t1", "t2")
        vm.toggleTaskPin(task("t1"))
        vm.narrowTasks(ChatTaskFilter(status = "running"))
        vm.read("cx1", "t1", "t2")

        assertEquals(setOf("t1"), vm.tasks.value.pinned)
        assertEquals(setOf("t1"), store.load("cx1"))
        assertNull(vm.tasks.value.error)
    }

    @Test
    fun aStoreThatCannotBeInspectedStillSavesOnce() {
        var saves = 0
        val store = object : ChatTaskPinStore {
            override fun load(sessionId: String): Set<String> = emptySet()
            override fun save(sessionId: String, taskIds: Set<String>) {
                saves++
            }
            override fun inspect(): ChatTaskPinReading = error("읽을 수 없다")
        }

        ChatTaskPinProbe(store, Recorded()).toggle("cx1", "t1", emptySet(), setOf("t1")) { store.save("cx1", setOf("t1")) }

        assertEquals(1, saves)
    }

    @Test
    fun aFailedSaveIsRecordedAndStillReachesTheCaller() {
        val log = Recorded()
        try {
            ChatTaskPinProbe(InMemoryChatTaskPinStore(), log)
                .toggle("cx1", "t1", emptySet(), setOf("t1")) { throw IllegalStateException("디스크") }
            fail("저장 실패를 삼켰다")
        } catch (e: IllegalStateException) {
            assertEquals("디스크", e.message)
        }
        val write = log.of("store_write").single()
        assertEquals(false, write.ok)
        assertEquals("error", write.reason)
    }

    @Test
    fun theReasonForAnEmptyReadingIsKept() {
        assertEquals("missing", readChatTaskPins { null }.problem)
        assertTrue("쓴 적이 없는 것은 읽기 실패가 아니다", readChatTaskPins { null }.readable)
        assertEquals("unreadable", readChatTaskPins { "{" }.problem)
        assertEquals("error", readChatTaskPins { error("디스크") }.problem)
        assertFalse(readChatTaskPins { "{" }.readable)
        val whole = readChatTaskPins { encodeChatTaskPins(ChatTaskPinBook().with("cx1", setOf("t1"))) }
        assertNull(whole.problem)
        assertEquals(setOf("t1"), whole.book.pins("cx1"))
    }

    // ── 기기 안의 기록 ──────────────────────────────────────────────────────

    private fun journal() = ChatTaskPinJournal(folder.root, clock = { now })

    private fun event(at: Long = now) = ChatTaskPinEvent("aaaaaaaa", "list_refreshed", at = at, process = "cccccccc", stored = emptyList())

    private fun journalFile(): File = folder.root.listFiles()!!.single { it.name.endsWith(".jsonl") }

    @Test
    fun theJournalOutlivesTheProcessAndNumbersOn() {
        journal().apply { repeat(3) { append("a", event()) } }

        val reopened = journal()
        assertEquals(listOf(1L, 2L, 3L), reopened.pending("a", 50).map { it.seq })
        assertEquals("「없음」과 「모름」이 살아남는다", emptyList<String>(), reopened.pending("a", 1).single().stored)
        assertNull(reopened.pending("a", 1).single().shown)
        reopened.delivered("a", 3)

        val again = journal()
        assertEquals(emptyList<ChatTaskPinEvent>(), again.pending("a", 50))
        again.append("a", event())
        assertEquals("다 보낸 뒤에도 번호를 되쓰지 않는다", 4L, again.pending("a", 50).single().seq)
    }

    @Test
    fun aLineCutShortByACrashCostsOnlyItself() {
        journal().append("a", event())
        journalFile().appendText("""{"vm":"aaaa""")

        val reopened = journal()
        reopened.append("a", event())

        assertEquals(listOf(1L, 2L), reopened.pending("a", 50).map { it.seq })
        assertEquals(listOf(1L, 2L), journal().pending("a", 50).map { it.seq })
    }

    @Test
    fun aJournalThatLostItsHeaderNeverReusesANumber() {
        journal().append("a", event())
        journalFile().writeText("깨진 파일")

        val reopened = journal()
        reopened.append("a", event())

        assertTrue(reopened.pending("a", 1).single().seq >= now)
    }

    @Test
    fun expiredEventsAreDroppedForEveryAccount() {
        journal().apply {
            append("a", event())
            append("b", event())
            append("b", event(at = now + 1))
        }
        now += ChatTaskPinJournal.RETENTION_MILLIS

        val reopened = journal()
        reopened.prune()

        assertEquals(0, reopened.pending("a", 50).size)
        assertEquals("30일이 안 된 것은 남는다", listOf(2L), reopened.pending("b", 50).map { it.seq })
        assertEquals("디스크에서도 지워졌다", listOf(2L), journal().pending("b", 50).map { it.seq })
    }

    @Test
    fun aPhoneThatStaysOfflineKeepsTheNewest() {
        val journal = journal()
        repeat(ChatTaskPinJournal.MAX_EVENTS + 1) { journal.append("a", event()) }

        val kept = journal.pending("a", Int.MAX_VALUE)
        assertTrue(kept.size <= ChatTaskPinJournal.MAX_EVENTS)
        assertEquals(ChatTaskPinJournal.MAX_EVENTS + 1L, kept.last().seq)
    }

    // ── 전달 ────────────────────────────────────────────────────────────────

    @Test
    fun aFailedDeliveryIsRetriedInOrderAndNothingIsLost() = runTest {
        val sent = mutableListOf<List<ChatTaskPinEvent>>()
        var offline = true
        val recorder = StoredChatTaskPinDiagnostics(
            journal(), { "a" },
            {
                if (offline) throw ApiException.Transport(IOException("끊김"))
                sent += it
            },
            backgroundScope, { now },
        )
        repeat(StoredChatTaskPinDiagnostics.BATCH + 5) { recorder.record(event(at = 0)) }
        advanceTimeBy(StoredChatTaskPinDiagnostics.SETTLE_MILLIS + 1)
        assertEquals(55, journal().pending("a", 100).size)

        offline = false
        advanceTimeBy(StoredChatTaskPinDiagnostics.FIRST_RETRY_MILLIS + 1)

        assertEquals(listOf(50, 5), sent.map { it.size })
        assertEquals((1L..55L).toList(), sent.flatten().map { it.seq })
        assertEquals("시각은 전달이 아니라 기록의 시각", setOf(now), sent.flatten().map { it.at }.toSet())
        assertEquals(1, sent.flatten().map { it.process }.toSet().size)
        assertEquals(0, journal().pending("a", 100).size)
    }

    // 한 기기를 두 계정이 쓰면, 앞 계정의 기록은 뒤 계정의 로그인으로 나가지
    // 않고 자기 계정이 돌아올 때까지 기다린다.
    @Test
    fun oneAccountsHistoryIsNeverSentAsAnother() = runTest {
        val sent = mutableListOf<Pair<String?, ChatTaskPinEvent>>()
        var account: String? = "a"
        var offline = true
        val recorder = StoredChatTaskPinDiagnostics(
            journal(), { account },
            { batch ->
                if (offline) throw ApiException.Transport(IOException("끊김"))
                batch.forEach { sent += account to it }
            },
            backgroundScope, { now },
        )
        recorder.record(event())
        runCurrent()
        account = "b"
        recorder.record(event())
        runCurrent()
        offline = false
        advanceTimeBy(StoredChatTaskPinDiagnostics.FIRST_RETRY_MILLIS * 2)

        assertEquals(listOf("b"), sent.map { it.first })
        assertEquals(1, journal().pending("a", 50).size)
        assertNotEquals("이력의 이름도 계정마다 다르다", journal().pending("a", 1).single().install, sent.single().second.install)

        account = "a"
        recorder.record(event())
        advanceTimeBy(StoredChatTaskPinDiagnostics.FIRST_RETRY_MILLIS)
        assertEquals(listOf("b", "a", "a"), sent.map { it.first })
    }

    // 백엔드 chat.TaskPinEvent 와 맞춘 모양. 작업·세션 식별자는 요약값으로만
    // 나가고 제목은 어디에도 없다.
    @Test
    fun whatLeavesThePhoneIsDigestsInTheAgreedShape() = runTest {
        val log = Recorded()
        val vm = ChatViewModel(api(), InMemoryChatTaskPinStore(), pinDiagnostics = log)
        vm.read("cx1", "plugin-marketplace-monitor-risk-based-review")
        vm.toggleTaskPin(task("plugin-marketplace-monitor-risk-based-review"))
        server.takeRequest()
        server.enqueue(MockResponse().setBody("""{"kept":1,"dropped":0}"""))

        api().postChatTaskPinEvents(log.events)

        val request = server.takeRequest()
        assertEquals("/api/chat/task-pin-diagnostics", request.path)
        val body = request.body.readUtf8()
        listOf("plugin-marketplace", "cx1", "작업").forEach { assertFalse("$it 이 나갔다", body.contains(it)) }
        val write = Json.parseToJsonElement(body).jsonObject["events"]!!.jsonArray.map { it.jsonObject }
            .single { it["kind"].toString() == "\"store_write\"" }
        assertEquals(
            setOf(
                "vm", "kind", "install", "seq", "at", "process", "source", "action", "target", "session",
                "before", "after", "stored", "evicted", "ok", "truncated",
            ),
            write.keys,
        )
        assertTrue(write["target"].toString().matches(Regex("\"[0-9a-f]{12}\"")))
        assertTrue(write["vm"].toString().matches(Regex("\"[0-9a-f]{8}\"")))
    }

    // `printf %s t1 | sha256sum | cut -c1-12` — 조회하는 사람이 작업 ID 로 찾는 길.
    @Test
    fun theDigestIsTheOneAReaderCanCompute() {
        assertEquals("628b49d96dcd", chatTaskPinDigest("t1"))
    }

    @Test
    fun theOwnerComesFromTheTokenAndAnythingElseIsNobody() {
        fun token(claims: String) =
            "h." + Base64.getUrlEncoder().withoutPadding().encodeToString(claims.encodeToByteArray()) + ".s"

        assertEquals("https://idp|alice", chatTaskPinOwner(token("""{"iss":"https://idp","sub":"alice"}""")))
        assertNotEquals(
            chatTaskPinOwner(token("""{"iss":"https://idp","sub":"alice"}""")),
            chatTaskPinOwner(token("""{"iss":"https://idp","sub":"bob"}""")),
        )
        listOf(null, "", "access", "a.b.c", token("""{"iss":"https://idp"}""")).forEach { assertNull(chatTaskPinOwner(it)) }
    }
}
