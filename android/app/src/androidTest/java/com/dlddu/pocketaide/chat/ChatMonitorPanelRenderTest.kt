package com.dlddu.pocketaide.chat

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 모니터 표면을 **실제로 그려서** 본다. 단위 테스트는 문장과 결합을 보지만, 「좁은
// 창은 하단 패널·넓은 창은 옆 칸」과 「집어 가지 않은 요청에는 회차 버튼이 없다」는
// 화면 좌표와 노드 수로만 확인된다.
//
// 폭은 `ForcedSize` 로 준다(작업 패널 레이아웃 테스트와 같은 이유 — `Modifier.size`
// 는 에뮬레이터 화면 제약에 눌려 600dp 를 넘지 못한다).
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatMonitorPanelRenderTest {
    @get:Rule
    val compose = createComposeRule()

    private val opened = mutableListOf<String>()
    private val openedTasks = mutableListOf<String>()

    /** 네 읽기가 한 화면에 함께 있는 모니터. 각 줄이 제 문장을 지키는지 본다. */
    private fun paired() = ChatMonitorUiState(
        hasLoaded = true,
        view = ChatMonitor(
            sessionId = "cx1",
            paired = true,
            lane = ChatMonitorLane(observed = true, run = "e7", working = true, finished = 12),
            requests = listOf(
                // 재시작으로 넘긴 말이 사라진 건 — 회차가 없으므로 열 기록도 없다.
                ChatMonitorRequest(turnId = 41, taskId = "t-a", requestId = "req-1",
                    outcome = "lost_with_lane_restart", lost = true, attempts = 2),
                ChatMonitorRequest(turnId = 42, taskId = "t-a", requestId = "req-2",
                    outcome = "waiting", attempts = 1),
                ChatMonitorRequest(turnId = 43, taskId = "t-b", requestId = "req-3",
                    outcome = "unobserved", unobserved = true, attempts = 1),
                // 모니터가 9번째 회차로 들고 있는 건 — 이것만 기록이 열린다.
                ChatMonitorRequest(turnId = 44, taskId = "t-b", requestId = "req-4",
                    outcome = "running", turn = 9, attempts = 1),
            ),
            counts = ChatMonitorCounts(waiting = 1, running = 1, lost = 1, unknown = 1, total = 4),
            activity = ChatMonitorActivity(
                thisRunOnly = true, observed = true, kept = 4,
                turns = listOf(
                    ChatMonitorTurn(receipt = "e7-9", state = "running", turn = 9),
                    ChatMonitorTurn(receipt = "e7-8", state = "done", turn = 8,
                        ended = true, failed = true, status = "error"),
                ),
            ),
        ),
    )

    private fun start(
        width: Dp,
        monitor: ChatMonitorUiState,
        monitorOpen: Boolean,
        draft: String = "",
        log: ChatMonitorLogUiState = ChatMonitorLogUiState(),
    ) {
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(width, 800.dp))) {
                ChatPanes(
                    state = ChatUiState(hasLoaded = true),
                    tasks = ChatTasksUiState(
                        sessionId = "cx1",
                        tasks = listOf(ChatTask(id = "t-a", title = "작업 t-a", status = ChatTaskStatus.REVIEW)),
                        counts = mapOf(ChatTaskStatus.REVIEW to 1),
                        hasLoaded = true,
                    ),
                    draft = draft,
                    onDraftChange = {},
                    onSend = {},
                    onSync = {},
                    onRefresh = {},
                    onDismissNotice = {},
                    onCancelQueued = {},
                    listState = rememberLazyListState(),
                    panelOpen = true,
                    onTogglePanel = {},
                    pollTasks = {},
                    taskListState = rememberLazyListState(),
                    monitor = monitor,
                    monitorLog = log,
                    monitorOpen = monitorOpen,
                    onToggleMonitor = {},
                    monitorListState = rememberLazyListState(),
                    // 조회는 뷰모델 몫이다. 이 테스트가 보는 것은 화면이다.
                    pollMonitor = {},
                    onRetryMonitor = {},
                    onOpenMonitorLog = { opened += it },
                    onCloseMonitorLog = {},
                    onRetryMonitorLog = {},
                    onOpenTaskById = { openedTasks += it },
                    filter = ChatTaskFilter(),
                    onFilterChange = {},
                    openTask = null,
                    onOpenTask = {},
                    onCloseTask = {},
                    taskReviewAnswer = ChatTaskReviewAnswerUiState(),
                    requestDraft = "",
                    onRequestDraftChange = {},
                    onChoicePicked = {},
                    turns = ChatTaskTurnsUiState(),
                    turnsOpen = false,
                    onToggleTurns = {},
                    onLoadTurns = {},
                    onRetryTurns = {},
                    onLoadMoreTurns = {},
                    materials = ChatTaskMaterialsUiState(),
                    onLoadMaterials = {},
                    onRetryMaterials = {},
                    onStoreRequest = {},
                )
            }
        }
        compose.waitForIdle()
    }

    // 한 줄은 두 폭 모두에서 맨 위에 있다 — 대화 영역보다 위이고, 패널을 열지
    // 않아도 보인다. 폭마다 시험이 따로인 것은 `setContent` 가 시험당 한 번만
    // 불릴 수 있어서다(작업 패널 레이아웃 시험도 폭마다 시험을 나눈다).
    @Test
    fun theSummaryLineSitsAboveTheConversationInANarrowWindow() {
        assertSummaryLineSitsAboveTheConversation(599.dp)
    }

    @Test
    fun theSummaryLineSitsAboveTheConversationInAWideWindow() {
        assertSummaryLineSitsAboveTheConversation(840.dp)
    }

    private fun assertSummaryLineSitsAboveTheConversation(width: Dp) {
        start(width, paired(), monitorOpen = false)
        compose.onNodeWithTag("chat.monitor.summary").assertIsDisplayed()
        val line = compose.topOf("chat.monitor.summary")
        val pane = compose.topOf("chat.messages.pane")
        assertTrue("한 줄이 대화 위에 있어야 한다 ($line < $pane)", line <= pane)
        // 한 줄은 열리는 손잡이라 자식 의미가 그 줄로 합쳐진다. 그려진 문장은
        // 합치기 전 트리에서 본다 — 합친 트리에는 이 태그의 노드가 없다.
        compose.onNodeWithTag("chat.monitor.summary.text", useUnmergedTree = true)
            .assertTextContains("확인 필요 2건", substring = true)
    }

    // 좁은 창에는 둘째 칸이 없으므로 패널은 대화 위로 올라오는 시트다. 작업 패널은
    // 좁은 창에 애초에 없다.
    @Test
    fun aNarrowWindowOpensTheMonitorOverTheConversation() {
        start(599.dp, paired(), monitorOpen = true)
        compose.countOf("chat.monitor.panel", 1)
        compose.countOf("chat.tasks.panel", 0)
        // 대화는 여전히 창 전체 폭이다 — 시트는 그 위에 얹힌 것이고 칸을 가르지 않는다.
        assertTrue(
            "좁은 창의 대화가 창 폭 그대로여야 한다",
            compose.widthOf("chat.messages.pane") / compose.widthOf("chat.screen") > 0.98f,
        )
    }

    // 넓은 창에서는 오른쪽 칸이 모니터로 바뀐다 — 작업 패널과 **함께 서지 않는다**.
    @Test
    fun aWideWindowGivesTheMonitorTheSidePaneInsteadOfTheTaskPanel() {
        start(840.dp, paired(), monitorOpen = true)
        compose.onNodeWithTag("chat.monitor.panel").assertIsDisplayed()
        compose.countOf("chat.tasks.panel", 0)
        val conversation = compose.widthOf("chat.messages.pane") / compose.widthOf("chat.screen")
        assertTrue("대화가 창의 절반이어야 한다 (실측 $conversation)", conversation in 0.45f..0.55f)
        val left = compose.leftOf("chat.messages.pane")
        val right = compose.leftOf("chat.monitor.panel")
        assertTrue("모니터가 대화 오른쪽이어야 한다 ($left < $right)", left < right)
    }

    // 분리된 모니터가 없는 대화는 **그렇게 말한다**. 빈 목록이 아니다.
    @Test
    fun aSessionWithNoSeparateMonitorSaysSoRatherThanShowingAnEmptyList() {
        start(840.dp, ChatMonitorUiState(hasLoaded = true, view = ChatMonitor(paired = false)), true)
        compose.onNodeWithTag("chat.monitor.unpaired").assertIsDisplayed()
        compose.countOf("chat.monitor.list", 0)
        compose.onNodeWithTag("chat.monitor.summary.text", useUnmergedTree = true)
            .assertTextContains("분리된 모니터가 없어요", substring = true)
    }

    // 상태를 알려 주지 않는 모니터는 **쉬는 중으로 그려지지 않는다.** 화면이 그렇게
    // 말하는지는 그려 봐야 알 수 있다 — 이 줄이 이 기능의 요점이다.
    @Test
    fun aMonitorThatWillNotAnswerIsNotDrawnAsResting() {
        start(
            840.dp,
            ChatMonitorUiState(
                hasLoaded = true,
                view = ChatMonitor(
                    sessionId = "cx1", paired = true,
                    lane = ChatMonitorLane(observed = false, unobserved = "503"),
                    activity = ChatMonitorActivity(thisRunOnly = true, observed = false),
                ),
            ),
            monitorOpen = true,
        )
        compose.onNodeWithTag("chat.monitor.lane")
            .assertTextContains("쉬는 중이라는 뜻은 아니에요", substring = true)
        compose.onNodeWithTag("chat.monitor.summary.text", useUnmergedTree = true)
            .assertTextContains("알 수 없어요", substring = true)
        compose.onNodeWithTag("chat.monitor.activity.scope")
            .assertTextContains("알려 주지 않았어요", substring = true)
    }

    // 넘긴 말이 사라진 줄은 **요청은 그대로**임을 함께 말하고, 회차를 가진 요청만
    // 그 기록을 연다 — 집어 가지 않은 요청에 그 버튼이 있으면 남의 회차를 열게 된다.
    @Test
    fun onlyAStartedRequestOffersItsLogAndALostOneSaysTheRequestRemains() {
        start(840.dp, paired(), monitorOpen = true)

        compose.onNodeWithTag("chat.monitor.request.41.state")
            .assertTextContains("요청은 그대로", substring = true)
        compose.onNodeWithTag("chat.monitor.request.43.state")
            .assertTextContains("알 수 없어요", substring = true)
        // 사라진 건·기다리는 건·물어보지 못한 건에는 회차 버튼이 없다.
        compose.countOf("chat.monitor.request.41.log", 0)
        compose.countOf("chat.monitor.request.42.log", 0)
        compose.countOf("chat.monitor.request.43.log", 0)

        compose.onNodeWithTag("chat.monitor.request.44.log").performClick()
        compose.waitForIdle()
        assertEquals("모니터가 들고 있는 요청의 회차가 열려야 한다", listOf("e7-9"), opened)

        compose.onNodeWithTag("chat.monitor.request.41.task").performClick()
        compose.waitForIdle()
        assertEquals("담당 작업으로 들어가야 한다", listOf("t-a"), openedTasks)
    }

    // 최근 활동은 이번 실행의 것이라고 **화면에서** 말한다. 재시작 뒤의 빈 목록이
    // 조용한 모니터로 읽히지 않게 하는 한 줄이다.
    @Test
    fun theActivityListSaysOnScreenThatItCoversOnlyThisRun() {
        start(840.dp, paired(), monitorOpen = true)
        compose.onNodeWithTag("chat.monitor.activity.scope")
            .assertTextContains("다시 시작하면", substring = true)
        // 회차 줄도 기록을 여는 손잡이라 같은 이유로 합쳐진다.
        compose.onNodeWithTag("chat.monitor.turn.8.state", useUnmergedTree = true)
            .assertTextContains("잘 끝나지 못했어요", substring = true)
    }

    // The log sheet, drawn. The panel's own narrow/wide evidence is above; the
    // sheet is the same surface in both widths (it is a step out of whatever was
    // being looked at), so it is drawn once — at the narrow width, where a sheet
    // over the conversation is the harder case.
    @Test
    fun aTurnsLogDrawsTheMonitorsWordsAndItsToolNames() {
        start(
            599.dp,
            paired(),
            monitorOpen = true,
            log = ChatMonitorLogUiState(
                receipt = "e7-9",
                log = ChatMonitorLog(
                    receipt = "e7-9", run = "e7", turn = 9, state = "running", partial = true,
                    collected = true, dropped = 3,
                    answer = "다음 회차에 이어서 봅니다",
                    steps = listOf(
                        ChatMonitorStep(kind = "message", text = "테스트를 돌리고 있어요", at = "t1"),
                        ChatMonitorStep(kind = "tool", tool = "k3s.pod_list", status = "started", at = "t2"),
                        ChatMonitorStep(kind = "tool", tool = "skills.read_skill", status = "failed", at = "t3"),
                    ),
                ),
            ),
        )
        compose.onNodeWithTag("chat.monitor.log").assertIsDisplayed()
        compose.onNodeWithTag("chat.monitor.log.steps.note")
            .assertTextContains("3개는 생략", substring = true)
        compose.onNodeWithTag("chat.monitor.log.step.0")
            .assertTextContains("테스트를 돌리고 있어요", substring = true)
        compose.onNodeWithTag("chat.monitor.log.step.1")
            .assertTextContains("도구 k3s.pod_list", substring = true)
        compose.onNodeWithTag("chat.monitor.log.step.2")
            .assertTextContains("실패", substring = true)
        // The turn's own last word is still there, below what it did.
        compose.onNodeWithTag("chat.monitor.log.answer")
            .assertTextContains("다음 회차에 이어서 봅니다", substring = true)
        // A running turn is marked as still changing rather than shown as final.
        compose.onNodeWithTag("chat.monitor.log.state")
            .assertTextContains("아직 하고 있어요", substring = true)
    }

    // A turn nobody recorded says **it cannot be determined** and draws no step
    // rows. Drawing an empty list here would tell a person a busy turn was a
    // quiet one, which is the whole reason the flag travels.
    @Test
    fun aTurnNobodyRecordedSaysSoOnScreenAndDrawsNoSteps() {
        start(
            599.dp,
            paired(),
            monitorOpen = true,
            log = ChatMonitorLogUiState(
                receipt = "e7-1",
                log = ChatMonitorLog(
                    receipt = "e7-1", run = "e7", turn = 1, state = "done", ended = true,
                    collected = false, answer = "다 봤어요",
                ),
            ),
        )
        compose.onNodeWithTag("chat.monitor.log.steps.note")
            .assertTextContains("확인할 수 없어요", substring = true)
        compose.countOf("chat.monitor.log.step.0", 0)
        // What the turn did say is still shown — the missing part is the steps.
        compose.onNodeWithTag("chat.monitor.log.answer")
            .assertTextContains("다 봤어요", substring = true)
    }

    // 패널을 여는 것은 작성 중인 말을 건드리지 않는다.
    @Test
    fun openingTheMonitorLeavesTheComposerDraftAlone() {
        start(599.dp, paired(), monitorOpen = true, draft = "이거 확인해 주세요")
        compose.onNodeWithTag("chat.composer.field")
            .assertTextContains("이거 확인해 주세요", substring = true)
    }
}

private fun ComposeContentTestRule.widthOf(tag: String): Float {
    val b = onNodeWithTag(tag).getUnclippedBoundsInRoot()
    return (b.right - b.left).value
}

private fun ComposeContentTestRule.leftOf(tag: String): Float =
    onNodeWithTag(tag).getUnclippedBoundsInRoot().left.value

private fun ComposeContentTestRule.topOf(tag: String): Float =
    onNodeWithTag(tag).getUnclippedBoundsInRoot().top.value

private fun ComposeContentTestRule.countOf(tag: String, want: Int) {
    val found = onAllNodesWithTag(tag).fetchSemanticsNodes().size
    assertEquals("`$tag` 가 $want 개여야 한다", want, found)
}
