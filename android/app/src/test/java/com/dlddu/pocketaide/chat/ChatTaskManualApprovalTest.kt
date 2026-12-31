package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.approvals.ApprovalDecision
import com.dlddu.pocketaide.auth.InMemoryTokenStore
import com.dlddu.pocketaide.auth.TokenBundle
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.TimeUnit

// 작업 상세에서 PR 의 현재 head 에 필요한 수동 승인을 **요청만** 하는 길
// (PRD-AI채팅 AC10, 수동 승인 요청).
//
// 여기서 고정하는 것은 셋이다. 어느 PR·어느 커밋에 요청하는지가 화면에서
// 갈리는가, 한 번 눌러 접수된 결과와 이미 대기 중·이미 승인됨·실패와 재시도
// 가능 여부가 갈리는가, 그리고 **중복 요청이 나가지 않는가**. 마지막 것은
// 실제로 나간 요청 수로 센다 — 운영으로 나가는 것은 하나도 없고 MockWebServer
// 가 받는다.
class ChatTaskManualApprovalTest {
    private val server = MockWebServer()
    private val now = 1_000_000L
    private val head = "aa11bb22cc33dd44ee55ff6677889900aabbccdd"
    private val otherHead = "bb22cc33dd44ee55ff6677889900aabbccddeeff"
    private val oldHead = "1111111111111111111111111111111111111111"
    private val context = "review/manual-approval"

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() = server.shutdown()

    private fun api(): ApiClient {
        val store = InMemoryTokenStore(TokenBundle("access", "refresh", now + 3_600_000))
        return ApiClient(server.url("/").toString(), store, clock = { now })
    }

    private fun json(body: String) = MockResponse().setResponseCode(200)
        .setHeader("Content-Type", "application/json").setBody(body)

    private fun refusal(status: Int, code: String) = MockResponse().setResponseCode(status)
        .setHeader("Content-Type", "application/json")
        .setBody("""{"error":"안 돼요","code":"$code"}""")

    private fun task(id: String = "t1", status: String = ChatTaskStatus.REVIEW, turnsTotal: Long = 2) =
        ChatTask(id = id, title = "수동 승인 대상", status = status, turnsTotal = turnsTotal)

    /** 나간 요청의 경로들. 무엇이 몇 번 나갔는지를 이것으로 센다. */
    private fun paths(): List<String> =
        (1..server.requestCount).mapNotNull { server.takeRequest(1, TimeUnit.SECONDS)?.path }

    /** 한 PR 의 한 context. 기본은 「요구되는데 아직 안 붙었다」 — 버튼이 있는 경우다. */
    private fun contextJson(
        requestable: Boolean = true,
        state: String = "",
        satisfied: Boolean = false,
        reason: String = "",
        pending: String? = null,
        stale: String = "[]",
    ) = """{"context":"$context","state":"$state","satisfied":$satisfied,""" +
        """"requestable":$requestable,"reason":"$reason",""" +
        (if (pending != null) """"pending":$pending,""" else "") +
        """"stale":$stale}"""

    private fun pendingJson(id: String, sha: String) =
        """{"id":"$id","sha":"$sha","status":"PENDING","created_at":1800000000}"""

    private fun targetJson(number: Int, sha: String, contexts: String) =
        """{"repo":"dlddu/pocket-aide","number":$number,""" +
            """"url":"https://github.com/dlddu/pocket-aide/pull/$number",""" +
            """"title":"PR $number","state":"open","merged":false,""" +
            """"head_sha":"$sha","base_ref":"main","turn_id":1,"contexts":$contexts}"""

    private fun answer(
        targets: String,
        inReview: Boolean = true,
        status: String = "review",
        readable: Boolean = true,
        error: String = "",
        truncated: Boolean = false,
    ) = """{"task_id":"t1","session_id":"worker-1","status":"$status",""" +
        """"in_review":$inReview,"targets":[$targets],"truncated":$truncated,""" +
        """"readable":$readable,"error":"$error"}"""

    // 두 PR 을 올린 작업. 어느 PR 의 어느 커밋에 요청하는지가 갈려야 하는 바로
    // 그 경우다.
    private val twoPullRequests = answer(
        targetJson(411, head, "[${contextJson()}]") + "," +
            targetJson(412, otherHead, "[${contextJson()}]"),
    )

