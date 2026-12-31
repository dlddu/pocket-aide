package com.dlddu.pocketaide.chat

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 보낸 메시지가 무엇을 들고 갔는지, 앱이 이력에서 읽어내는가(PRD-AI채팅 AC1).
 *
 * 전송 경로는 [ChatAttachmentsTest] 가 보고, 여기는 **다시 읽었을 때의 계약**만
 * 본다 — 며칠 뒤 다시 열었을 때 「내가 뭘 보냈더라」에 답할 수 있는가.
 *
 * 합성 파일 이름만 쓴다 — 사용자 파일도, 첨부 내용도 들어오지 않는다.
 */
class ChatSentAttachmentContractTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun `a reopened message names the files it carried`() {
        val message = json.decodeFromString<ChatMessage>(
            """
            {"id":7,"role":"user","content":"이거 봐줘","created_at":17,
             "attachments":[
               {"filename":"receipt.jpg","kind":"jpeg","bytes":2048,"sha256":"abc"},
               {"filename":"budget.pdf","kind":"pdf","bytes":4096,"sha256":"def"}
             ]}
            """.trimIndent(),
        )

        assertEquals(2, message.attachments.size)
        // 붙인 순서 그대로다 — 그 순서가 곧 그 메시지다.
        assertEquals("receipt.jpg", message.attachments[0].filename)
        assertEquals("jpeg", message.attachments[0].kind)
        assertEquals(2048L, message.attachments[0].bytes)
        assertEquals("abc", message.attachments[0].sha256)
        assertEquals("budget.pdf", message.attachments[1].filename)
    }

    /** 파일만 보낸 메시지도 메시지이고, 무엇을 들고 갔는지 말한다. */
    @Test
    fun `a file-only message still names its file`() {
        val message = json.decodeFromString<ChatMessage>(
            """{"id":8,"role":"user","content":"","created_at":18,
               "attachments":[{"filename":"holiday.png","kind":"png","bytes":512,"sha256":"a"}]}""",
        )

        assertTrue(message.content.isEmpty())
        assertEquals("holiday.png", message.attachments.single().filename)
    }

    /**
     * 예전 백엔드는 이 칸을 아예 보내지 않는다. 그것은 「들고 간 것이 없다」로
     * 읽혀야 하고, 빠진 칸 하나가 대화 전체의 파싱을 깨면 안 된다.
     */
    @Test
    fun `a message without the field carries nothing`() {
        val message = json.decodeFromString<ChatMessage>(
            """{"id":9,"role":"user","content":"그냥 텍스트","created_at":19}""",
        )

        assertTrue(message.attachments.isEmpty())
        assertEquals("그냥 텍스트", message.content)
    }

    @Test
    fun `a whole conversation decodes with and without attachments`() {
        val view = json.decodeFromString<ChatView>(
            """
            {"conversation":{"id":1,"title":"receipt.jpg","created_at":1,"updated_at":2,"session_id":"s1"},
             "messages":[
               {"id":1,"role":"user","content":"","created_at":1,
                "attachments":[{"filename":"receipt.jpg","kind":"jpeg","bytes":10,"sha256":"a"}]},
               {"id":2,"role":"assistant","content":"영수증이네요","created_at":2}
             ],
             "pending":null,"queued":null}
            """.trimIndent(),
        )

        assertEquals(2, view.messages.size)
        assertEquals(1, view.messages[0].attachments.size)
        assertTrue(view.messages[1].attachments.isEmpty())
        // 글 없이 파일로 연 대화는 그 파일의 이름을 제목으로 삼으므로 목록에서
        // 가려낼 수 있다.
        assertEquals("receipt.jpg", view.conversation.title)
    }

    /** 칩의 문구는 작성창과 같은 말이다 — 보내기 전과 뒤가 같게 읽힌다. */
    @Test
    fun `the chip says name format and size`() {
        val attachment = SentAttachment(filename = "note.txt", kind = "text", bytes = 2048, sha256 = "a")
        val label = attachment.filename + " · " + attachment.kind.uppercase() +
            " · " + formatAttachmentSize(attachment.bytes)

        assertEquals("note.txt · TEXT · 2 KB", label)
    }
}
