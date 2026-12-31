package com.dlddu.pocketaide.chat

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.espresso.Espresso
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// PRD-AI채팅.AC10 — 작업 상세를 열어 둔 채 다른 탭에 갔다 와도 같은 작업의
// 상세에 서 있고, 그 자리에서 뒤로는 목록으로 돌아간다.
//
// 탭 전환은 RootScreen 이 하는 그대로 분기 하나다 — 저장 상태 홀더가 없으므로
// 채팅 화면은 조립에서 아예 빠졌다 다시 들어온다. 패널이 선 자리가 화면이 아니라
// 뷰모델에 있다는 것이 이 왕복을 견디는 유일한 근거이고, 이 테스트는 화면이 쓰는
// 그 배선(`ChatScreen` 과 같은 한 줄씩)을 그대로 두고 그것을 본다.
//
// 작업 기록은 값으로 둔다 — 이 시험은 선 자리의 수명에 대한 것이고 서버에는 아무것도
// 묻지 않는다. API 주소는 닿지 않는 로컬 포트이고 어떤 읽기도 시작하지 않는다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskDetailTabReturnTest {
    @get:Rule
    val compose = createComposeRule()

    private val ledger = ChatTasksUiState(
        sessionId = "cx1",
        tasks = listOf(
            ChatTask(id = "t-review", title = "검토 대기", status = ChatTaskStatus.REVIEW),
            ChatTask(id = "t-running", title = "도는 작업", status = ChatTaskStatus.RUNNING),
            ChatTask(id = "t-done", title = "해낸 작업", status = ChatTaskStatus.COMPLETED),
        ),
        counts = mapOf(
            ChatTaskStatus.REVIEW to 1,
            ChatTaskStatus.RUNNING to 1,
            ChatTaskStatus.COMPLETED to 1,
        ),
        hasLoaded = true,
    )

    private val showsChat = mutableStateOf(true)

    // 닿지 않는 주소 — 이 뷰모델에는 읽기를 시작시키지 않으므로 호출도 없다.
    private val viewModel = ChatViewModel(
        ApiClient("http://127.0.0.1:1", InMemoryTokenStore(TokenBundle("access", null, Long.MAX_VALUE))),
    )

    private fun start() {
        compose.setContent {
            // 작업 패널은 넓은 창에만 있다(tokens.md §6.1) — 상세로 들어가는
            // 길이 거기뿐이므로 이 시험도 넓은 창이다.
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(1200.dp, 900.dp))) {
                if (showsChat.value) {
                    ChatTabPane()
                } else {
                    Text("다른 탭", Modifier.testTag("other.tab"))
                }
            }
        }
        compose.waitForIdle()
    }

    @Composable
    private fun ChatTabPane() {
        val panel by viewModel.panel.collectAsState()
        ChatPanes(
            state = ChatUiState(hasLoaded = true),
            tasks = ledger,
            draft = "",
            onDraftChange = {},
            onSend = {},
            onSync = {},
            onRefresh = {},
            onArchiveRequested = {},
            onDismissNotice = {},
            onDismissArchiveError = {},
            onCancelQueued = {},
            listState = rememberLazyListState(),
            panelOpen = panel.open,
            onTogglePanel = viewModel::togglePanel,
            // 레일이 선 칸도 뷰모델이 들고 있다 — 화면이 들고 있으면 탭을 떠날
            // 때 ① 로 되감겨, 상세는 열려 있는데 창은 대화에 서 있게 된다.
            stage = panel.railStage,
            onStage = viewModel::stepRail,
            pollTasks = {},
            taskListState = rememberLazyListState(),
            filter = ChatTaskFilter(ChatTaskStatus.normaliseFilter(panel.filter.status), panel.filter.hideFinished),
            onFilterChange = viewModel::narrowTasks,
            // 고정은 자기 테스트가 본다. 이 테스트가 보는 것은 탭을 다녀온 자리다.
            onTogglePin = viewModel::toggleTaskPin,
            openTask = ledger.tasks.firstOrNull { it.id == panel.openTaskId },
            onOpenTask = { viewModel.openTask(it.id) },
            onCloseTask = viewModel::closeTask,
            taskReviewAnswer = ChatTaskReviewAnswerUiState(),
            requestDraft = "",
            onRequestDraftChange = {},
            onChoicePicked = {},
            turns = ChatTaskTurnsUiState(),
            // 「주고받은 내용」은 전처럼 접힌 채 시작한다 — 탭을 다녀와도
            // 펼쳐지지 않으므로 이 왕복으로 이력을 읽는 일은 없다.
            turnsOpen = false,
            onToggleTurns = {},
            onLoadTurns = {},
            onRetryTurns = {},
            onLoadMoreTurns = {},
            // 검토 자료는 **열린 작업의** 읽은 빈 상태로 둔다 — 상세는 자기
            // 작업의 답이 왔을 때 본문을 세우므로(한 로딩 상태), 답 없는 기본
            // 상태로 두면 이 시험이 보는 제목이 로딩 뒤에 가린다. 실제 화면에서
            // 그 답을 채우는 것은 뷰모델이다.
            materials = ChatTaskMaterialsUiState(taskId = panel.openTaskId.orEmpty(), hasLoaded = true),
            onLoadMaterials = {},
            onRetryMaterials = {},
            // 수동 승인도 상세의 한 로딩 상태에 드므로(사용자 결정 2026-12-21)
            // 자료와 **같은 열린 작업의** 읽은 상태로 둔다 — 그러지 않으면 이
            // 시험이 보는 제목이 끝나지 않는 로딩 뒤에 가린다. 돌아오는 것만으로
            // 요청이 나가지 않는다는 것은 요청 콜백이 아무것도 하지 않는 데서
            // 드러난다.
            manualApproval = ChatTaskManualApprovalUiState(
                taskId = panel.openTaskId.orEmpty(),
                hasLoaded = true,
            ),
            onLoadManualApproval = {},
            onRetryManualApproval = {},
            onRequestManualApproval = { _, _ -> },
            onDecideManualApproval = { _, _, _ -> },
            onStoreRequest = {},
        )
    }

    // 레일은 대화에서 시작하므로, 작업 기록은 사람이 하는 그대로 한 칸 나아가
    // 연다(W6 ① → ②). 이 걸음이 없으면 목록은 아직 창 밖이다.
    private fun stepToTheList() {
        compose.onNodeWithTag("chat.rail.toList").performClick()
        compose.waitForIdle()
    }

    private fun leaveAndComeBack() {
        compose.runOnIdle { showsChat.value = false }
        compose.onNodeWithTag("other.tab").assertIsDisplayed()
        compose.runOnIdle { showsChat.value = true }
        compose.waitForIdle()
    }

    @Test
    fun theOpenTaskIsStillOpenAfterATripToAnotherTab() {
        start()
        stepToTheList()

        compose.onNodeWithText("검토 대기").performClick()
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail").assertIsDisplayed()

        leaveAndComeBack()

        // 같은 작업의 상세다 — 돌아온 자리가 떠난 자리와 같다. 레일이 ① 로
        // 되감겼다면 대화가 창을 차지하고 상세는 창 밖에 섰을 것이므로,
        // 대화 칸이 없는 것이 「③ 에 그대로 서 있다」는 말과 같다.
        compose.onNodeWithTag("chat.tasks.detail").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextContains("검토 대기")
        compose.onNodeWithTag("chat.messages.pane").assertDoesNotExist()
    }

    @Test
    fun backFromTheRestoredDetailGoesToTheList() {
        start()
        stepToTheList()

        compose.onNodeWithText("검토 대기").performClick()
        compose.waitForIdle()
        leaveAndComeBack()

        // 시스템 백이다 — 돌아온 상세도 들어온 한 걸음이므로, 뒤로는 채팅 탭을
        // 떠나지 않고 목록으로 돌아간다.
        Espresso.pressBack()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.list").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail").assertDoesNotExist()
        // 그리고 그 목록은 작업 기록을 그대로 그린 정상 목록이다.
        compose.onNodeWithText("도는 작업").assertIsDisplayed()
        compose.onNodeWithText("해낸 작업").assertIsDisplayed()
    }

    @Test
    fun theWayTheListIsNarrowedSurvivesTheSameTrip() {
        start()
        stepToTheList()

        compose.onNodeWithTag("chat.tasks.hideFinished").performClick()
        compose.onNodeWithTag("chat.tasks.filter.review").performClick()
        compose.waitForIdle()

        leaveAndComeBack()

        // 좁힌 그대로다 — 탭을 다녀오는 것이 숨긴 일을 되살리거나 고른 칩을
        // 풀어 목록을 조용히 넓히지 않는다. 목록이 보인다는 것 자체가 레일이
        // ② 에 그대로 서 있다는 말이기도 하다.
        compose.onNodeWithText("끝난 작업 표시하기").assertIsDisplayed()
        compose.onNodeWithText("검토 대기").assertIsDisplayed()
        compose.onNodeWithText("도는 작업").assertDoesNotExist()
        compose.onNodeWithText("해낸 작업").assertDoesNotExist()
    }
}