    // (완료 기준 1) 같은 작업의 PR 이 여럿이면 각각이 자기 저장소·번호·현재
    // head 전체 SHA·필수 context 를 들고 온다. 짧은 prefix 로는 어느 커밋에
    // 쓰는지가 정해지지 않으므로 40자 전체인지까지 본다.
    @Test
    fun eachLinkedPullRequestCarriesItsOwnHeadAndRequiredContext() = runTest {
        server.enqueue(json(twoPullRequests))
        val read = api().chatTaskManualApproval("t1")

        assertEquals("/api/chat/tasks/t1/manual-approval", server.takeRequest().path)
        assertTrue(read.readable)
        assertTrue(read.inReview)
        assertEquals(2, read.targets.size)

        val first = read.targets.first { it.number == 411 }
        assertEquals("dlddu/pocket-aide#411", first.label)
        assertEquals(head, first.headSha)
        assertEquals(40, first.headSha.length)
        assertEquals("main", first.baseRef)
        assertEquals(context, first.contexts.single().context)
        assertTrue(first.contexts.single().requestable)

        // 다른 PR 은 다른 커밋이다 — 한쪽 버튼이 다른 쪽 커밋을 가리키지 않는다.
        val second = read.targets.first { it.number == 412 }
        assertEquals(otherHead, second.headSha)
        assertNotEquals(first.headSha, second.headSha)
    }

    // (완료 기준 4) 사람 승인을 요구하지 않는 PR 은 context 가 비어 있다 —
    // 버튼이 없다는 뜻이고, 읽기 실패와는 다른 답이다.
    @Test
    fun aPullRequestThatNeedsNoHumanApprovalCarriesNoContext() = runTest {
        server.enqueue(json(answer(targetJson(411, head, "[]"))))
        val read = api().chatTaskManualApproval("t1")

        assertTrue(read.readable)
        assertTrue(read.targets.single().contexts.isEmpty())
        assertFalse(read.hasAny)
    }

    // 「요구하는 게 없다」와 「확인할 수 없다」는 다른 답이다. 자격 없는 배포가
    // 빈 목록으로 그려지면 승인이 필요 없다고 말하는 셈이 된다.
    @Test
    fun aServerThatCannotReadGitHubSaysSoRatherThanAnsweringNothingIsNeeded() = runTest {
        server.enqueue(
            json(answer("", readable = false, error = "이 서버는 GitHub 앱 자격이 없어요.")),
        )
        val read = api().chatTaskManualApproval("t1")

        assertFalse(read.readable)
        assertEquals("이 서버는 GitHub 앱 자격이 없어요.", read.error)
        assertTrue(read.targets.isEmpty())
    }

    // (완료 기준 2) 접수 실패마다 재시도 가능 여부가 갈린다. 읽기 실패는 다시
    // 눌러 볼 일이고, 이미 승인된 커밋은 아니다 — 둘을 한 문장으로 접으면
    // 영영 바뀌지 않을 거절을 계속 누르게 된다.
    @Test
    fun eachRefusalSaysWhetherPressingAgainIsWorthIt() {
        val cases = mapOf(
            "manual_approval_head_moved" to ChatManualApprovalError.HEAD_MOVED,
            "manual_approval_already_approved" to ChatManualApprovalError.ALREADY_APPROVED,
            "manual_approval_not_required" to ChatManualApprovalError.NOT_REQUIRED,
            "manual_approval_pinned_integration" to ChatManualApprovalError.PINNED,
            "manual_approval_closed" to ChatManualApprovalError.CLOSED,
            "manual_approval_not_in_review" to ChatManualApprovalError.NOT_IN_REVIEW,
            "manual_approval_pr_not_linked" to ChatManualApprovalError.NOT_LINKED,
            "manual_approval_context_not_allowed" to ChatManualApprovalError.CONTEXT_NOT_ALLOWED,
            "manual_approval_unavailable" to ChatManualApprovalError.UNAVAILABLE,
            "manual_approval_unreadable" to ChatManualApprovalError.UNREADABLE,
        )
        for ((code, want) in cases) {
            val got = ChatManualApprovalError.from(
                ApiException.BadStatus(409, """{"code":"$code"}"""),
            )
            assertEquals(code, want, got)
        }
        // 재시도해 볼 만한 것과 아닌 것.
        assertTrue(ChatManualApprovalError.UNREADABLE.retryable)
        assertTrue(ChatManualApprovalError.UNREACHABLE.retryable)
        assertFalse(ChatManualApprovalError.ALREADY_APPROVED.retryable)
        assertFalse(ChatManualApprovalError.HEAD_MOVED.retryable)
        // 이 판이 모르는 코드라고 「다시 눌러도 소용없다」는 근거는 되지 않는다.
        val unknown = ChatManualApprovalError.from(
            ApiException.BadStatus(409, """{"code":"manual_approval_newthing"}"""),
        )
        assertEquals(ChatManualApprovalError.UNREACHABLE, unknown)
        assertTrue(unknown.retryable)
    }

