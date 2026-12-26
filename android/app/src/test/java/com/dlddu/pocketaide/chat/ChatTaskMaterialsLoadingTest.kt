package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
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
import java.util.concurrent.TimeUnit

// 검토 자료는 작업 상세와 **함께** 온다(PRD-AI채팅 AC10). 상세의 한 로딩
// 상태가 열릴 조건을 쥐고 있는 것이 이 상태값이므로, 여기서 세는 것은 **나간
// 요청**과 **그 상태값**이다.
//
// 상세가 보는 것은 하나다: 「이 작업의 자료에 **답**이 왔는가」 —
// `hasLoaded`(읽혔다) 또는 `error`(이유를 대며 거절당했다). 둘 중 아무것도
// 없으면 아직 읽는 중이고, 상세는 제목·기본 정보까지 포함해 **하나의** 로딩
// 상태다. 거절은 답이 아니므로 `hasLoaded` 를 올리지 않는다 — 올리면 다시
// 시도하는 동안 네 칸이 「없음」으로 그려져 **실패가 「검토할 것이 없다」로**
// 읽힌다.
//
// 어느 테스트도 운영 세션으로 나가지 않는다 — MockWebServer 가 받는다.
class ChatTaskMaterialsLoadingTest {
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

    private fun json(body: String) = MockResponse().setResponseCode(200)
        .setHeader("Content-Type", "application/json").setBody(body)

    /**
     * 그 작업의 자료 한 벌 — PR 한 줄만 든 가장 작은 답. 주소는 넣지 않는다:
     * 여기서 보는 것은 **어느 작업의 답이 언제 앉는가**이고, 그것은 번호 하나로
     * 충분히 가려진다.
     */
    private fun materials(taskId: String, pr: Int, through: Long = 3) = json(
        """{"task_id":"$taskId","session_id":"worker-1","artifacts":[""" +
            """{"ref":"pull/$pr","url":"","repo":"dlddu/pocket-aide",""" +
            """"number":$pr,"turn_id":2}],""" +
            """"tradeoffs":[],"decisions":[],"open":[],"tradeoffs_recorded":false,""" +
            """"decisions_recorded":false,"folded_through":$through,"truncated":false}""",
    )

    private fun task(id: String = "t1", turnsTotal: Long = 3) =
        ChatTask(id = id, title = "작업 $id", status = ChatTaskStatus.REVIEW, turnsTotal = turnsTotal)

    /** 나간 요청의 경로들. 무엇이 몇 번 나갔는지를 이것으로 센다. */
    private fun paths(): List<String> =
        (1..server.requestCount).mapNotNull { server.takeRequest(1, TimeUnit.SECONDS)?.path }

    // 작업을 열면 그 작업의 자료 라우트 하나만 나간다 — 이력 라우트는 닿지 않는다
    // (#425 의 지연 펼침은 그대로다). 같은 신호로 다시 열면 아무것도 나가지 않는다.
    @Test
    fun openingATaskReadsItsMaterialsOnceAndNoExchanges() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(materials("t1", 440))

        assertTrue("처음 열면 읽는다", vm.openTaskMaterials(task()))
        assertFalse("같은 신호로 다시 열면 읽지 않는다", vm.openTaskMaterials(task()))

