package com.dlddu.pocketaide.chat

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlin.math.abs

// 작업 패널을 실제로 눌러 본다: 칩과 완료 숨김으로 목록을 좁히고, 한 작업으로
// 들어가 보낼 문장을 고르거나 직접 쓰고, 실패한 요청을 다시 보낸다.
//
// 어느 테스트도 네트워크로 나가지 않는다 — 저장은 세어 보는 콜백에서 멈춘다.
// 운영 세션·원장에는 아무 요청도 가지 않는다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskPanelInteractionTest {
    @get:Rule
    val compose = createComposeRule()

    private var stores = 0
    private var turnLoads = 0
    private var turnMores = 0
    private var turnRetries = 0

    // 사람의 판단을 기다리는 또 하나의 작업. 같은 칩·같은 배지 아래에서
    // 「검토 대기」와 함께 세어진다.
    private val blocked = ChatTask(
        id = "t-blocked",
        title = "막힌 작업",
        status = ChatTaskStatus.REVIEW,
        completionCriteria = "CI 가 초록이면 끝",
        // 「묻는 것」은 세션이 실제로 물은 question 이다 — 원장의 자유문 사유와
        // 다음 행동은 부모의 기장이었고 사람이 읽는 것이 아니었다.
        waiting = ChatTaskWaiting(turnId = 5, question = "CI 가 막혔다"),
    )

    private val ledger = ChatTasksUiState(
        sessionId = "cx1",
        tasks = listOf(
            blocked,
            ChatTask(id = "t-review", title = "검토 대기", status = ChatTaskStatus.REVIEW),
            ChatTask(id = "t-running", title = "도는 작업", status = ChatTaskStatus.RUNNING),
            ChatTask(id = "t-done1", title = "끝난 작업 1", status = ChatTaskStatus.COMPLETED),
            ChatTask(id = "t-done2", title = "끝난 작업 2", status = ChatTaskStatus.COMPLETED),
            ChatTask(id = "t-cancelled", title = "그만둔 작업", status = ChatTaskStatus.CANCELLED),
        ),
        counts = mapOf(
            ChatTaskStatus.REVIEW to 2,
            ChatTaskStatus.RUNNING to 1,
            ChatTaskStatus.COMPLETED to 2,
            ChatTaskStatus.CANCELLED to 1,
        ),
        hasLoaded = true,
    )

    /**
     * 넓은 창의 실제 화면. 보는 방식·고른 작업·요청 초안은 화면이 들고 있는
     * 그대로 여기서도 들고 있어, 누른 결과가 진짜 다시 그려진다.
     */
    private fun start(
        tasks: ChatTasksUiState = ledger,
        chat: ChatUiState = ChatUiState(hasLoaded = true),
        taskReviewAnswer: ChatTaskReviewAnswerUiState = ChatTaskReviewAnswerUiState(),
        turns: ChatTaskTurnsUiState = ChatTaskTurnsUiState(taskId = "t-blocked", hasLoaded = true),
        // 화면이 복원하는 그 자리의 보는 방식. 기기에 저장된 값은 마지막으로
        // 돌았던 빌드가 쓴 것이므로, 이 칸으로 그 복원을 그대로 세운다.
        filter: ChatTaskFilter = ChatTaskFilter(),
    ) {
        compose.setContent {
            // 넓은 창이면서 상태 칩이 한 줄에 다 들어오는 폭 — 칩이 가로
            // 스크롤 밖으로 밀려나면 누를 수 없어 테스트가 레이아웃 탓에 깨진다.
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(1200.dp, 900.dp))) {
                var chosen by remember { mutableStateOf(filter) }
                var openId by remember { mutableStateOf<String?>(null) }
                // 레일은 목록 칸에서 시작한다 — 이 테스트가 보는 것은 목록과
                // 상세이지 대화가 아니다. 화면이 하는 그대로 작업을 고르면
                // 상세 칸으로, 뒤로 가면 목록 칸으로 옮긴다.
                var stage by remember { mutableStateOf(ChatRailStage.List) }
                var request by remember { mutableStateOf("") }
                // 화면이 쓰는 그 규칙을 그대로 둔다(`chatTaskPickHolds`): 고른
                // 문장을 한 글자라도 고치면 출처가 함께 떨어진다. 출처는 이제
                // 선택지 id 가 아니라 그것이 제시된 turn 이다.
                var pickTurn by remember { mutableStateOf(0L) }
                var pickText by remember { mutableStateOf("") }
                // 이력 영역의 접힘도 화면이 쥐는 그대로 둔다: 상세에 들어갈
                // 때와 다른 작업으로 바꿀 때 접힌다.
                var turnsOpen by remember { mutableStateOf(false) }
                // 고정도 화면 밖에서 쥔다. 실제로는 뷰모델이 기기 설정에 쓰고
                // 상태로 돌려주는 자리이고, 여기서는 이 상태가 그 몫을 맡아
                // 누른 결과가 진짜 다시 그려진다 — 어느 설정 파일에도 쓰지
                // 않는다.
                var pinned by remember { mutableStateOf(tasks.pinned) }
                ChatPanes(
                    state = chat,
                    tasks = tasks.copy(pinned = pinned),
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
                    panelOpen = true,
                    onTogglePanel = {},
                    stage = stage,
                    onStage = { stage = it },
                    pollTasks = {},
                    taskListState = rememberLazyListState(),
                    filter = chosen,
                    onFilterChange = { chosen = it },
                    onTogglePin = { pinned = if (it.id in pinned) pinned - it.id else pinned + it.id },
                    openTask = tasks.tasks.firstOrNull { it.id == openId },
                    onOpenTask = {
                        stage = ChatRailStage.Detail
                        openId = it.id
                        // 다른 작업에 쓰던 말이 따라오지 않는다.
                        request = ""
                        turnsOpen = false
                    },
                    onCloseTask = {
                        openId = null
                        turnsOpen = false
                    },
                    taskReviewAnswer = taskReviewAnswer,
                    requestDraft = request,
                    onRequestDraftChange = {
                        request = it
                        if (!chatTaskPickHolds(it, pickText)) {
                            pickTurn = 0L
                            pickText = ""
                        }
                    },
                    onChoicePicked = {
                        request = it.requestText
                        pickTurn = tasks.tasks.firstOrNull { t -> t.id == openId }?.choiceTurnId ?: 0L
                        pickText = it.requestText
                    },
                    turns = turns,
                    turnsOpen = turnsOpen,
                    onToggleTurns = { turnsOpen = !turnsOpen },
                    onLoadTurns = { turnLoads++ },
                    onRetryTurns = { turnRetries++ },
                    onLoadMoreTurns = { turnMores++ },
                    // 검토 자료는 자기 테스트가 본다. 여기서는 **열린 작업의**
                    // 읽은 빈 상태로 둔다 — 상세는 자기 작업의 답이 왔을 때
                    // 본문을 세우므로(한 로딩 상태), 답 없는 기본 상태로 두면
                    // 이 테스트가 보는 것이 전부 로딩 뒤에 가린다. 실제 화면에서
                    // 그 답을 채우는 것은 뷰모델이다.
                    materials = ChatTaskMaterialsUiState(taskId = openId.orEmpty(), hasLoaded = true),
                    onLoadMaterials = {},
                    onRetryMaterials = {},
                    // 수동 승인도 같은 한 로딩 상태에 든다(사용자 결정 2026-12-21)
                    // — 바로 위 자료와 **같은 열린 작업의** 읽은 상태여야 본문이
                    // 선다. 둘 중 하나라도 답이 없으면 게이트가 열리지 않는다.
                    manualApproval = ChatTaskManualApprovalUiState(
                        taskId = openId.orEmpty(),
                        hasLoaded = true,
                    ),
                    onLoadManualApproval = {},
                    onRetryManualApproval = {},
                    onRequestManualApproval = { _, _ -> },
                    onDecideManualApproval = { _, _, _ -> },
                    onStoreRequest = {
                        stores++
                        sentPick = pickTurn
                    },
                )
            }
        }
        compose.waitForIdle()
    }

    /** 마지막 저장이 함께 보낸 출처와 기준 version. */
    // The turn a pick named, or zero for the person's own words.
    private var sentPick: Long = 0L

    private fun rows(): Int = compose.onAllNodesWithTag("chat.tasks.item").fetchSemanticsNodes().size

    private fun openBlocked() {
        compose.onNodeWithText("막힌 작업").performClick()
        compose.waitForIdle()
    }

    // ── 목록을 좁히는 두 가지 ───────────────────────────────────────────────

    // 칩과 끝난 작업 숨김은 함께 걸린다 — 한쪽을 쓰는 동안 다른 쪽이 풀리지
    // 않는다. 숨김은 완료와 취소를 한 번에 덜어낸다.
    @Test
    fun aStatusChipAndHidingFinishedNarrowTheListTogether() {
        start()
        assertEquals("원장의 여섯 줄", 6, rows())

        compose.onNodeWithTag("chat.tasks.hideFinished").performClick()
        compose.waitForIdle()
        assertEquals("완료 두 줄과 취소 한 줄이 빠진다", 3, rows())

        compose.onNodeWithTag("chat.tasks.filter.review").performClick()
        compose.waitForIdle()
        // 사람이 판단할 일은 칩 하나가 모두 모은다.
        assertEquals("검토 두 줄이 남는다", 2, rows())
        compose.onNodeWithText("검토 대기").assertIsDisplayed()
        compose.onNodeWithText("막힌 작업").assertIsDisplayed()
        // 옛 이름(`blocked`)의 칩은 없다.
        compose.onAllNodesWithTag("chat.tasks.filter.blocked").assertCountEquals(0)
        compose.onNodeWithTag("chat.tasks.filter.review").assertTextContains("검토 2", substring = true)

        // 고른 칩을 다시 누르면 전체로 돌아가되, 끝난 작업 숨김은 그대로다.
        compose.onNodeWithTag("chat.tasks.filter.review").performClick()
        compose.waitForIdle()
        assertEquals(3, rows())
    }

    /**
     * 옛 빌드가 「차단」을 고른 채로 저장한 필터가 돌아오면 전체로 선다 —
     * 누를 칩이 없는 상태로 목록이 좁혀져 일이 없어진 것처럼 보이지 않는다.
     */
    @Test
    fun aFilterSavedUnderTheOldNameFallsBackToEverything() {
        start(filter = ChatTaskFilter(ChatTaskStatus.normaliseFilter("blocked")))

        assertEquals("전체는 취소한 줄까지 여섯이다", 6, rows())
        compose.onAllNodesWithTag("chat.tasks.empty.filtered").assertCountEquals(0)
        compose.onAllNodesWithTag("chat.tasks.filter.blocked").assertCountEquals(0)
    }

    // 취소는 자기 칩을 갖는다 — 완료 칩에 섞여 들어가지 않고, 숨김을 걸지
    // 않으면 원장에 그대로 보인다.
    @Test
    fun cancelledWorkHasItsOwnChipAndIsNotCountedAsCompleted() {
        start()

        compose.onNodeWithTag("chat.tasks.filter.cancelled").performClick()
        compose.waitForIdle()
        assertEquals("취소 한 줄만 남는다", 1, rows())
        compose.onNodeWithText("그만둔 작업").assertIsDisplayed()

        compose.onNodeWithTag("chat.tasks.filter.completed").performClick()
        compose.waitForIdle()
        assertEquals("완료 칩은 취소를 데려오지 않는다", 2, rows())
        compose.onNodeWithText("끝난 작업 1").assertIsDisplayed()
    }

    // 숨겨서 비었을 때는 일이 사라진 것이 아니라고 말하고, 한 번에 되돌린다.
    @Test
    fun hidingFinishedWorkSaysItIsStillThereAndOffersTheWayBack() {
        start(
            ledger.copy(
                tasks = ledger.tasks.filter { it.status == ChatTaskStatus.COMPLETED },
                counts = mapOf(ChatTaskStatus.COMPLETED to 2),
            ),
        )
        compose.onNodeWithTag("chat.tasks.hideFinished").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.empty.finishedHidden").assertIsDisplayed()
        assertEquals(0, rows())

        compose.onNodeWithTag("chat.tasks.empty.undo").performClick()
        compose.waitForIdle()
        assertEquals("되돌리면 그대로 있다", 2, rows())
    }

    // 취소만 남은 원장을 숨겨도 같은 말을 한다 — 「없다」가 아니라 「숨겼다」.
    // 취소한 일을 지워진 것으로 보이게 하면 안 되는 자리다.
    @Test
    fun hidingAnAllCancelledLedgerStillSaysTheRowsAreThere() {
        start(
            ledger.copy(
                tasks = ledger.tasks.filter { it.status == ChatTaskStatus.CANCELLED },
                counts = mapOf(ChatTaskStatus.CANCELLED to 1),
            ),
        )
        compose.onNodeWithTag("chat.tasks.hideFinished").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.empty.finishedHidden").assertIsDisplayed()
        assertEquals(0, rows())

        compose.onNodeWithTag("chat.tasks.empty.undo").performClick()
        compose.waitForIdle()
        assertEquals("되돌리면 그대로 있다", 1, rows())
    }

    // 고른 상태의 줄이 없어서 비었을 때는 숨김 탓으로 돌리지 않는다. 목록이
    // 일부만 온 원장(truncated)에서 실제로 일어나는 경우다.
    @Test
    fun aStatusWithNoRowsSaysSoWithoutBlamingTheHide() {
        start(ledger.copy(counts = ledger.counts + (ChatTaskStatus.PLANNED to 3), truncated = true))
        compose.onNodeWithTag("chat.tasks.truncated").assertIsDisplayed()

        compose.onNodeWithTag("chat.tasks.filter.planned").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.empty.filtered").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.empty.finishedHidden").assertCountEquals(0)

        compose.onNodeWithTag("chat.tasks.empty.undo").performClick()
        compose.waitForIdle()
        assertEquals(6, rows())
    }

    // ── 이 기기가 맨 위에 두는 작업 ─────────────────────────────────────────

    /**
     * 목록에 그려진 한 작업 줄의 위쪽 좌표.
     *
     * 카드가 `clickable` 이라 자손 의미가 합쳐지므로(그 줄의 testTag 는 합친
     * 트리에 없다) 줄 안쪽은 `useUnmergedTree` 로 본다. 순서는 좌표로 재는
     * 것이 트리 순서를 믿는 것보다 정확하다.
     */
    private fun topOfRow(taskId: String): Float =
        compose.onNodeWithTag("chat.tasks.item.pin.$taskId", useUnmergedTree = true)
            .getUnclippedBoundsInRoot().top.value

    private fun pin(taskId: String) {
        compose.onNodeWithTag("chat.tasks.item.pin.$taskId", useUnmergedTree = true).performClick()
        compose.waitForIdle()
    }

    // 고정하면 그 줄이 맨 위로 오고, 올라갔다는 것을 아이콘의 색·채움뿐 아니라
    // 말로도 적는다. 목록의 구성은 그대로다 — 순서만 바뀐다.
    @Test
    fun pinningATaskPutsItAtTheTopAndSaysSoInAWord() {
        start()
        assertEquals("원장의 여섯 줄", 6, rows())
        assertTrue("고정 전에는 세션이 준 자리", topOfRow("t-done2") > topOfRow("t-blocked"))
        compose.onAllNodesWithTag("chat.tasks.item.pinned.t-done2", useUnmergedTree = true)
            .assertCountEquals(0)

        pin("t-done2")

        assertEquals("줄이 늘지도 줄지도 않는다", 6, rows())
        assertTrue("고정한 줄이 맨 위", topOfRow("t-done2") < topOfRow("t-blocked"))
        compose.onNodeWithTag("chat.tasks.item.pinned.t-done2", useUnmergedTree = true)
            .assertTextContains("고정")
    }

    // 다시 누르면 세션이 준 자리로 돌아간다 — 고정은 순서에 대한 이 기기의
    // 메모일 뿐이므로, 되돌릴 것도 순서뿐이다.
    @Test
    fun unpinningPutsTheRowBackWhereTheSessionHadIt() {
        start()
        val gap = topOfRow("t-done2") - topOfRow("t-blocked")

        pin("t-done2")
        pin("t-done2")

        assertEquals("원래 간격 그대로", gap, topOfRow("t-done2") - topOfRow("t-blocked"), 0.5f)
        compose.onAllNodesWithTag("chat.tasks.item.pinned.t-done2", useUnmergedTree = true)
            .assertCountEquals(0)
    }

    // 고정은 필터 **위**의 순서이고 필터를 넘는 통행권이 아니다: 숨긴 끝난
    // 작업은 고정되어 있어도 목록으로 돌아오지 않는다.
    @Test
    fun aPinDoesNotPullARowPastTheFilter() {
        start()
        pin("t-done2")
        assertTrue(topOfRow("t-done2") < topOfRow("t-blocked"))

        compose.onNodeWithTag("chat.tasks.hideFinished").performClick()
        compose.waitForIdle()

        assertEquals("끝난 세 줄(완료 2·취소 1)이 빠진다", 3, rows())
        compose.onAllNodesWithTag("chat.tasks.item.pin.t-done2", useUnmergedTree = true)
            .assertCountEquals(0)
    }

    // ── 한 작업으로 들어가기 ────────────────────────────────────────────────

    // 작업을 고르면 레일이 한 칸 더 밀린다: 목록이 왼쪽으로 옮겨 가 그 자리에
    // 남고, 상세가 오른쪽 절반으로 들어오고, 대화는 창 밖으로 빠진다.
    @Test
    fun tappingATaskSlidesTheRailToTheDetailBesideTheList() {
        start()
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail").assertIsDisplayed()
        // 목록은 어디로 가지 않는다 — 다음 작업은 여기서 바로 고른다.
        compose.onNodeWithTag("chat.tasks.panel").assertIsDisplayed()
        // 대화는 두 칸 떨어져 있어 같은 화면에 서지 않는다.
        compose.onAllNodesWithTag("chat.messages.pane").assertCountEquals(0)
        // 어느 작업인지가 화면에 있다 — 보내는 메시지가 그 id 로 부른다.
        compose.onNodeWithTag("chat.tasks.detail.id").assertTextContains("t-blocked", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.question").assertTextContains("CI 가 막혔다", substring = true)

        val window = widthOf("chat.screen")
        assertRatio("작업 목록", widthOf("chat.tasks.panel") / window, 0.5f)
        assertRatio("상세", widthOf("chat.tasks.detail") / window, 0.5f)
        // 상세는 오른쪽 절반에서 시작한다.
        val detail = compose.onNodeWithTag("chat.tasks.detail").getUnclippedBoundsInRoot()
        assertRatio("상세의 왼쪽 가장자리", detail.left.value / window, 0.5f)
    }

    // 뒤로는 작업 목록으로 돌아간다 — 들어온 그 걸음만 되돌린다.
    @Test
    fun backReturnsToTheTaskList() {
        start()
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.back").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.list").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.detail").assertCountEquals(0)
    }

    // 기록에 없는 칸은 비워 두지도, 채워 넣지도 않는다 — 빈 줄은 사람이 답으로
    // 읽는다.
    @Test
    fun anUnrecordedFieldSaysSoRatherThanLookingBlank() {
        start()
        compose.onNodeWithText("도는 작업").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.question").assertTextContains("기록에 적혀 있지 않아요.")
    }

    // 끝난 작업은 답변을 받지 않는다(세션 플랫폼 AC-N7 보완) — 완료든 취소든 선택지도
    // 입력 칸도 저장 버튼도 없고, 다음 걸음이 채팅의 새 작업이라는 한 줄만 있다.
    @Test
    fun aFinishedTaskOffersNoRequestBox() {
        start()
        for (title in listOf("끝난 작업 1", "그만둔 작업")) {
            compose.onNodeWithText(title).performClick()
            compose.waitForIdle()

            compose.onNodeWithTag("chat.tasks.detail.closed").assertTextContains(CHAT_TASK_CLOSED_NOTE)
            compose.onAllNodesWithTag("chat.tasks.detail.field").assertCountEquals(0)
            compose.onAllNodesWithTag("chat.tasks.detail.store").assertCountEquals(0)
            compose.onAllNodesWithTag("chat.tasks.detail.noChoices").assertCountEquals(0)

            compose.onNodeWithTag("chat.tasks.detail.back").performClick()
            compose.waitForIdle()
        }
    }

    // 검토 중이 아닌 작업은 답변을 받지 않는다(세션 플랫폼 AC-N7 보완, 2026-12-12) —
    // 아무도 묻지 않았으므로 입력 칸도 보내기 버튼도 없고, 더할 말은 채팅으로 하라는
    // 한 줄만 있다.
    @Test
    fun aTaskNotInReviewOffersNoAnswerBox() {
        start()
        compose.onNodeWithText("도는 작업").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.notInReview").assertTextContains(CHAT_TASK_NOT_IN_REVIEW_NOTE)
        compose.onAllNodesWithTag("chat.tasks.detail.field").assertCountEquals(0)
        compose.onAllNodesWithTag("chat.tasks.detail.store").assertCountEquals(0)
        compose.onAllNodesWithTag("chat.tasks.detail.closed").assertCountEquals(0)
    }

    // ── 보낼 문장 ───────────────────────────────────────────────────────────

    // 세션이 올려 둔 선택지를 누르면 저장하지 않고 요청 칸을 채운다. 앱에는
    // 상태별 목록이 없으므로, 선택지가 없으면 없다고 말하고 자유 입력만 남는다.
    @Test
    fun aStoredChoiceFillsTheRequestWithoutStoringIt() {
        start(
            ledger.copy(
                tasks = ledger.tasks.map {
                    if (it.id == "t-blocked") {
                        it.copy(
                            choices = listOf(
                                ChatTaskChoice(
                                    label = "CI 로그 확인 요청",
                                    requestText = "방금 실패한 CI 로그에서 어디서 멈췄는지 알려 줘.",
                                ),
                            ),
                            choiceTurnId = 3L,
                        )
                    } else {
                        it
                    }
                },
            ),
        )
        openBlocked()

        compose.onAllNodesWithTag("chat.tasks.detail.choice").onFirst().performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.field")
            .assertTextContains("어디서 멈췄는지", substring = true)
        assertEquals("고르는 것은 저장하는 것이 아니다", 0, stores)
    }

    @Test
    fun noOfferedChoicesSaysSoAndKeepsFreeText() {
        start()
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.noChoices").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.detail.choice").assertCountEquals(0)
        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("직접 쓴 요청")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()
        assertEquals(1, stores)
    }

    @Test
    fun aTypedRequestIsStoredForTheTaskOnScreen() {
        start()
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("내가 직접 쓴 요청")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()

        assertEquals(1, stores)
    }

    // 빈 요청으로는 저장할 수 없다.
    @Test
    fun anEmptyRequestCannotBeStored() {
        start()
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()

        assertEquals(0, stores)
    }

    // 답이 오는 중에도 저장된다 — 요청은 턴으로 가지 않고 원장으로 간다.
    @Test
    fun aRequestIsStorableWhileAReplyIsBeingWritten() {
        start(chat = ChatUiState(hasLoaded = true, pending = ChatPending()))
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("지금 저장해 줘")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()

        assertEquals("답을 쓰는 중이어도 저장된다", 1, stores)
    }

    // 저장됐다는 말은 처리됐다는 말이 아니다.
    @Test
    fun theStoredNoteSaysWaitingNotDone() {
        start(
            taskReviewAnswer = ChatTaskReviewAnswerUiState(
                taskId = "t-blocked",
                stored = ChatTaskTurnRef(id = 11, request = "요청"),
            ),
        )
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.stored").assertIsDisplayed()
        compose.onNodeWithText("답변 보냄 · 모니터가 이어서 확인해요 · 처리됐다는 뜻은 아니에요").assertIsDisplayed()
        compose.onAllNodesWithText("처리됨").assertCountEquals(0)
    }

    // 대기 중인 요청 수는 원장이 센 것을 그대로 보여 준다.
    @Test
    fun waitingRequestsAreShownAsTheLedgerCountsThem() {
        start(
            ledger.copy(
                tasks = ledger.tasks.map {
                    if (it.id == "t-blocked") {
                        it.copy(waiting = ChatTaskWaiting(turnId = 9, question = "어디까지?"))
                    } else {
                        it
                    }
                },
            ),
        )
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.waitingRequests")
            .assertTextContains("확인 대기", substring = true)
    }

    // 실패는 쓴 말을 지우지 않는다 — 이유를 말하고 다시 저장하기를 내민다.
    @Test
    fun aRefusedRequestKeepsTheWordsAndOffersARetry() {
        start(taskReviewAnswer = ChatTaskReviewAnswerUiState(taskId = "t-blocked", error = ChatTaskReviewAnswerError.UNREACHABLE))
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("다시 보낼 요청")
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.error").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.field").assertTextContains("다시 보낼 요청", substring = true)
        compose.onNodeWithText("다시 보내기").assertIsDisplayed()

        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()
        assertEquals("다시 보내기는 보낼 수 있다", 1, stores)
    }

    // 저장됐다는 말은 저장한 그 작업 아래에만 뜬다.
    @Test
    fun anotherTasksOutcomeIsNotShownUnderThisTask() {
        start(
            taskReviewAnswer = ChatTaskReviewAnswerUiState(
                taskId = "t-review",
                stored = ChatTaskTurnRef(id = 12, request = "다른 작업"),
            ),
        )
        openBlocked()

        compose.onAllNodesWithTag("chat.tasks.detail.stored").assertCountEquals(0)
        compose.onNodeWithTag("chat.tasks.detail.hint").assertIsDisplayed()
    }

    // 다른 작업으로 들어가면 요청 칸은 비어 있다 — 앞 작업에 쓰던 말이 다음
    // 작업의 요청으로 나가지 않는다.
    @Test
    fun openingAnotherTaskStartsFromAnEmptyRequest() {
        start()
        openBlocked()
        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("막힌 작업에 쓰던 말")
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.back").performClick()
        compose.waitForIdle()
        compose.onNodeWithText("검토 대기").performClick()
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.id").assertTextContains("t-review", substring = true)
        // 빈 칸이라 길잡이 문구가 다시 보이고, 앞 작업에 쓰던 말은 화면에 없다.
        compose.onNodeWithText("직접 쓰거나 위에서 골라요").assertIsDisplayed()
        compose.onAllNodesWithText("막힌 작업에 쓰던 말").assertCountEquals(0)
    }

    private fun widthOf(tag: String): Float {
        val bounds = compose.onNodeWithTag(tag).getUnclippedBoundsInRoot()
        return (bounds.right - bounds.left).value
    }

    // 고른 문장은 그 선택지를 본 작업 version 과 함께 저장으로 간다. 그리고 그
    // 초안을 사람이 고치면 출처가 떨어져 자유 입력으로 간다 — 세션에게 「내
    // 문장이 돌아왔다」고 잘못 말하지 않는다.
    @Test
    fun aPickedSentenceCarriesItsBasisAndAnEditedOneDoesNot() {
        start(withChoice())
        openBlocked()

        compose.onAllNodesWithTag("chat.tasks.detail.choice").onFirst().performClick()
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()
        assertEquals("고른 선택지가 제시된 turn 이 함께 간다", 3L, sentPick)

        // 같은 문장을 고른 뒤 한 글자를 덧붙이면 그것은 사람의 말이다.
        compose.onAllNodesWithTag("chat.tasks.detail.choice").onFirst().performClick()
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("!")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()
        assertEquals("고친 초안은 출처 없이 간다", 0L, sentPick)
    }

    // 작업이 움직여 선택지가 낡았다는 거절은 다른 실패와 다른 말을 하고, 쓴 말을
    // 지우지 않는다 — 그대로 다시 저장할 수 있다.
    @Test
    fun aStalePickSaysSoAndKeepsTheWords() {
        start(taskReviewAnswer = ChatTaskReviewAnswerUiState(taskId = "t-blocked", error = ChatTaskReviewAnswerError.STALE_CHOICE))
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("내가 쓴 요청")
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.error").assertTextContains("선택지", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.field").assertTextContains("내가 쓴 요청", substring = true)
        compose.onNodeWithText("다시 보내기").assertIsDisplayed()
    }

    // ── 이력은 맨 아래, 접힌 채로 ───────────────────────────────────────────

    // 실제 진입점으로 한 작업에 들어간다: 이력은 **맨 아래에 접혀** 있고 조회가
    // 0이며, 묻는 것과 보낼 문장·요청 칸은 이미 화면에 있다. 상세에 들어가는
    // 일이 긴 대화를 읽어 오는 일이 되지 않는다.
    @Test
    fun steppingIntoATaskReadsNoExchangeAndStillShowsWhatIsBeingAsked() {
        start(turns = ChatTaskTurnsUiState())
        openBlocked()

        assertEquals("상세 진입만으로는 이력을 읽지 않는다", 0, turnLoads)
        compose.onNodeWithTag("chat.tasks.detail.question").assertTextContains("CI 가 막혔다", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.criteria").assertTextContains("CI 가 초록이면 끝", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.field").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.store").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.detail.turns.loading").assertCountEquals(0)
    }

    // 요청을 저장해도 이력은 읽지 않는다 — 저장은 그 작업의 다음 턴이 되고,
    // 접힌 영역은 접힌 채다.
    @Test
    fun storingARequestReadsNoExchange() {
        start(turns = ChatTaskTurnsUiState())
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("이거 해 줘")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()

        assertEquals(1, stores)
        assertEquals("저장은 이력 조회가 아니다", 0, turnLoads)
    }

    // 펼치면 그 작업의 이력만 한 번 읽는다.
    @Test
    fun theFirstOpenReadsTheOpenTasksExchangeOnce() {
        start(turns = ChatTaskTurnsUiState())
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").performClick()
        compose.waitForIdle()
        assertEquals(1, turnLoads)
    }

    // 작업을 바꾸면 이력은 다시 접힌다 — 앞 작업에서 펼쳐 둔 것이 다음 작업에
    // 따라와 그 작업의 이력을 멋대로 읽지 않는다.
    @Test
    fun switchingTasksClosesTheExchangeAgain() {
        start(turns = ChatTaskTurnsUiState())
        openBlocked()
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").performClick()
        compose.waitForIdle()
        val afterFirstOpen = turnLoads

        compose.onNodeWithTag("chat.tasks.detail.back").performClick()
        compose.waitForIdle()
        compose.onNodeWithText("검토 대기").performClick()
        compose.waitForIdle()

        assertEquals("다른 작업은 접힌 채로 열린다", afterFirstOpen, turnLoads)
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.detail.turns.empty").assertCountEquals(0)
    }

    // ── 선택지 위의, 그 선택지를 올린 턴 ───────────────────────────────────

    /** 상세에 보이는 노드의 위쪽 좌표. 위아래 순서를 좌표로 확인한다. */
    private fun topOf(tag: String): Float =
        compose.onNodeWithTag(tag).getUnclippedBoundsInRoot().top.value

    // 실제 넓은 창에서 한 작업에 들어간다. 이력은 접혀 있고, 선택지 **바로
    // 위**에 그 선택지를 올린 턴의 보낸 요청 → 설명 → 질문이 그 순서로 보인다.
    //
    // 이 픽스처의 열린 턴(waiting)은 일부러 다른 질문을 들고 있다 — 화면에
    // 보이는 질문은 선택지를 올린 그 턴의 것이어야 하고, 두 개가 함께 보이거나
    // 열린 턴의 것으로 대체되어서는 안 된다.
    @Test
    fun aCollapsedDetailShowsTheOfferingTurnAboveItsChoices() {
        start(withChoice(), turns = ChatTaskTurnsUiState())
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.choiceTurn").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.detail.choiceTurn.request")
            .assertTextContains("CI 가 왜 빨간지 봐 줘", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.choiceTurn.explanation")
            .assertTextContains("의존성 해석에서 멈췄어요", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.choiceTurn.question")
            .assertTextContains("재실행만 할까요", substring = true)

        val request = topOf("chat.tasks.detail.choiceTurn.request")
        val explanation = topOf("chat.tasks.detail.choiceTurn.explanation")
        val question = topOf("chat.tasks.detail.choiceTurn.question")
        val choice = topOf("chat.tasks.detail.choice")
        assertTrue("보낸 요청 → 설명: $request < $explanation", request < explanation)
        assertTrue("설명 → 질문: $explanation < $question", explanation < question)
        assertTrue("질문 → 선택지: $question < $choice", question < choice)
        assertTrue("선택지 → 요청 칸", choice < topOf("chat.tasks.detail.field"))

        // 질문은 한 번만 보인다: 위의 「묻는 것」 칸은 그 자리를 비켜 준다.
        compose.onAllNodesWithTag("chat.tasks.detail.question").assertCountEquals(0)
        // 그리고 열린 턴의 질문이 그 자리에 올라오지 않는다.
        compose.onAllNodesWithText("CI 가 막혔다").assertCountEquals(0)
        // 이 셋은 작업 목록이 들고 온 것이라, 보여 주는 데 이력 조회가 0이다.
        // 이력은 여전히 맨 아래에 접혀 있다(스크롤 밖일 수 있어 존재로 본다 —
        // 접힘 자체는 위의 이력 시험들이 따로 고정한다).
        assertEquals("접힌 이력은 읽지 않는다", 0, turnLoads)
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").assertExists()
        compose.onAllNodesWithTag("chat.tasks.detail.turns.loading").assertCountEquals(0)
    }

    // 묶음이 떠 있어도 자유 입력과 저장은 그대로다 — 고르지 않고 직접 쓰는 길이
    // 막히지 않는다.
    @Test
    fun aFreeRequestStillStoresWithTheOfferingTurnOnScreen() {
        start(withChoice(), turns = ChatTaskTurnsUiState())
        openBlocked()

        compose.onNodeWithTag("chat.tasks.detail.field").performTextInput("직접 쓴 요청")
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.store").performClick()
        compose.waitForIdle()

        assertEquals(1, stores)
        assertEquals("직접 쓴 말에는 출처가 없다", 0L, sentPick)
        assertEquals("저장은 이력 조회가 아니다", 0, turnLoads)
    }

    // 선택지가 없는 작업으로 바꾸면 묶음은 함께 사라지고 「묻는 것」 칸이 전처럼
    // 돌아온다 — 앞 작업의 턴이 쓴 말이 다음 작업에 남지 않는다.
    @Test
    fun switchingToATaskWithoutChoicesDropsTheOfferingTurn() {
        start(withChoice(), turns = ChatTaskTurnsUiState())
        openBlocked()
        compose.onNodeWithTag("chat.tasks.detail.choiceTurn").assertIsDisplayed()

        compose.onNodeWithTag("chat.tasks.detail.back").performClick()
        compose.waitForIdle()
        compose.onNodeWithText("검토 대기").performClick()
        compose.waitForIdle()

        compose.onAllNodesWithTag("chat.tasks.detail.choiceTurn").assertCountEquals(0)
        compose.onAllNodesWithText("CI 가 왜 빨간지 봐 줘").assertCountEquals(0)
        compose.onNodeWithTag("chat.tasks.detail.question")
            .assertTextContains("기록에 적혀 있지 않아요.", substring = true)
        compose.onNodeWithTag("chat.tasks.detail.noChoices").assertIsDisplayed()
    }

    /** 막힌 작업에 선택지 하나를 올려 둔 원장. */
    private fun withChoice(): ChatTasksUiState = ledger.copy(
        tasks = ledger.tasks.map {
            if (it.id == "t-blocked") {
                it.copy(
                    choices = listOf(
                        ChatTaskChoice(
                            label = "CI 로그 확인 요청",
                            requestText = "방금 실패한 CI 로그에서 어디서 멈췄는지 알려 줘.",
                        ),
                    ),
                    // 선택지가 제시된 turn. 픽은 이것을 들고 가고, 플랫폼은 이
                    // turn 이 아직 작업의 최신인지로 낡음을 판정한다.
                    choiceTurnId = 3L,
                    // 그 **같은 turn** 이 한 말. 선택지 위에 올라가는 세 가지는
                    // 여기서만 오고, 열린 턴(waiting)이나 이력의 마지막 턴에서
                    // 오지 않는다 — 이 픽스처의 waiting 은 일부러 다른 말이다.
                    choiceTurn = ChatTaskChoiceTurn(
                        request = "CI 가 왜 빨간지 봐 줘",
                        explanation = "계측 잡이 의존성 해석에서 멈췄어요.",
                        question = "재실행만 할까요, 고칠까요?",
                    ),
                )
            } else {
                it
            }
        },
    )

    private fun assertRatio(what: String, got: Float, want: Float) {
        assertTrue("$what 가 창 폭의 $want 배여야 한다 (실측 $got)", abs(got - want) <= 0.02f)
    }

    // ── 목록이 언제 읽힌 것인지 ────────────────────────────────────────────

    /** 화면이 쓰는 그 형식으로 이 기기에서 그 시각을 적은 문자열. */
    private fun shown(at: Instant): String =
        DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).format(at.atZone(ZoneId.systemDefault()))

    // 목록 위에 「마지막 갱신 HH:MM」이 있고, 그 시각은 **이 목록을 읽어 온**
    // 시각이다(지금 시각이 아니다) — 패널이 조용히 폴링하는 화면에서 사람이
    // 「이게 지금 상태인가」를 물을 수 있는 유일한 자리다.
    @Test
    fun theTaskListSaysWhenItWasRead() {
        val read = Instant.parse("2026-11-29T01:31:00Z")
        start(tasks = ledger.copy(lastRefreshedAt = read))

        compose.onNodeWithTag("chat.tasks.lastRefreshed")
            .assertIsDisplayed()
            .assertTextContains("마지막 갱신 ${shown(read)}")
    }

    // 첫 읽기가 아직 답하지 않았으면 말할 시각이 없다 — 「불러오는 중」 위에
    // 아무 시각도 올리지 않는다.
    @Test
    fun beforeAnyReadThereIsNoTimeOnScreen() {
        start(tasks = ChatTasksUiState())

        compose.onNodeWithTag("chat.tasks.loading").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.lastRefreshed").assertCountEquals(0)
    }

    // 읽기가 실패해 목록이 치워졌으면 시각도 없다 — 치우지 않으면 오류 문구
    // 위에서 「없는 목록」의 나이를 읽게 된다. (뷰모델이 함께 비우고, 화면은
    // 그 빈 값을 그대로 지킨다.)
    @Test
    fun anUnreadableLedgerShowsNoTimeEither() {
        start(tasks = ChatTasksUiState(hasLoaded = true, error = ChatTaskError.UNREACHABLE))

        compose.onNodeWithTag("chat.tasks.error").assertIsDisplayed()
        compose.onAllNodesWithTag("chat.tasks.lastRefreshed").assertCountEquals(0)
    }

    // 행이 없는 것도 읽기의 결과다 — 「아직 기록된 작업이 없어요」를 보는
    // 사람이 가장 묻고 싶은 것이 바로 그 시각이므로 함께 보인다.
    @Test
    fun anEmptyListStillSaysWhenItWasRead() {
        val read = Instant.parse("2026-11-29T02:05:00Z")
        start(tasks = ChatTasksUiState(sessionId = "cx1", hasLoaded = true, lastRefreshedAt = read))

        compose.onNodeWithTag("chat.tasks.empty").assertIsDisplayed()
        compose.onNodeWithTag("chat.tasks.lastRefreshed")
            .assertTextContains("마지막 갱신 ${shown(read)}")
    }
}
