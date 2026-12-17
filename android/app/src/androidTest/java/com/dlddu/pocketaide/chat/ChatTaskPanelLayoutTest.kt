package com.dlddu.pocketaide.chat

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import kotlin.math.abs

// 창 폭만으로 레이아웃이 갈리는지 화면 좌표로 관찰한다 — 기기 종류나 방향을 묻지
// 않는다. 좁은 창은 대화만, 넓은 창은 대화 왼쪽·작업 패널 오른쪽 1:1.
//
// 폭은 `ForcedSize` 로 준다. `Modifier.size` 는 부모(=에뮬레이터 화면) 제약에
// 눌려 600dp 를 넘지 못하므로 넓은 창을 흉내낼 수 없다. 판정은 화면 절대값이
// 아니라 **창 자신의 폭에 대한 비율**로 해, ForcedSize 가 내용을 축소해 담아도
// 그대로 성립한다. 분기 경계값 자체는 ChatTasksTest 가 따로 본다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskPanelLayoutTest {
    @get:Rule
    val compose = createComposeRule()

    private val tasks = mutableStateOf(
        ChatTasksUiState(
            sessionId = "cx1",
            // 사람이 판단할 상태는 하나뿐이므로 배지도 칩도 검토 하나로 선다.
            tasks = listOf(ChatTask(id = "t1", title = "막힌 작업", status = ChatTaskStatus.REVIEW)),
            counts = mapOf(ChatTaskStatus.REVIEW to 1),
            hasLoaded = true,
        ),
    )

    /** 실제 가용 폭이 width 인 창에서의 진짜 레이아웃. */
    private fun start(
        width: Dp,
        panelOpen: Boolean = true,
        // 레일 위의 자리. 목록이 그려진 모습을 보는 테스트가 많아 거기서 시작한다.
        stage: ChatRailStage = ChatRailStage.List,
    ) {
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(width, 800.dp))) {
                ChatPanes(
                    state = ChatUiState(hasLoaded = true),
                    tasks = tasks.value,
                    draft = "",
                    onDraftChange = {},
                    onSend = {},
                    onSync = {},
                    onRefresh = {},
                    onDismissNotice = {},
                    onCancelQueued = {},
                    listState = rememberLazyListState(),
                    panelOpen = panelOpen,
                    onTogglePanel = {},
                    stage = stage,
                    onStage = {},
                    // 패널의 조회는 뷰모델 몫이다. 이 테스트가 보는 것은 레이아웃이다.
                    pollTasks = {},
                    taskListState = rememberLazyListState(),
                    // 보는 방식과 고른 작업은 상호작용 테스트가 본다. 여기서는
                    // 목록이 그려진 기본 상태의 레이아웃만 본다.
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
                    // 검토 자료는 자기 테스트가 본다. 여기서는 읽지 않은
                    // 기본 상태로 둔다.
                    materials = ChatTaskMaterialsUiState(),
                    onLoadMaterials = {},
                    onRetryMaterials = {},
                    onStoreRequest = {},
                )
            }
        }
        compose.waitForIdle()
    }

    /** 창(= 화면 분기를 재는 그 상자) 자신의 폭. 비율 판정의 기준이다. */
    private fun windowWidth(): Float = compose.widthOf("chat.screen")

    // ① 대화 — 좁든 넓든 첫 칸에서는 대화가 창 전체를 쓴다.
    @Test
    fun aNarrowWindowShowsTheConversationOnly() {
        start(599.dp, stage = ChatRailStage.Chat)
        compose.onNodeWithTag("chat.messages.pane").assertIsDisplayed()
        compose.onAllNodesWithTagCount("chat.tasks.panel", 0)
        // 대화가 창 전체를 쓴다.
        assertRatio("좁은 창의 대화", compose.widthOf("chat.messages.pane") / windowWidth(), 1f)
    }

    // ② 대화 + 목록 — 넓은 창에서 목록 칸으로 한 칸 나아가면 1:1 로 갈린다.
    @Test
    fun aWideWindowSplitsTheConversationAndThePanelOneToOne() {
        start(800.dp, stage = ChatRailStage.List)
        compose.onNodeWithTag("chat.messages.pane").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.panel").assertIsDisplayed()

        val left = compose.onNodeWithTag("chat.messages.pane").getUnclippedBoundsInRoot()
        val right = compose.onNodeWithTag("chat.tasks.panel").getUnclippedBoundsInRoot()
        // 대화가 왼쪽, 패널이 오른쪽이다.
        assertTrue("대화가 패널 왼쪽에 있어야 한다 (${left.left} < ${right.left})", left.left < right.left)
        // 1:1 — 각 창이 창 폭의 절반이다(구분선 1dp 는 반올림 오차 안에 든다).
        val window = windowWidth()
        assertRatio("대화", (left.right - left.left).value / window, 0.5f)
        assertRatio("작업 패널", (right.right - right.left).value / window, 0.5f)
    }

    // 넓은 창이어도 첫 칸에서는 목록을 올리지 않는다 — 가려 두는 것이 아니라
    // 창 밖에 있어서, 보조기술도 읽지 않는다. 대화가 창 전체를 쓴다.
    @Test
    fun theFirstStageGivesTheConversationTheWholeWideWindow() {
        start(800.dp, stage = ChatRailStage.Chat)
        compose.onNodeWithTag("chat.messages.pane").assertIsDisplayed()
        compose.onAllNodesWithTagCount("chat.tasks.panel", 0)
        assertRatio("첫 칸의 대화", compose.widthOf("chat.messages.pane") / windowWidth(), 1f)
    }

    // ③ 목록 + 상세 — 한 칸 더 나아가면 대화가 왼쪽으로 빠지고 상세가 들어온다.
    // 대화와 상세는 레일에서 두 칸 떨어져 있어 같은 화면에 서지 않는다.
    @Test
    fun theDetailStageLeavesTheConversationBehind() {
        start(800.dp, stage = ChatRailStage.Detail)
        compose.onAllNodesWithTagCount("chat.messages.pane", 0)
    }

    // 좁은 창에도 이제 작업 목록으로 가는 길이 있다 — W6 이 메운 빈칸이다.
    @Test
    fun aNarrowWindowAlsoOffersTheWayToTheList() {
        start(599.dp, stage = ChatRailStage.Chat)
        compose.onNodeWithTag("chat.rail.toList").assertIsDisplayed()
    }

    @Test
    fun aWideWindowOffersTheWayToTheList() {
        start(800.dp, stage = ChatRailStage.Chat)
        compose.onNodeWithTag("chat.rail.toList").assertIsDisplayed()
    }

    @Test
    fun theTaskWaitingOnAPersonShowsOneReviewStatusInTheWideLayout() {
        start(800.dp)
        // 작업 카드는 눌러서 상세로 들어가는 버튼이 되었고, 그래서 자손의
        // 의미를 자기에게 합친다(MergeDescendants) — 배지는 합쳐진 트리에 자기
        // 노드가 없으므로 합치지 않은 트리에서 본다.
        compose.onNodeWithTag("chat.tasks.item.status.review", useUnmergedTree = true).assertIsDisplayed()
        // 상태별 개수는 그 상태로 좁히는 칩이 들고 있다.
        compose.onNodeWithTag("chat.tasks.filter.review").assertIsDisplayed()
        // 옛 이름(`blocked`)의 칩·배지는 없다.
        compose.onAllNodesWithTagCount("chat.tasks.item.status.blocked", 0)
        compose.onAllNodesWithTagCount("chat.tasks.filter.blocked", 0)
    }

    @Test
    fun anUnreadableLedgerSaysSoInsteadOfLookingEmpty() {
        tasks.value = ChatTasksUiState(hasLoaded = true, error = ChatTaskError.UNAVAILABLE)
        start(800.dp)
        compose.onNodeWithTag("chat.tasks.error").assertIsDisplayed()
        compose.onAllNodesWithTagCount("chat.tasks.empty", 0)
        compose.onAllNodesWithTagCount("chat.tasks.list", 0)
    }

    @Test
    fun anEmptyLedgerSaysThereIsNoWorkYet() {
        tasks.value = ChatTasksUiState(sessionId = "cx1", hasLoaded = true)
        start(800.dp)
        compose.onNodeWithTag("chat.tasks.empty").assertIsDisplayed()
        compose.onAllNodesWithTagCount("chat.tasks.error", 0)
    }

    @Test
    fun aTruncatedListSaysItIsPartial() {
        tasks.value = tasks.value.copy(truncated = true)
        start(800.dp)
        compose.onNodeWithTag("chat.tasks.truncated").assertIsDisplayed()
    }

    private fun assertRatio(what: String, got: Float, want: Float) {
        assertTrue("$what 가 창 폭의 ${want} 배여야 한다 (실측 $got)", abs(got - want) <= 0.02f)
    }
}

private fun ComposeContentTestRule.widthOf(tag: String): Float {
    val b = onNodeWithTag(tag).getUnclippedBoundsInRoot()
    return (b.right - b.left).value
}

private fun ComposeContentTestRule.onAllNodesWithTagCount(tag: String, want: Int) {
    val found = onAllNodesWithTag(tag).fetchSemanticsNodes().size
    assertEquals("`$tag` 가 $want 개여야 한다", want, found)
}
