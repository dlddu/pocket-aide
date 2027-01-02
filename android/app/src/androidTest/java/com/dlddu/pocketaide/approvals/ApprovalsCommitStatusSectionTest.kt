package com.dlddu.pocketaide.approvals

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.dlddu.pocketaide.commitstatus.CommitStatusRequest
import com.dlddu.pocketaide.commitstatus.CommitStatusUiState
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class ApprovalsCommitStatusSectionTest {
    @get:Rule
    val compose = createComposeRule()

    private val approval = ApprovalRequest(id = "a", externalId = "ext-a", context = "prod 배포", keyName = "infra-ci", createdAt = 1)
    private val commitStatus = CommitStatusRequest(
        id = "c",
        owner = "dlddu",
        repo = "pocket-aide",
        sha = "0123456789abcdef0123456789abcdef01234567",
        state = "success",
        context = "review/manual-approval",
        keyName = "homelab-k3s-mcp",
        createdAt = 2,
    )

    private fun show(
        state: ApprovalsUiState,
        commitState: CommitStatusUiState,
        actions: PendingListActions = PendingListActions(),
    ) = compose.setContent { PendingList(state = state, commitState = commitState, actions = actions) }

    @Test
    fun bothKindsSitInOneListUnderOneCount() {
        show(
            ApprovalsUiState(items = listOf(approval), hasLoaded = true),
            CommitStatusUiState(items = listOf(commitStatus), hasLoaded = true),
        )

        compose.onNodeWithTag("approvals.pending.count").assertTextEquals("2")
        compose.onNodeWithTag("approvals.section.pending").assertTextEquals("승인 요청 · 1건")
        compose.onNodeWithTag("commitStatus.section.pending").assertTextEquals("커밋 상태 · 1건")
        compose.onNodeWithTag("approvals.row.ext-a").assertIsDisplayed()
        compose.onNodeWithTag("commitStatus.row.c").assertIsDisplayed()
    }

    @Test
    fun commitStatusFailureLeavesApprovalsReadable() {
        show(
            ApprovalsUiState(items = listOf(approval), hasLoaded = true),
            CommitStatusUiState(errorMessage = "HTTP 503"),
        )

        compose.onNodeWithTag("commitStatus.error.banner").assertIsDisplayed()
        compose.onNodeWithTag("approvals.error.banner").assertDoesNotExist()
        compose.onNodeWithTag("approvals.row.ext-a").assertIsDisplayed()
    }

    @Test
    fun onlyCommitStatusesWaitingIsNotAnEmptyTab() {
        val navigated = mutableListOf<ApprovalDestination>()
        show(
            ApprovalsUiState(hasLoaded = true),
            CommitStatusUiState(items = listOf(commitStatus), hasLoaded = true),
            PendingListActions(onNavigate = { navigated += it }),
        )

        compose.onNodeWithTag("approvals.empty.state").assertDoesNotExist()
        compose.onNodeWithTag("approvals.section.pending").assertDoesNotExist()
        compose.onNodeWithTag("commitStatus.row.c").performClick()
        compose.runOnIdle {
            assertEquals(listOf<ApprovalDestination>(ApprovalDestination.CommitStatusDetail(commitStatus)), navigated)
        }
    }

    @Test
    fun nothingWaitingShowsTheSharedEmptyState() {
        show(ApprovalsUiState(hasLoaded = true), CommitStatusUiState(hasLoaded = true))

        compose.onNodeWithTag("approvals.empty.state").assertIsDisplayed()
        compose.onNodeWithTag("commitStatus.section.pending").assertDoesNotExist()
    }
}
