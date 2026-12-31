package com.dlddu.pocketaide.chat

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.dlddu.pocketaide.approvals.ApprovalDecision
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 결정 콜백은 기록만 한다 — 어떤 요청도 네트워크로 나가지 않는다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskManualApprovalDecisionTest {
    @get:Rule
    val compose = createComposeRule()

    private val head = "aa11bb22cc33dd44ee55ff6677889900aabbccdd"
    private val otherHead = "bb22cc33dd44ee55ff6677889900aabbccddeeff"
    private val section = "chat.tasks.detail.manualApproval"
    private val decided = mutableListOf<Triple<Int, String, ApprovalDecision>>()
    private var refreshes = 0
    private var approval by mutableStateOf(ChatTaskManualApprovalUiState())

    private fun request(id: String, status: String = "PENDING", decidable: Boolean = true) =
        ChatManualApprovalRequest(
            id = id, status = status, sha = head, state = "success", context = "review/manual-approval",
            requester = "세션", createdAt = 1_800_000_000, decidable = decidable,
        )

    private fun target(
        number: Int,
        sha: String,
        requests: List<ChatManualApprovalRequest>,
        state: String = "",
        requestable: Boolean = false,
    ) = ChatManualApprovalTarget(
        repo = "dlddu/pocket-aide", number = number, state = "open", headSha = sha, baseRef = "main",
        contexts = listOf(
            ChatManualApprovalContext(
                context = "review/manual-approval", state = state, requestable = requestable,
                reason = if (requestable) "" else "pending", requests = requests,
            ),
        ),
    )

    private fun read(vararg targets: ChatManualApprovalTarget) = ChatTaskManualApprovalUiState(
        taskId = "t1",
        approval = ChatTaskManualApproval(taskId = "t1", inReview = true, readable = true, targets = targets.toList()),
        hasLoaded = true,
    )

    private fun start(width: Dp, state: ChatTaskManualApprovalUiState) {
        approval = state
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(width, 800.dp))) {
                ChatTaskDetailPane(
                    task = ChatTask(id = "t1", title = "검토 대상", status = ChatTaskStatus.REVIEW),
                    draft = "",
                    onDraftChange = {},
                    onChoicePicked = {},
                    request = ChatTaskReviewAnswerUiState(),
                    onStore = {},
                    turns = ChatTaskTurnsUiState(),
                    turnsOpen = false,
                    onToggleTurns = {},
                    onLoadTurns = {},
                    onRetryTurns = {},
                    onLoadMoreTurns = {},
                    materials = ChatTaskMaterialsUiState(taskId = "t1", hasLoaded = true),
                    onLoadMaterials = {},
                    onRetryMaterials = {},
                    onOpenArtifact = {},
                    manualApproval = approval,
                    onLoadManualApproval = {},
                    onRetryManualApproval = { refreshes++ },
                    onRequestManualApproval = { _, _ -> },
                    onDecideManualApproval = { target, request, decision ->
                        decided += Triple(target.number, request.id, decision)
                    },
                    onBack = {},
                )
            }
        }
        compose.waitForIdle()
    }

    private fun decidesOnlyTheConfirmedRequest(width: Dp) {
        start(width, read(target(411, head, listOf(request("r-411"))), target(412, otherHead, listOf(request("r-412")))))
        val second = "$section.target.1.context.0.request.0"

        compose.onNodeWithTag("$second.approve").performScrollTo().assertIsDisplayed().performClick()
        compose.onNodeWithText("커밋 $otherHead", substring = true).assertIsDisplayed()
        assertEquals(emptyList<Any>(), decided)
        compose.onNodeWithTag("approvals.confirm.cancel").performClick()
        assertEquals(emptyList<Any>(), decided)

        compose.onNodeWithTag("$second.approve").performClick()
        compose.onNodeWithTag("approvals.confirm.ok").performClick()
        compose.onNodeWithTag("$section.target.0.context.0.request.0.reject").performScrollTo().performClick()
        compose.onNodeWithTag("approvals.confirm.ok").performClick()
        assertEquals(
            listOf(
                Triple(412, "r-412", ApprovalDecision.APPROVE),
                Triple(411, "r-411", ApprovalDecision.REJECT),
            ),
            decided,
        )
    }

    @Test
    fun aNarrowDetailDecidesOnlyTheConfirmedRequest() = decidesOnlyTheConfirmedRequest(360.dp)

    @Test
    fun aWideDetailDecidesOnlyTheConfirmedRequest() = decidesOnlyTheConfirmedRequest(1200.dp)

    @Test
    fun noRequestIsSaidPlainlyBesideTheRequestButton() {
        start(360.dp, read(target(411, head, emptyList(), requestable = true)))
        val context = "$section.target.0.context.0"

        compose.onNodeWithTag("$context.noRequests").performScrollTo().assertIsDisplayed()
        compose.onNodeWithTag("$context.request").assertIsDisplayed()
        compose.onNodeWithTag("$section.refresh").performScrollTo().performClick()
        assertEquals(1, refreshes)
    }

    @Test
    fun theButtonsRestWhileDecidingAndLeaveOnceDecided() {
        val waiting = read(target(411, head, listOf(request("r-411"))))
        start(360.dp, waiting.copy(deciding = "r-411"))
        val row = "$section.target.0.context.0.request.0"
        compose.onNodeWithTag("$row.approve").performScrollTo().assertIsNotEnabled()
        compose.onNodeWithTag("$row.reject").assertIsNotEnabled()

        compose.runOnIdle {
            approval = read(target(411, head, listOf(request("r-411", "APPROVED", decidable = false))))
                .copy(decided = ChatManualApprovalDecisionResult("승인했어요.", false, "dlddu/pocket-aide#411"))
        }
        compose.onAllNodesWithTag("$row.approve").assertCountEquals(0)
        compose.onNodeWithTag("$row.status").assertTextEquals("승인됨 · GitHub 반영 확인 중")
        compose.onNodeWithTag("$section.decided").assertTextContains("승인했어요.", substring = true)
    }
}
