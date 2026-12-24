package com.dlddu.pocketaide.chat

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 지목 중단 시트를 **실제로 그려서** 본다. 단위 테스트는 문장과 결합을 보지만,
// 「돌지 않는 요청 줄은 눌리지 않는다」·「요청을 고르기 전에는 전할 말을 묻지
// 않는다」·「거절은 그 요청의 상태와 함께 보인다」는 노드와 탭으로만 확인된다.
@RunWith(AndroidJUnit4::class)
class ChatStopSheetRenderTest {
    @get:Rule
    val compose = createComposeRule()

    private val picks = mutableListOf<String>()

    /** 하나는 끝났고 하나는 돌고 있는 피커 — 사람이 실제로 보는 모양. */
    private fun list() = ChatRequestsUiState(
        open = true,
        list = ChatRequestList(
            requests = listOf(
                ChatInFlightRequest(
                    key = "11", lane = ChatRequestLane.PARENT, messageId = 11, content = "먼저 보낸 요청",
                    state = ChatRequestState.DONE, endStatus = "ok", seq = 1, stoppable = false,
                ),
                ChatInFlightRequest(
                    key = "12", lane = ChatRequestLane.PARENT, messageId = 12, content = "지금 돌고 있는 요청",
                    state = ChatRequestState.RUNNING, seq = 2, stoppable = true,
                ),
            ),
            running = 1, examined = 2, bound = 6,
        ),
    )

    private fun sheet(
        state: ChatRequestsUiState = list(),
        stop: ChatStopUiState = ChatStopUiState(),
        picked: String = "",
    ) {
        compose.setContent {
            var pickedId by remember { mutableStateOf(picked) }
            var draft by remember { mutableStateOf("") }
            ChatStopSheet(
                state = state,
                stop = stop,
                pickedKey = pickedId,
                onPick = {
                    picks += it
                    pickedId = it
                },
                draft = draft,
                onDraftChange = { draft = it },
                onSend = {},
                onRetry = {},
                onClose = {},
            )
        }
    }

    // 요청을 고르기 전에는 전할 말을 묻지 않는다 — 어느 요청에 대한 말인지 모르는
    // 문장을 받아 두는 것이 이 경로가 막으려는 바로 그 일이다.
    @Test
    fun 요청을_고르기_전에는_전할_말을_묻지_않는다() {
        sheet()

        compose.onNodeWithTag("chat.stop").assertIsDisplayed()
        assertEquals(0, compose.onAllNodesWithTag("chat.stop.input").fetchSemanticsNodes().size)
        assertEquals(0, compose.onAllNodesWithTag("chat.stop.send").fetchSemanticsNodes().size)
    }

    // 돌지 않는 요청은 눌러 고를 수 없다 — 고를 수 있게 두면 어디에도 닿지 않는
    // 문장을 받게 된다.
    @Test
    fun 끝난_요청은_고를_수_없고_돌고_있는_요청만_고를_수_있다() {
        sheet()

        compose.onNodeWithTag("chat.stop.request.0").performClick()
        assertEquals(emptyList<String>(), picks)

        compose.onNodeWithTag("chat.stop.request.1").performClick()
        assertEquals(listOf("12"), picks)
        // 고른 뒤에야 전할 말 자리가 생긴다.
        compose.onNodeWithTag("chat.stop.input").assertIsDisplayed()
        compose.onNodeWithTag("chat.stop.send").assertIsDisplayed()
    }

    // 각 줄은 그 요청의 상태를 제 문장으로 말한다. 끝남과 「끝났다는 뜻이 아닌
    // 것」이 같은 줄로 보이지 않는다.
    @Test
    fun 각_요청_줄이_그_요청의_상태를_말한다() {
        sheet(
            state = ChatRequestsUiState(
                open = true,
                list = ChatRequestList(
                    requests = listOf(
                        ChatInFlightRequest(
                    key = "11", lane = ChatRequestLane.PARENT, messageId = 11, content = "끝난 요청", state = ChatRequestState.DONE, endStatus = "ok"),
                        ChatInFlightRequest(
                    key = "12", lane = ChatRequestLane.PARENT, messageId = 12, content = "사라진 실행의 요청", state = ChatRequestState.LOST),
                    ),
                    examined = 2, bound = 6,
                ),
            ),
        )

        // 줄 전체가 눌리는 자리라 그 줄의 semantics 가 자식들을 합친다 — 합친
        // 트리에는 안쪽 태그가 없으므로 합치기 전 트리에서 찾는다(모니터 패널의
        // 회차 상태 단언과 같은 이유).
        compose.onNodeWithTag("chat.stop.request.0.state", useUnmergedTree = true)
            .assertTextContains("끝났어요")
        compose.onNodeWithTag("chat.stop.request.1.state", useUnmergedTree = true)
            .assertTextContains("끝났다는 뜻은 아니에요", substring = true)
    }

