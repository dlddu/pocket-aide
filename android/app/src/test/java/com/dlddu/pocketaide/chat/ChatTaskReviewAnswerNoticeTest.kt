package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// 검토 답변을 저장한 뒤 앱이 하는 말. 플랫폼은 모니터에 한 번 알리고 그 결과를
// 돌려주지 않으므로(2026-12-13) 말은 「저장됐고 모니터가 이어서 확인한다」
// 하나이고, 「처리됐다」는 여기서 말할 수 없다.
//
// 저장 경로는 MockWebServer 로만 두드린다: 실제 운영 세션으로는 아무것도 가지
// 않는다.
class ChatTaskReviewAnswerNoticeTest {
    private val server = MockWebServer()
    private val now = 1_000_000L

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { now })
    }

    private fun storedJson(notice: String?, key: String = "notice") =
        """{"turn":{"id":1,"request":"네","requested_at":"2026-11-20T00:00:00Z",""" +
            """"choices":[],"artifacts":[],"origin":"app_request"},"replayed":false""" +
            (notice?.let { ""","$key":$it""" } ?: "") + "}"

    // 아직 다시 배포되지 않은 백엔드는 통지 결과를 notice·relay 로 실을 수 있다.
    // 앱은 그것을 읽지 않고, 어느 쪽이든 저장된 턴은 그대로 받는다.
    @Test
    fun anOlderBackendsNoticeIsReadPast() = runTest {
        server.enqueue(MockResponse().setResponseCode(201).setBody(storedJson(null)))
        server.enqueue(MockResponse().setResponseCode(201).setBody(storedJson("""{"state":"accepted","attempts":1}""")))
        server.enqueue(MockResponse().setResponseCode(201).setBody(storedJson("""{"state":"pending","attempts":2}""", key = "relay")))

        val client = api()
        for (task in listOf("t1", "t2", "t3")) {
            val stored = client.storeChatTaskReviewAnswer(task, "req-$task", "네", 0)
            assertEquals(1L, stored.turn.id)
            assertFalse(stored.replayed)
        }
    }

    // 저장 뒤의 한 문장. 「처리됐다」고 말하지 않는다 — 그것은 턴이 끝났을 때만
    // 참이고, 저장 응답은 그것을 알 수 없다. 전달이 됐는지도 말하지 않는다 —
    // 플랫폼이 알려 주지 않는다.
    @Test
    fun theNoteSaysStoredAndNeverDone() {
        val note = chatTaskReviewAnswerNote(false)
        assertTrue(note.startsWith("답변 보냄"))
        assertTrue(note.contains("모니터가 이어서 확인해요"))
        assertTrue("저장과 처리 완료를 구별해야 한다", note.contains("처리됐다는 뜻은 아니에요"))
        assertFalse("전달 결과를 지어내지 않는다", note.contains("전달했어요"))

        // 재전송은 저장 쪽의 사실이다.
        val replayed = chatTaskReviewAnswerNote(true)
        assertTrue(replayed.startsWith("이미 보낸 답변이에요"))
        assertTrue(replayed.contains("모니터가 이어서 확인해요"))
    }

    // 답변 칸은 검토 중인 작업에만 있고(2026-12-12), 그 작업은 사람을 기다리던
    // 작업이므로 보내기 전 안내는 언제나 「바로 알려요」다.
    @Test
    fun theHintPromisesAnImmediateTell() {
        val hint = chatTaskReviewAnswerHint()
        assertTrue(hint.contains("바로 알려요"))
        assertTrue(hint.contains("대화로는 보내지 않아요"))
    }

    // 사람을 기다리는 상태는 하나(검토)로 모였고, 옛 이름으로 적힌 기록도 읽을 때
    // 접혀 그 하나로 들어온다 — 둘만 답변 칸을 받고, 나머지는 받지 않는다.
    @Test
    fun onlyATaskInReviewTakesAReviewAnswer() {
        for (status in listOf(ChatTaskStatus.REVIEW, "blocked")) {
            assertTrue(status, chatTaskTakesReviewAnswer(status))
        }
        for (status in listOf(
            ChatTaskStatus.RUNNING, ChatTaskStatus.PLANNED,
            ChatTaskStatus.COMPLETED, ChatTaskStatus.CANCELLED, ChatTaskStatus.UNKNOWN,
        )) {
            assertFalse(status, chatTaskTakesReviewAnswer(status))
        }
    }
}
