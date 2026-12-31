package com.dlddu.pocketaide.chat

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 작업 상세를 **처음 열 때** 검토 자료가 상세와 함께 오는지 관찰한다
// (PRD-AI채팅 AC10, 검토 자료).
//
// 고치기 전의 현상: 제목·「무엇을 · 왜」·「완료 기준」은 작업 행에 이미 있어
// 첫 프레임에 그려지고, 검토 자료만 자기 영역에서 따로 도는 스피너를 거쳐
// 뒤늦게 채워졌다 — 한 화면이 다 그려진 뒤 그 안에서 두 번째 화면이 로딩되는
// 것처럼 보인다. 여기서 세는 것은 **화면에 실제로 그려진 것**이다: 답이 오기
// 전에는 상세의 내용이 **하나도** 없고 로딩 하나만 있으며, 답이 오면 제목·기본
// 정보·검토 자료가 **같은 프레임에** 함께 나타난다.
//
// 네 가지를 가른다.
//
//  (1) **첫 진입** — 답이 오기 전에는 상세 전체가 하나의 로딩 상태다. 제목·기본
//      정보가 먼저 나타나지 않고, 검토 자료 영역만의 스피너도 없다. 돌아갈 길
//      (뒤로)은 그 동안에도 있다.
//  (2) **답이 온 뒤** — 제목·기본 정보·검토 자료가 함께 있고 로딩은 사라진다.
//  (3) **실패** — 읽지 못한 이유와 「다시 시도」가 보이고, 상세는 빈 영역이 아닌
//      제 모습으로 서 있다. 다시 시도는 같은 하나의 로딩 상태로 돌아간다.
//  (4) **로딩 중 작업 전환** — 아직 이전 작업의 답을 들고 있는 동안 다른 작업을
//      열면, 그 자료도 그 제목도 남지 않고 새 작업의 로딩 상태가 선다.
//
// 그리고 #425 의 약속을 함께 고정한다: 로딩 중에도 답이 온 뒤에도 「주고받은
// 내용」은 읽히지 않고, 사용자가 펼칠 때 비로소 읽힌다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskDetailMaterialsLoadingTest {
    @get:Rule
    val compose = createComposeRule()

    private var materialLoads = 0
    private var materialRetries = 0
    private var turnLoads = 0

    private fun task(id: String = "t1", title: String = "검토 대상") = ChatTask(
        id = id,
        title = title,
        status = ChatTaskStatus.REVIEW,
        description = "작업 $id 가 무엇을 why",
        completionCriteria = "작업 $id 는 머지되면 끝",
        turnsTotal = 3,
        // 회차 관측도 작업 행이 들고 오는 값이다. 자료와 함께 오지 않으면
        // 「본문은 떴는데 검토 자료만 아직」이 이 칸으로 되살아나므로, 이것도
        // 같은 게이트 안에 있는지 함께 센다.
        observation = TaskObservation(
            turnId = 3,
            observedAt = "2026-12-17 07:00",
            owner = "monitor-1",
            evidence = "작업 $id 의 처리 결과",
            next = "작업 $id 의 다음 확인 조건",
        ),
    )

    /** 그 작업의 자료가 실제로 있는 답. 첫 줄은 제목이 기록된 PR 이다. */
    private fun answer(taskId: String, pr: Int) = ChatTaskMaterials(
        taskId = taskId,
        sessionId = "worker-1",
        artifacts = listOf(
            ChatTaskArtifact(
                ref = "https://github.com/dlddu/pocket-aide/pull/$pr",
                url = "https://github.com/dlddu/pocket-aide/pull/$pr",
                title = "작업 $taskId 의 PR",
                repo = "dlddu/pocket-aide",
                number = pr,
                turnId = 2,
            ),
        ),
        decisionsRecorded = false,
        tradeoffsRecorded = false,
        foldedThrough = 3,
    )

    private var approvalLoads = 0

    /** 읽기 전 — 아직 아무 답도 오지 않은 자리. 작업을 여는 순간의 상태다. */
    private val unread = ChatTaskMaterialsUiState()

    /**
     * 수동 승인 읽기의 같은 자리 상태(사용자 결정 2026-12-21, (A) 방식).
     *
     * 상세의 한 로딩 상태에는 검토 자료뿐 아니라 **그 PR 들이 사람에게서 기다리는
     * 것**도 든다. 이 시험들이 움직이는 손잡이는 자료 하나이므로, 승인 쪽은 그
     * 자료와 **같은 걸음으로** 답한 것으로 둔다 — 실제 화면에서도 뷰모델이 작업을
     * 열 때 둘을 함께 읽기 시작하고, 둘 중 하나만 답한 경우는 아래
     * [theDetailKeepsOneLoadingStateUntilTheManualApprovalAnswerArrivesToo] 가
     * 따로 고정한다.
     */
    private fun mirrorOf(materials: ChatTaskMaterialsUiState) = ChatTaskManualApprovalUiState(
        taskId = materials.taskId,
        hasLoaded = materials.hasLoaded,
        readError = if (materials.error != null) ChatManualApprovalReadError.UNREACHABLE else null,
    )

    /**
     * 실제 상세 창. 창은 영역 전체가 들어갈 만큼 높게 둬서 레이아웃 탓에 판정이
     * 깨지지 않게 한다. 돌려받은 설정자로 작업·자료 상태를 밖에서 움직이고, 셋째
     * 설정자는 수동 승인 쪽만 따로 세울 때 쓴다(null 이면 자료를 따라간다).
     */
    private fun start(
        task: ChatTask = task(),
        materials: ChatTaskMaterialsUiState = unread,
    ): Triple<
        (ChatTask) -> Unit,
        (ChatTaskMaterialsUiState) -> Unit,
        (ChatTaskManualApprovalUiState?) -> Unit,
        > {
        var openTask by mutableStateOf(task)
        var state by mutableStateOf(materials)
        var approval by mutableStateOf<ChatTaskManualApprovalUiState?>(null)
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(900.dp, 3600.dp))) {
                var draft by remember { mutableStateOf("") }
                var turnsOpen by remember { mutableStateOf(false) }
                ChatTaskDetailPane(
                    task = openTask,
                    draft = draft,
                    onDraftChange = { draft = it },
                    onChoicePicked = {},
                    request = ChatTaskReviewAnswerUiState(),
                    onStore = {},
                    turns = ChatTaskTurnsUiState(),
                    turnsOpen = turnsOpen,
                    onToggleTurns = { turnsOpen = !turnsOpen },
                    onLoadTurns = { turnLoads++ },
                    onRetryTurns = {},
                    onLoadMoreTurns = {},
                    materials = state,
                    onLoadMaterials = { materialLoads++ },
                    onRetryMaterials = { materialRetries++ },
                    onOpenArtifact = {},
                    manualApproval = approval ?: mirrorOf(state),
                    onLoadManualApproval = { approvalLoads++ },
                    onRetryManualApproval = {},
                    onRequestManualApproval = { _, _ -> },
                    onDecideManualApproval = { _, _, _ -> },
                    onBack = {},
                )
            }
        }
        compose.waitForIdle()
        // 타입을 적어 둔다 — `to` 로 묶으면 추론이 기대 타입을 타고 들어가지
        // 못해 `it` 이 풀리지 않는다.
        val setTask: (ChatTask) -> Unit = { openTask = it }
        val setMaterials: (ChatTaskMaterialsUiState) -> Unit = { state = it }
        val setApproval: (ChatTaskManualApprovalUiState?) -> Unit = { approval = it }
        return Triple(setTask, setMaterials, setApproval)
    }

    // 태그의 있음·없음은 **합치지 않은** 트리에서 센다. `clickable` 이 붙은 줄은
    // 자손 의미를 합쳐 합친 트리에서 자식 태그를 지우므로(PR #413·#440 에서 두 번
    // 밟은 함정), 합친 트리로 세면 「없다」가 「합쳐졌다」와 구별되지 않는다.
    private fun absent(tag: String) =
        compose.onAllNodesWithTag(tag, useUnmergedTree = true).assertCountEquals(0)

    private fun present(tag: String) =
        compose.onAllNodesWithTag(tag, useUnmergedTree = true).assertCountEquals(1)

    // (1) 답이 오기 전에는 상세가 하나의 로딩 상태다. 제목도 기본 정보도 먼저
    // 나타나지 않으므로, 「본문은 떴는데 검토 자료만 아직」인 순간이 없다. 읽기는
    // 자료 영역이 그려져서가 아니라 **작업이 열려서** 시작되므로, 로딩 중에도 한
    // 번 요청돼 있다.
    @Test
    fun theDetailIsOneLoadingStateUntilTheMaterialsAnswerArrives() {
        start()

        present("chat.tasks.detail.loading")
        absent("chat.tasks.detail.title")
        absent("chat.tasks.detail.description")
        absent("chat.tasks.detail.criteria")
        absent("chat.tasks.detail.round.observed")
        absent("chat.tasks.detail.round.next")
        absent("chat.tasks.detail.materials")
        // 자료 영역만의 스피너는 더 이상 없다 — 그것이 「따로 로딩」의 모양이었다.
        absent("chat.tasks.detail.materials.loading")
        // 수동 승인도 같은 게이트 안이다(사용자 결정 2026-12-21): 영역도, 그
        // 영역만의 스피너도 아직 없다.
        absent("chat.tasks.detail.manualApproval")
        absent("chat.tasks.detail.manualApproval.loading")
        // 읽기는 상세를 연 것으로 시작한다. 두 영역이 아직 그려지지 않았어도
        // 요청은 나가 있어야 한다 — 그러지 않으면 이 로딩은 영원히 끝나지 않는다.
        assertEquals(1, materialLoads)
        assertEquals(1, approvalLoads)
        // 돌아갈 길은 로딩 중에도 있다.
        present("chat.tasks.detail.back")
        // 그리고 이력은 여전히 읽히지 않는다.
        assertEquals(0, turnLoads)
    }

    // (2) 답이 오면 제목·기본 정보·검토 자료가 함께 서고 로딩은 사라진다.
    @Test
    fun theTitleTheLedgerFieldsAndTheMaterialsArriveTogether() {
        val (_, setMaterials) = start()

        compose.runOnIdle {
            setMaterials(
                ChatTaskMaterialsUiState(taskId = "t1", materials = answer("t1", 440), hasLoaded = true),
            )
        }
        compose.waitForIdle()

        absent("chat.tasks.detail.loading")
        absent("chat.tasks.detail.materials.loading")
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextEquals("검토 대상")
        compose.onNodeWithTag("chat.tasks.detail.description").assertTextEquals("작업 t1 가 무엇을 why")
        compose.onNodeWithTag("chat.tasks.detail.round.next")
            .assertTextEquals("작업 t1 의 다음 확인 조건")
        compose.onNodeWithTag("chat.tasks.detail.materials").performScrollTo()
        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.0.label", useUnmergedTree = true)
            .assertTextEquals("작업 t1 의 PR")
        // 이력은 펼치지 않았으므로 여전히 0건이다.
        assertEquals(0, turnLoads)
    }

    // (3) 읽지 못했으면 이유와 「다시 시도」가 보이고, 상세는 제 모습으로 선다 —
    // 빈 영역도, 끝나지 않는 로딩도 아니다. 다시 시도는 같은 하나의 로딩 상태로
    // 돌아간다(자료 영역만의 두 번째 로딩이 아니다).
    @Test
    fun aRefusalStandsAsTheWholeDetailWithItsReasonAndARetry() {
        val (_, setMaterials) = start()

        compose.runOnIdle {
            setMaterials(ChatTaskMaterialsUiState(taskId = "t1", error = ChatTaskMaterialsError.UNREACHABLE))
        }
        compose.waitForIdle()

        absent("chat.tasks.detail.loading")
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextEquals("검토 대상")
        compose.onNodeWithTag("chat.tasks.detail.materials").performScrollTo()
        compose.onNodeWithTag("chat.tasks.detail.materials.error")
            .assertTextEquals(ChatTaskMaterialsError.UNREACHABLE.message)
        compose.onNodeWithTag("chat.tasks.detail.materials.retry").performClick()
        assertEquals(1, materialRetries)

        // 다시 읽는 중 — 뷰모델이 세우는 상태 그대로.
        compose.runOnIdle { setMaterials(ChatTaskMaterialsUiState(taskId = "t1", isLoading = true)) }
        compose.waitForIdle()

        present("chat.tasks.detail.loading")
        absent("chat.tasks.detail.materials.loading")
        absent("chat.tasks.detail.materials.error")
    }

    // (4) 로딩 중에 다른 작업을 열면 이전 작업의 자료도 제목도 남지 않는다. 뷰모델이
    // 상태를 비우기 전의 한 순간을 그대로 재현한다 — 그 순간에도 새 작업의 로딩
    // 상태가 서야 하고, 이전 작업의 PR 이 새 제목 아래 붙어서는 안 된다.
    @Test
    fun switchingTasksWhileReadingLeavesNothingOfThePreviousTask() {
        val (setTask, setMaterials) = start()
        compose.runOnIdle {
            setMaterials(
                ChatTaskMaterialsUiState(taskId = "t1", materials = answer("t1", 440), hasLoaded = true),
            )
        }
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.materials").performScrollTo()
        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.0.label", useUnmergedTree = true)
            .assertTextEquals("작업 t1 의 PR")

        // 아직 t1 의 답을 들고 있는 그 순간에 t2 가 열린다.
        compose.runOnIdle { setTask(task(id = "t2", title = "다른 작업")) }
        compose.waitForIdle()

        present("chat.tasks.detail.loading")
        absent("chat.tasks.detail.materials")
        absent("chat.tasks.detail.materials.artifact.0.label")
        absent("chat.tasks.detail.title")
        // 그리고 새 작업의 자료를 읽으러 간다.
        assertEquals(2, materialLoads)

        compose.runOnIdle {
            setMaterials(
                ChatTaskMaterialsUiState(taskId = "t2", materials = answer("t2", 441), hasLoaded = true),
            )
        }
        compose.waitForIdle()

        compose.onNodeWithTag("chat.tasks.detail.title").assertTextEquals("다른 작업")
        compose.onNodeWithTag("chat.tasks.detail.materials").performScrollTo()
        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.0.label", useUnmergedTree = true)
            .assertTextEquals("작업 t2 의 PR")
    }

    // 자료가 먼저 와도 수동 승인이 아직이면 상세는 여전히 **하나의 로딩**이다
    // (사용자 결정 2026-12-21, (A) 방식). 둘 중 먼저 온 쪽을 먼저 그리면 그것이
    // 바로 이 AC 가 없앤 「안에서 두 번째로 로딩되는 칸」이 된다 — 그래서 늦게
    // 오는 쪽(GitHub 를 읽는 수동 승인)이 게이트를 함께 잡는다.
    @Test
    fun theDetailKeepsOneLoadingStateUntilTheManualApprovalAnswerArrivesToo() {
        val (_, setMaterials, setApproval) = start()

        // 자료만 먼저 답했다. 수동 승인은 아직 읽는 중이다.
        compose.runOnIdle {
            setApproval(ChatTaskManualApprovalUiState(taskId = "t1", isLoading = true))
            setMaterials(
                ChatTaskMaterialsUiState(taskId = "t1", materials = answer("t1", 440), hasLoaded = true),
            )
        }
        compose.waitForIdle()

        present("chat.tasks.detail.loading")
        absent("chat.tasks.detail.title")
        absent("chat.tasks.detail.materials")
        absent("chat.tasks.detail.manualApproval")

        // 승인 쪽 답이 오면 그때 함께 선다.
        compose.runOnIdle { setApproval(ChatTaskManualApprovalUiState(taskId = "t1", hasLoaded = true)) }
        compose.waitForIdle()

        absent("chat.tasks.detail.loading")
        compose.onNodeWithTag("chat.tasks.detail.title").assertTextEquals("검토 대상")
        compose.onNodeWithTag("chat.tasks.detail.manualApproval").performScrollTo()
        present("chat.tasks.detail.manualApproval")
        // 읽지 못한 것으로 거절돼도 답은 답이다 — 같은 자리에서 게이트가 열린다.
        compose.runOnIdle {
            setApproval(
                ChatTaskManualApprovalUiState(
                    taskId = "t1",
                    readError = ChatManualApprovalReadError.UNREACHABLE,
                ),
            )
        }
        compose.waitForIdle()

        absent("chat.tasks.detail.loading")
        compose.onNodeWithTag("chat.tasks.detail.manualApproval.error").performScrollTo()
        compose.onNodeWithTag("chat.tasks.detail.manualApproval.error")
            .assertTextEquals(ChatManualApprovalReadError.UNREACHABLE.message)
    }

    // 자료가 아무것도 없는 작업도 같은 길을 지난다: 한 번의 로딩 뒤에 네 칸이
    // **바로** 빈 것으로 읽히고(AC10 검증 방법), 로딩이 남아 있지 않다.
    @Test
    fun aTaskWithNothingToReviewReadsAsEmptyRightAfterTheSameOneLoading() {
        val (_, setMaterials) = start()

        present("chat.tasks.detail.loading")
        compose.runOnIdle {
            setMaterials(
                ChatTaskMaterialsUiState(
                    taskId = "t1",
                    materials = ChatTaskMaterials(taskId = "t1", sessionId = "worker-1"),
                    hasLoaded = true,
                ),
            )
        }
        compose.waitForIdle()

        absent("chat.tasks.detail.loading")
        absent("chat.tasks.detail.materials.loading")
        compose.onNodeWithTag("chat.tasks.detail.materials").performScrollTo()
        present("chat.tasks.detail.materials.noArtifacts")
        present("chat.tasks.detail.materials.noTradeoffs")
        present("chat.tasks.detail.materials.noDecisions")
        present("chat.tasks.detail.materials.noOpen")
        assertEquals(0, turnLoads)
    }
}