    // 버튼 대신 나오는 문장은 이유마다 다르다. 회색 버튼 하나로 묶으면 앱이
    // 고장 난 것인지 승인이 필요 없는 것인지 알 수 없다.
    @Test
    fun everyReasonForNoButtonSaysSomethingDifferent() {
        val notes = listOf("satisfied", "pending", "not_in_review", "closed", "pinned_integration")
            .map { chatManualApprovalReasonNote(it) }
        assertEquals(notes.size, notes.toSet().size)
        assertTrue(notes.none { it.isBlank() })
        // 모르는 이유는 설명을 지어내지 않고 사실만 말한다.
        assertEquals("지금은 요청할 수 없어요.", chatManualApprovalReasonNote("something_new"))
    }

    // 접수되었다는 말은 승인되었다는 말이 아니다. 두 번 눌렀을 때의 문장도
    // 다르다 — 둘로 접수되지 않았다는 것을 누른 사람이 알아야 한다.
    @Test
    fun theFiledNoteSaysAskedAndNeverApproved() {
        val fresh = chatManualApprovalFiledNote(duplicate = false)
        val again = chatManualApprovalFiledNote(duplicate = true)
        assertNotEquals(fresh, again)
        assertTrue(fresh.contains("승인함"))
        assertTrue(again.contains("이미"))
        // 버튼이 무엇을 하지 *않는지*가 약속에 들어 있다.
        assertTrue(chatManualApprovalHint().contains("머지"))
    }

    // (완료 기준 2) 한 번 누르면 그 커밋에 대한 요청 하나가 접수되고, 화면은
    // 다시 읽혀 「대기 중」으로 바뀐다. 보낸 본문에는 화면이 그려진 그 커밋이
    // 그대로 실린다 — 서버가 그 자리에서 head 를 다시 읽어 대조하는 값이다.
    @Test
    fun onePressFilesOneRequestForThatCommitAndTheScreenIsReadAgain() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.first { it.number == 411 }

        server.enqueue(json("""{"request":${pendingJson("r1", head)},"duplicate":false,"head_sha":"$head"}"""))
        server.enqueue(
            json(
                answer(
                    targetJson(
                        411, head,
                        "[${contextJson(requestable = false, reason = "pending", pending = pendingJson("r1", head))}]",
                    ) + "," + targetJson(412, otherHead, "[${contextJson()}]"),
                ),
            ),
        )
        assertTrue(vm.performManualApprovalRequest(open, target, context))

