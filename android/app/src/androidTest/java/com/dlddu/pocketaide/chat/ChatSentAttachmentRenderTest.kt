package com.dlddu.pocketaide.chat

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 대화를 다시 열었을 때 자기가 보낸 파일이 무엇인지 보이는가를 실제 목록에서
// 본다(PRD-AI채팅 AC1). 전송 경로는 ChatAttachmentsTest 가 보고, 여기는 **다시
// 열었을 때의 표시**만 본다 — 받은 이력에 첨부 기록이 실려 있을 때 화면이 그것을
// 이름·형식·크기로 말하는지.
//
// 합성 파일 이름만 쓴다 — 사용자 파일도, 첨부 내용도 이 테스트에 들어오지 않는다.
@RunWith(AndroidJUnit4::class)
class ChatSentAttachmentRenderTest {
    @get:Rule
    val compose = createComposeRule()

    private val state = mutableStateOf(ChatUiState(hasLoaded = true))

    @Test
    fun aReopenedConversationNamesTheFileThatWasSent() {
        start(
            message(content = "이거 봐줘", attachments = listOf(sent("receipt.jpg", "jpeg", 2048))),
        )

        compose.onNodeWithText("receipt.jpg · JPEG · 2 KB").assertIsDisplayed()
        // 글과 파일이 함께 간 메시지는 말풍선도 그대로 있다.
        compose.onNodeWithText("이거 봐줘").assertIsDisplayed()
    }

    // 파일만 보낸 메시지는 빈 말풍선이 아니라 파일 칩으로 보인다 — 빈 말풍선이
    // 바로 이 변경이 없애려는 화면이다.
    @Test
    fun aFileOnlyMessageShowsTheFileAndNoEmptyBubble() {
        start(message(content = "", attachments = listOf(sent("budget.pdf", "pdf", 4096))))

        compose.onNodeWithText("budget.pdf · PDF · 4 KB").assertIsDisplayed()
        assertEquals(
            "글이 없는 메시지에 말풍선이 서면 안 된다",
            0,
            compose.onAllNodesWithTag("chat.message.mine").fetchSemanticsNodes().size,
        )
    }

    @Test
    fun everyFileOfAMessageIsNamed() {
        start(
            message(
                content = "셋 다 봐줘",
                attachments = listOf(
                    sent("one.png", "png", 512),
                    sent("two.pdf", "pdf", 1024),
                    sent("three.txt", "text", 64),
                ),
            ),
        )

        assertEquals(
            3,
            compose.onAllNodesWithTag("chat.message.attachment").fetchSemanticsNodes().size,
        )
        compose.onNodeWithText("three.txt · TEXT · 64 B").assertIsDisplayed()
    }

    // 첨부가 없던 메시지는 전과 똑같이 말풍선 하나로 선다 — 흔한 경우의 배치는
    // 건드리지 않는다.
    @Test
    fun aMessageThatCarriedNothingIsUnchanged() {
        start(message(content = "그냥 텍스트", attachments = emptyList()))

        compose.onNodeWithText("그냥 텍스트").assertIsDisplayed()
        assertEquals(
            0,
            compose.onAllNodesWithTag("chat.message.attachment").fetchSemanticsNodes().size,
        )
        assertEquals(
            1,
            compose.onAllNodesWithTag("chat.message.mine").fetchSemanticsNodes().size,
        )
    }

    private fun sent(filename: String, kind: String, bytes: Long) =
        SentAttachment(filename = filename, kind = kind, bytes = bytes, sha256 = "d")

    private fun message(content: String, attachments: List<SentAttachment>) =
        ChatMessage(
            id = 1,
            role = ChatMessage.ROLE_USER,
            content = content,
            createdAt = 1,
            attachments = attachments,
        )

    private fun start(vararg messages: ChatMessage) {
        state.value = ChatUiState(hasLoaded = true, messages = messages.toList())
        compose.setContent {
            Box(Modifier.size(width = 360.dp, height = 640.dp)) {
                Messages(state.value, Modifier.fillMaxSize(), onCancelQueued = {}, memory = ChatScrollMemory())
            }
        }
        compose.waitForIdle()
        // 호스트 액티비티가 아직 올라오는 중이면 첫 질의가 그 자리에서 터진다
        // (ChatScrollBehaviorTest 의 awaitHierarchy 와 같은 이유).
        compose.waitUntil(HIERARCHY_TIMEOUT_MS) {
            runCatching {
                compose.onAllNodesWithTag("chat.messages").fetchSemanticsNodes().isNotEmpty()
            }.getOrDefault(false)
        }
    }

    private companion object {
        const val HIERARCHY_TIMEOUT_MS = 10_000L
    }
}