        assertEquals(listOf("/api/chat/tasks/t1/materials"), paths())
        assertEquals("t1", vm.taskMaterials.value.taskId)
        assertTrue(vm.taskMaterials.value.hasLoaded)
        assertEquals(listOf(440), vm.taskMaterials.value.materials.artifacts.map { it.number })
        assertNull(vm.taskMaterials.value.error)
    }

    // 거절은 답이 아니다: 이유는 선 채로 `hasLoaded` 는 올라가지 않는다. 그래서
    // 다시 시도하는 동안 상세는 **같은 하나의** 로딩 상태로 돌아가고, 「검토할 것이
    // 없다」로 읽히는 빈 네 칸을 지나가지 않는다.
    @Test
    fun aRefusalIsNotAnAnswerSoARetryGoesBackToTheOneLoadingState() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setResponseCode(503))

        assertFalse(vm.openTaskMaterials(task()))

        val failed = vm.taskMaterials.value
        assertEquals(ChatTaskMaterialsError.UNREACHABLE, failed.error)
        assertFalse("거절은 읽힌 것이 아니다", failed.hasLoaded)
        assertFalse("그래서 「검토할 것이 없다」로 읽히지도 않는다", failed.isEmpty)
        assertFalse(failed.isLoading)

        // 다시 시도 — 닿기 전의 상태가 상세의 한 로딩 상태를 여는 조건이다.
        server.enqueue(materials("t1", 440).setBodyDelay(200, TimeUnit.MILLISECONDS))
        val retry = launch(start = CoroutineStart.UNDISPATCHED) {
            vm.performTaskMaterials("t1", ChatTaskHistorySignal.of(task()))
        }
        val reading = vm.taskMaterials.value
        assertTrue(reading.isLoading)
        assertFalse("아직 답이 없다", reading.hasLoaded)
        assertNull("지난 이유를 들고 있지도 않다", reading.error)
        retry.join()

        assertTrue(vm.taskMaterials.value.hasLoaded)
        assertEquals(listOf(440), vm.taskMaterials.value.materials.artifacts.map { it.number })
    }

    // 턴이 도착해 다시 읽는 것은 **보고 있던 상세를 거두는 일이 아니다**: 읽은
    // 적 있다는 사실과 화면에 있는 자료가 그대로 남아, 상세가 로딩 상태로
    // 되돌아가지 않는다.
    @Test
    fun aRereadDoesNotTakeTheDetailBackToLoading() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(materials("t1", 440))
        assertTrue(vm.openTaskMaterials(task(turnsTotal = 3)))

        server.enqueue(materials("t1", 441, through = 4).setBodyDelay(200, TimeUnit.MILLISECONDS))
        val reread = launch(start = CoroutineStart.UNDISPATCHED) {
            vm.openTaskMaterials(task(turnsTotal = 4))
        }
        val reading = vm.taskMaterials.value
        assertTrue(reading.isLoading)
        assertTrue("읽은 적 있다는 사실은 남는다", reading.hasLoaded)
        assertEquals(
            "다시 읽는 동안에도 보던 자료가 그대로 있다",
            listOf(440),
            reading.materials.artifacts.map { it.number },
        )
        reread.join()

        assertEquals(listOf(441), vm.taskMaterials.value.materials.artifacts.map { it.number })
    }

    // 읽는 중에 다른 작업으로 옮기면 앞 작업의 자료를 들고 가지 않고, 늦게 닿은
    // 앞 작업의 답도 뒤 작업의 제목 아래로 들어오지 않는다.
    @Test
    fun switchingTasksWhileReadingCarriesNothingIntoTheNewTask() = runTest {
        val vm = ChatViewModel(api())
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse =
                if (request.path?.contains("/tasks/t1/") == true) {
                    materials("t1", 440).setBodyDelay(300, TimeUnit.MILLISECONDS)
                } else {
                    materials("t2", 441)
                }
        }

        val first = launch(start = CoroutineStart.UNDISPATCHED) { vm.openTaskMaterials(task("t1")) }
        assertEquals("t1", vm.taskMaterials.value.taskId)

        val second = launch(start = CoroutineStart.UNDISPATCHED) { vm.openTaskMaterials(task("t2")) }
        val switched = vm.taskMaterials.value
        assertEquals("t2", switched.taskId)
        assertTrue("앞 작업의 자료를 들고 가지 않는다", switched.materials.artifacts.isEmpty())
        assertFalse("그래서 뒤 작업은 로딩 상태로 선다", switched.hasLoaded)
        assertNull(switched.error)

        second.join()
        first.join()

        // 늦게 닿은 t1 의 답은 아무 데도 앉지 않는다.
        assertEquals("t2", vm.taskMaterials.value.taskId)
        assertEquals(listOf(441), vm.taskMaterials.value.materials.artifacts.map { it.number })
        assertTrue(vm.taskMaterials.value.hasLoaded)
    }

    // 상세를 닫으면 자료도 함께 놓는다 — 다음에 어떤 작업을 열든 그 작업의 답을
    // 기다리는 로딩 상태에서 시작한다.
    @Test
    fun closingTheDetailLeavesNothingForTheNextTaskToInherit() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(materials("t1", 440))
        assertTrue(vm.openTaskMaterials(task()))

        vm.clearTaskMaterials()

        val cleared = vm.taskMaterials.value
        assertEquals("", cleared.taskId)
        assertFalse(cleared.hasLoaded)
        assertNull(cleared.error)
        assertTrue(cleared.materials.artifacts.isEmpty())
    }

    // 목록으로 물러났다가 같은 작업을 다시 누르면 상세가 들고 있던 답이 그대로
    // 있다. 창 밖의 상세 칸은 조립된 채라 읽기를 다시 시작하지 않으므로, 여기서
    // 잊으면 끝나지 않는 로딩이 된다. 다른 작업을 누르면 잊는다.
    @Test
    fun steppingBackIntoTheSameTaskKeepsItsAnswers() = runTest {
        val vm = ChatViewModel(api())
        vm.openTask("t1")
        server.enqueue(materials("t1", 440))
        assertTrue(vm.openTaskMaterials(task()))
        server.enqueue(json("""{"task_id":"t1","readable":true}"""))
        assertTrue(vm.openTaskManualApproval(task()))

        vm.stepRail(ChatRailStage.List)
        vm.openTask("t1")

        assertEquals(ChatRailStage.Detail, vm.panel.value.railStage)
        assertEquals("t1", vm.taskMaterials.value.taskId)
        assertTrue(vm.taskMaterials.value.hasLoaded)
        assertEquals("t1", vm.taskManualApproval.value.taskId)
        assertTrue(vm.taskManualApproval.value.hasLoaded)

        vm.openTask("t2")

        assertEquals(ChatTaskMaterialsUiState(), vm.taskMaterials.value)
        assertEquals(ChatTaskManualApprovalUiState(), vm.taskManualApproval.value)
    }
}