    // 전달은 종료가 아니다. 「전했어요」 옆에 「멈췄어요」가 서지 않는다.
    @Test
    fun 전달한_결과는_멈췄다고_말하지_않는다() {
        sheet(
            stop = ChatStopUiState(
                key = "12",
                outcome = ChatStopOutcome(
                    key = "12",
                    delivery = ChatStopDelivery.DELIVERED,
                    ended = false,
                    target = ChatInFlightRequest(
                    key = "12", lane = ChatRequestLane.PARENT, messageId = 12, state = ChatRequestState.RUNNING, stoppable = true),
                ),
            ),
        )

        compose.onNodeWithTag("chat.stop.outcome")
            .assertTextContains("실제로 멈추는지는 그 요청이 정해요", substring = true)
    }

    // 거절은 그 요청이 어디에 있는지와 플랫폼의 사유를 함께 보이고, 이 말이
    // 다른 요청으로 넘어가지 않는다는 사실도 함께 말한다.
    @Test
    fun 거절은_그_요청의_상태와_함께_보인다() {
        sheet(
            stop = ChatStopUiState(
                key = "11",
                outcome = ChatStopOutcome(
                    key = "11",
                    delivery = ChatStopDelivery.REFUSED,
                    reason = "the receipt is not the running turn: done",
                    ended = true,
                    endStatus = "ok",
                    target = ChatInFlightRequest(
                    key = "11", lane = ChatRequestLane.PARENT, messageId = 11, state = ChatRequestState.DONE, endStatus = "ok"),
                ),
            ),
        )

        compose.onNodeWithTag("chat.stop.outcome")
            .assertTextContains("끝났어요", substring = true)
        compose.onNodeWithTag("chat.stop.outcome")
            .assertTextContains("the receipt is not the running turn: done", substring = true)
        compose.onNodeWithTag("chat.stop.outcome")
            .assertTextContains("다른 요청으로 넘어가지 않아요", substring = true)
    }

    // 세션이 깨어 있지 않을 때 빈 목록이 아니라 그 문장이 보이고, 다시 시도가 있다.
    @Test
    fun 잠든_세션은_빈_목록이_아니라_문장으로_보인다() {
        sheet(state = ChatRequestsUiState(open = true, error = ChatRequestsError.UNAVAILABLE))

        compose.onNodeWithTag("chat.stop.error").assertIsDisplayed()
        compose.onNodeWithTag("chat.stop.retry").assertIsDisplayed()
        assertEquals(0, compose.onAllNodesWithTag("chat.stop.note").fetchSemanticsNodes().size)
    }

    // 그 경로가 없는 세션은 다시 물어도 같은 답이므로 다시 시도를 두지 않는다.
    @Test
    fun 경로가_없는_세션에는_다시_시도가_없다() {
        sheet(state = ChatRequestsUiState(open = true, error = ChatRequestsError.UNSUPPORTED))

        compose.onNodeWithTag("chat.stop.error").assertIsDisplayed()
        assertEquals(0, compose.onAllNodesWithTag("chat.stop.retry").fetchSemanticsNodes().size)
    }

    // 맡긴 요청이 없으면 그렇게 말한다 — 빈 자리로 두지 않는다.
    //
    // 「없다」고 말할 수 있는 조건은 모니터가 자기 상태를 답한 것까지다
    // (monitorObserved). 답하지 않았으면 같은 빈 목록이 「없다는 뜻은 아니에요」로
    // 나오므로, 이 시험의 전제는 observed 여야 한다 — chatRequestsNote 의 첫 분기.
    @Test
    fun 진행_중인_요청이_없으면_그렇게_말한다() {
        sheet(
            state = ChatRequestsUiState(
                open = true,
                list = ChatRequestList(bound = 6, monitorObserved = true),
            ),
        )

        compose.onNodeWithTag("chat.stop.note")
            .assertTextContains("진행 중이거나 접수된 요청이 없어요", substring = true)
        assertEquals(0, compose.onAllNodesWithTag("chat.stop.request.0").fetchSemanticsNodes().size)
    }

    // 고른 요청에 전할 말을 적으면 보내기가 열린다.
    @Test
    fun 고른_요청에_전할_말을_적으면_보낼_수_있다() {
        sheet(picked = "12")

        compose.onNodeWithTag("chat.stop.input").performTextInput("이건 그만해 주세요")
        compose.onNodeWithTag("chat.stop.send").assertIsDisplayed()
    }
}