        val went = paths()
        assertEquals(
            listOf(
                "/api/chat/tasks/t1/manual-approval",
                "/api/chat/tasks/t1/manual-approval-requests",
                "/api/chat/tasks/t1/manual-approval",
            ),
            went,
        )
        val state = vm.taskManualApproval.value
        val key = ChatManualApprovalKey("dlddu/pocket-aide", 411, head, context)
        val filed = state.outcomeOf(key)
        assertNotNull(filed)
        assertFalse(filed!!.duplicate)
        assertEquals(head, filed.headSha)
        assertNull(state.requesting)
        // 그리고 다시 읽은 화면은 이제 대기 중이라고 말한다.
        val after = state.approval.targets.first { it.number == 411 }.contexts.single()
        assertFalse(after.requestable)
        assertEquals("pending", after.reason)
        assertEquals(head, after.pending?.sha)
        // 결과는 누른 버튼 아래에만 붙는다 — 같은 작업의 다른 PR 에는 없다.
        assertNull(state.outcomeOf(ChatManualApprovalKey("dlddu/pocket-aide", 412, otherHead, context)))
    }

    // (완료 기준 2) 보낸 본문이 화면의 그 커밋·그 context 를 그대로 담는다.
    @Test
    fun theRequestBodyNamesThePullRequestAndTheCommitTheScreenShowed() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.first { it.number == 412 }

        server.enqueue(
            json("""{"request":${pendingJson("r2", otherHead)},"duplicate":false,"head_sha":"$otherHead"}"""),
        )
        server.enqueue(json(twoPullRequests))
        vm.performManualApprovalRequest(open, target, context)

        server.takeRequest() // 화면을 그린 읽기
        val posted = server.takeRequest()
        assertEquals("/api/chat/tasks/t1/manual-approval-requests", posted.path)
        val body = posted.body.readUtf8()
        assertTrue(body.contains(""""repo":"dlddu/pocket-aide""""))
        assertTrue(body.contains(""""number":412"""))
        assertTrue(body.contains(""""sha":"$otherHead""""))
        assertTrue(body.contains(""""context":"$context""""))
    }

    // (완료 기준 2) 이미 올려 둔 요청이 있으면 서버는 그 행을 돌려준다. 그것은
    // 실패가 아니라 「둘로 만들지 않았다」는 답이고, 화면도 그렇게 말한다.
    @Test
    fun aSecondPressReportsTheWaitingRequestRatherThanFailing() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.first { it.number == 411 }

        server.enqueue(json("""{"request":${pendingJson("r1", head)},"duplicate":true,"head_sha":"$head"}"""))
        server.enqueue(json(twoPullRequests))
        assertTrue(vm.performManualApprovalRequest(open, target, context))

        val state = vm.taskManualApproval.value
        val key = ChatManualApprovalKey("dlddu/pocket-aide", 411, head, context)
        assertTrue(state.outcomeOf(key)!!.duplicate)
        assertNull(state.errorOf(key))
    }

    // (완료 기준 2) 연속 탭. 앞선 요청이 나가 있는 동안의 두 번째 누름은
    // 아무것도 보내지 않는다 — 나간 요청 수로 센다.
    @Test
    fun aSecondTapWhileTheFirstIsInFlightSendsNothing() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.first { it.number == 411 }

        server.enqueue(
            json("""{"request":${pendingJson("r1", head)},"duplicate":false,"head_sha":"$head"}""")
                .setBodyDelay(300, TimeUnit.MILLISECONDS),
        )
        server.enqueue(json(twoPullRequests))
        val first = launch(start = CoroutineStart.UNDISPATCHED) {
            vm.performManualApprovalRequest(open, target, context)
        }

        // 앞선 누름이 나가 있는 동안은 그 누름이 진행 중이라고 말한다.
        assertNotNull(vm.taskManualApproval.value.requesting)
        assertFalse(vm.performManualApprovalRequest(open, target, context))
        assertFalse(vm.performManualApprovalRequest(open, target, context))
        first.join()

        // 읽기 하나, 요청 하나, 요청 뒤 다시 읽기 하나. 요청은 끝내 하나다.
        assertEquals(1, paths().count { it.endsWith("/manual-approval-requests") })
    }

    // (완료 기준 3) head 가 바뀌면 그 요청은 거절되고, 화면은 새 head 로 다시
    // 읽힌다. 이전 커밋의 대기 요청은 그 커밋의 것으로 남지 새 head 로
    // 승계되지 않는다.
    @Test
    fun aMovedHeadIsRefusedAndTheEarlierCommitsRequestStaysWithThatCommit() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        // 화면이 그려진 시점의 head 는 예전 커밋이다.
        server.enqueue(json(answer(targetJson(411, oldHead, "[${contextJson()}]"))))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.single()
        assertEquals(oldHead, target.headSha)

        // 그 사이 푸시가 있었다. 서버는 새 head 를 알리며 거절한다.
        server.enqueue(refusal(409, "manual_approval_head_moved"))
        // 거절 뒤 다시 읽은 화면: head 는 새 커밋이고, 예전 커밋의 요청은
        // 「이전 커밋의 것」으로 따로 적힌다.
        server.enqueue(
            json(
                answer(
                    targetJson(
                        411, head,
                        "[${contextJson(stale = "[${pendingJson("r-old", oldHead)}]")}]",
                    ),
                ),
            ),
        )
        assertFalse(vm.performManualApprovalRequest(open, target, context))

        val state = vm.taskManualApproval.value
        val key = ChatManualApprovalKey("dlddu/pocket-aide", 411, oldHead, context)
        assertEquals(ChatManualApprovalError.HEAD_MOVED, state.errorOf(key))
        val fresh = state.approval.targets.single()
        assertEquals(head, fresh.headSha)
        val ctx = fresh.contexts.single()
        // 새 head 에는 대기 요청이 없고 — 승계되지 않았다 — 자기 몫의 버튼이 있다.
        assertNull(ctx.pending)
        assertTrue(ctx.requestable)
        assertEquals(oldHead, ctx.stale.single().sha)
    }

    // (완료 기준 2) 실패한 접수는 다시 시도할 수 있고, 재시도가 요청을 하나
    // 올린다. 실패가 남긴 대기 요청은 없다.
    @Test
    fun aFailedPressCanBeRetriedAndTheRetryFilesTheRequest() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(answer(targetJson(411, head, "[${contextJson()}]"))))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.single()

        server.enqueue(refusal(503, "manual_approval_unreadable"))
        assertFalse(vm.performManualApprovalRequest(open, target, context))
        val key = ChatManualApprovalKey("dlddu/pocket-aide", 411, head, context)
        assertEquals(ChatManualApprovalError.UNREADABLE, vm.taskManualApproval.value.errorOf(key))
        assertTrue(vm.taskManualApproval.value.errorOf(key)!!.retryable)
        assertNull(vm.taskManualApproval.value.requesting)

        server.enqueue(json("""{"request":${pendingJson("r1", head)},"duplicate":false,"head_sha":"$head"}"""))
        server.enqueue(json(answer(targetJson(411, head, "[${contextJson()}]"))))
        assertTrue(vm.performManualApprovalRequest(open, target, context))
        assertNull(vm.taskManualApproval.value.errorOf(key))
        assertNotNull(vm.taskManualApproval.value.outcomeOf(key))
    }

    // (완료 기준 4) 검토를 벗어난 작업에서는 아무것도 나가지 않는다. 화면이
    // 버튼을 막지만, 눌림이 통과해도 여기서 멈춘다.
    @Test
    fun nothingIsSentForATaskThatIsNotInReview() = runTest {
        val vm = ChatViewModel(api())
        val open = task(status = ChatTaskStatus.RUNNING)
        server.enqueue(
            json(
                answer(
                    targetJson(
                        411, head,
                        "[${contextJson(requestable = false, reason = "not_in_review")}]",
                    ),
                    inReview = false, status = "running",
                ),
            ),
        )
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.single()

        assertFalse(vm.performManualApprovalRequest(open, target, context))
        assertEquals(1, server.requestCount)
        assertNull(vm.taskManualApproval.value.requesting)
    }

    // 40자가 아닌 head 로는 요청하지 않는다. status 는 커밋 하나에 쓰이고,
    // prefix 는 나중에 무엇으로 풀릴지 모르는 이름이다.
    @Test
    fun aHeadThatIsNotAFullShaIsNeverAskedAbout() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(answer(targetJson(411, "aa11bb2", "[${contextJson()}]"))))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        val target = vm.taskManualApproval.value.approval.targets.single()

        assertFalse(vm.performManualApprovalRequest(open, target, context))
        assertEquals(1, server.requestCount)
    }

    // (완료 기준 2, 재접속) 같은 작업을 같은 상태에서 다시 열면 읽지 않는다.
    // 다시 여는 것만으로 요청이 생기지 않는다는 뜻이기도 하다.
    @Test
    fun reopeningTheSameTaskReadsNothingAndAsksForNothing() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))

        assertTrue(vm.openTaskManualApproval(open))
        assertFalse(vm.openTaskManualApproval(open))
        assertFalse(vm.openTaskManualApproval(open))

        assertEquals(1, server.requestCount)
        assertEquals(0, paths().count { it.endsWith("/manual-approval-requests") })
    }

    // 읽기가 실패하면 다시 열었을 때 한 번 더 읽는다 — 실패는 「들고 있다」가
    // 아니고, 다시 연 사람은 한 번 더 해 보자는 뜻이다.
    @Test
    fun aFailedReadIsRetriedWhenTheTaskIsOpenedAgain() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(MockResponse().setResponseCode(500).setBody("""{"error":"no"}"""))

        assertFalse(vm.openTaskManualApproval(open))
        assertEquals(ChatManualApprovalReadError.UNREACHABLE, vm.taskManualApproval.value.readError)

        server.enqueue(json(twoPullRequests))
        assertTrue(vm.openTaskManualApproval(open))
        assertNull(vm.taskManualApproval.value.readError)
        assertEquals(2, server.requestCount)
    }

    // 다른 작업의 답은 이 작업 아래 그려지지 않는다. 한 작업의 커밋이 다른
    // 작업의 이름 아래 놓이면 엉뚱한 일에 승인을 요청하게 된다.
    @Test
    fun anAnswerAboutAnotherTaskIsNotShownUnderThisOne() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests.replace(""""task_id":"t1"""", """"task_id":"t9"""")))

        assertFalse(vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open)))
        assertTrue(vm.taskManualApproval.value.approval.targets.isEmpty())
    }

    // 창을 닫으면 잊는다. 열려 있던 작업의 커밋이 다음에 연 작업 아래 남아
    // 있으면 안 된다.
    @Test
    fun closingThePaneForgetsEverything() = runTest {
        val vm = ChatViewModel(api())
        val open = task()
        server.enqueue(json(twoPullRequests))
        vm.performTaskManualApproval("t1", ChatTaskHistorySignal.of(open))
        assertTrue(vm.taskManualApproval.value.approval.targets.isNotEmpty())

        vm.clearTaskManualApproval()
        assertEquals(ChatTaskManualApprovalUiState(), vm.taskManualApproval.value)
    }

    private fun requestJson(
        id: String = "r1",
        status: String = "PENDING",
        decidable: Boolean = true,
    ) = """{"id":"$id","sha":"$head","status":"$status","state":"success","context":"$context",""" +
        """"requester":"세션","created_at":1800000000,"decidable":$decidable}"""

    private fun withRequests(requests: String, state: String = "") = answer(
        targetJson(
            411,
            head,
            """[{"context":"$context","state":"$state","satisfied":${state == "success"},""" +
                """"requestable":false,"reason":"pending","stale":[],"requests":[$requests]}]""",
        ),
    )

    private suspend fun opened(viewModel: ChatViewModel): ChatManualApprovalTarget {
        viewModel.openTaskManualApproval(task())
        return viewModel.taskManualApproval.value.approval.targets.first()
    }

    @Test
    fun anAbsentRequestListIsNotAnEmptyOne() = runTest {
        server.enqueue(json(answer(targetJson(411, head, "[${contextJson()}]"))))
        server.enqueue(json(withRequests("")))

        assertNull(api().chatTaskManualApproval("t1").targets.first().contexts.first().requests)
        assertEquals(
            emptyList<ChatManualApprovalRequest>(),
            api().chatTaskManualApproval("t1").targets.first().contexts.first().requests,
        )
    }

    @Test
    fun aDecisionNamesWhatWasConfirmedAndReadsTheResultBack() = runTest {
        server.enqueue(json(withRequests(requestJson())))
        server.enqueue(json("""{"request":${requestJson(status = "APPROVED", decidable = false)}}"""))
        server.enqueue(json(withRequests(requestJson(status = "APPROVED", decidable = false), "success")))
        val viewModel = ChatViewModel(api())
        val target = opened(viewModel)

        assertTrue(viewModel.performManualApprovalDecision(task(), target, "r1", ApprovalDecision.APPROVE))

        server.takeRequest()
        val sent = server.takeRequest()
        assertEquals("/api/chat/tasks/t1/manual-approval-requests/r1/approve", sent.path)
        val body = sent.body.readUtf8()
        listOf("dlddu/pocket-aide", "411", head, context).forEach { assertTrue(body, body.contains(it)) }

        val state = viewModel.taskManualApproval.value
        assertEquals("승인했어요.", state.decided?.message)
        assertEquals("dlddu/pocket-aide#411", state.decided?.target)
        assertNull(state.deciding)
        assertEquals("APPROVED", state.approval.targets.first().contexts.first().requests?.first()?.status)
    }

    @Test
    fun aLostAnswerIsReadBackAndNotCalledAFailure() = runTest {
        server.enqueue(json(withRequests(requestJson())))
        server.enqueue(MockResponse().setResponseCode(504).setBody("gateway timeout"))
        server.enqueue(json(withRequests(requestJson(status = "APPROVED", decidable = false))))
        val viewModel = ChatViewModel(api())
        val target = opened(viewModel)

        assertTrue(viewModel.performManualApprovalDecision(task(), target, "r1", ApprovalDecision.APPROVE))

        val state = viewModel.taskManualApproval.value
        assertEquals("결과를 받지 못했어요. 아래의 최신 상태를 확인해요.", state.decided?.message)
        assertEquals("APPROVED", state.approval.targets.first().contexts.first().requests?.first()?.status)
        // 이미 결정된 요청이므로 다시 눌러도 나가는 것이 없다.
        val before = server.requestCount
        assertFalse(viewModel.performManualApprovalDecision(task(), target, "r1", ApprovalDecision.APPROVE))
        assertEquals(before, server.requestCount)
    }

    @Test
    fun aSecondTapWhileDecidingSendsNothing() = runTest {
        server.enqueue(json(withRequests(requestJson())))
        server.enqueue(json("""{"request":${requestJson(status = "REJECTED", decidable = false)}}"""))
        server.enqueue(json(withRequests(requestJson(status = "REJECTED", decidable = false))))
        val viewModel = ChatViewModel(api())
        val target = opened(viewModel)

        val first = launch(start = CoroutineStart.UNDISPATCHED) {
            viewModel.performManualApprovalDecision(task(), target, "r1", ApprovalDecision.REJECT)
        }
        assertEquals("r1", viewModel.taskManualApproval.value.deciding)
        assertFalse(viewModel.performManualApprovalDecision(task(), target, "r1", ApprovalDecision.APPROVE))
        assertFalse(viewModel.performManualApprovalRequest(task(), target, context))
        first.join()

        assertEquals(1, paths().count { it.contains("/manual-approval-requests/") })
    }

    @Test
    fun aRequestThatMovedUnderTheDialogIsNotDecided() = runTest {
        server.enqueue(json(withRequests(requestJson())))
        val viewModel = ChatViewModel(api())
        val target = opened(viewModel)

        assertFalse(
            viewModel.performManualApprovalDecision(
                task(), target.copy(headSha = otherHead), "r1", ApprovalDecision.APPROVE,
            ),
        )
        assertEquals(true, viewModel.taskManualApproval.value.decided?.failed)
        assertEquals(1, server.requestCount)
    }

    @Test
    fun eachRefusalSaysWhatHappened() {
        fun said(status: Int, body: String) =
            chatManualApprovalDecisionResult(ApiException.BadStatus(status, body)).message

        assertEquals(
            "이미 거절된 요청이에요.",
            said(409, """{"code":"manual_approval_already_decided","request":${requestJson(status = "REJECTED")}}"""),
        )
        assertTrue(said(502, """{"code":"manual_approval_write_failed","error":"x"}""").contains("다시 승인할 수"))
        assertTrue(said(409, """{"code":"manual_approval_head_moved"}""").contains("head 가 바뀌어"))
        assertEquals("닫혔어요", said(409, """{"code":"manual_approval_closed","error":"닫혔어요"}"""))
        assertTrue(said(504, "not json").contains("결과를 받지 못했어요"))
    }

    @Test
    fun anApprovalIsToldApartFromItsArrivalOnGitHub() {
        fun said(status: String, headState: String) =
            chatManualApprovalRequestStatus(ChatManualApprovalRequest(status = status), headState)

        assertEquals("승인됨 · GitHub 반영 확인 중", said("APPROVED", ""))
        assertEquals("승인됨 · GitHub 에 반영됐어요", said("APPROVED", "success"))
        assertEquals("승인 대기 중", said("PENDING", ""))
        assertTrue(said("REJECTED", "").startsWith("거절됨"))
        assertEquals("상태를 알 수 없어요", said("EXPIRED", ""))
    }
}
