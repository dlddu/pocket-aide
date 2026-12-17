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
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/**
 * Winding down one named request (PRD-1 AC12).
 *
 * Every test here guards one sentence the screen must not say: that a delivery
 * is an ending, that a refusal is a request gone, or that a request with no
 * receipt has finished. Each wrong reading is the reassuring one.
 */
class ChatStopTest {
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

    private fun request(
        id: Long,
        state: String,
        stoppable: Boolean = state == ChatRequestState.RUNNING,
        endStatus: String = "",
        seq: Int = 0,
    ) = """{"key":"$id","lane":"parent","message_id":$id,"content":"요청 $id","created_at":1,""" +
        """"state":"$state","seq":$seq,"end_status":"$endStatus","stoppable":$stoppable}"""

    private fun requestList(vararg rows: String, running: Int = 0, truncated: Boolean = false) =
        """{"requests":[${rows.joinToString(",")}],"running":$running,"queued":0,""" +
            """"examined":${rows.size},"bound":6,"truncated":$truncated,"monitor_observed":true}"""

    @Test
    fun openingThePickerReadsItOnce() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(
            MockResponse().setBody(
                requestList(request(1, ChatRequestState.DONE, endStatus = "ok"), request(2, ChatRequestState.RUNNING), running = 1),
            ),
        )

        vm.beginRequests()
        vm.loadRequests()

        assertEquals("/api/chat/requests", server.takeRequest().path)
        val state = vm.requests.value
        assertTrue(state.open)
        assertFalse(state.isLoading)
        assertEquals(2, state.list?.requests?.size)
        // Only the running one is offered, and that is the server's judgement
        // rather than one this build re-derived.
        assertEquals(listOf(false, true), state.list?.requests?.map { it.stoppable })
        // Nothing was polled: one read per open, so the picker costs one
        // platform read per candidate and no more.
        assertEquals(0, server.requestCount - 1)
    }

    // A session that is not awake is running nothing, which is its own sentence
    // and never an empty list.
    @Test
    fun aSleepingSessionIsSaidRatherThanDrawnAsAnEmptyList() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setResponseCode(409).setBody("""{"code":"stop_unavailable","error":"no"}"""))

        vm.beginRequests()
        vm.loadRequests()

        assertEquals(ChatRequestsError.UNAVAILABLE, vm.requests.value.error)
        assertNull(vm.requests.value.list)
    }

    // A platform with no such path stays that way, which is why the sheet offers
    // no retry for it.
    @Test
    fun aPlatformWithoutThePathIsItsOwnError() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setResponseCode(501).setBody("""{"code":"stop_unsupported","error":"no"}"""))

        vm.beginRequests()
        vm.loadRequests()

        assertEquals(ChatRequestsError.UNSUPPORTED, vm.requests.value.error)
    }

    // A delivery is the turn having been told. It is **not** an ending, and the
    // screen says so.
    @Test
    fun deliveringNamesTheRequestAndReportsNoEnding() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(requestList(request(2, ChatRequestState.RUNNING, seq = 2), running = 1)))
        vm.beginRequests()
        vm.loadRequests()
        server.takeRequest()
        server.enqueue(
            MockResponse().setBody(
                """{"key":"2","lane":"parent","message_id":2,"delivery":"delivered","ended":false,""" +
                    """"target":${request(2, ChatRequestState.RUNNING, seq = 2)},""" +
                    """"message":{"id":9,"role":"user","content":"그만","created_at":2}}""",
            ),
        )
        // The picker is read again afterwards, so the row that moved is not
        // left drawn as running.
        server.enqueue(MockResponse().setBody(requestList(request(2, ChatRequestState.DONE, endStatus = "canceled"))))

        val delivered = vm.conveyStop(key = "2", intentId = "stop-1", text = "그만")

        val sent = server.takeRequest()
        assertEquals("/api/chat/requests/2/stop", sent.path)
        val body = sent.body.readUtf8()
        assertTrue(body.contains("\"id\":\"stop-1\""))
        assertTrue(body.contains("그만"))
        // The app names the request by its own message id. The platform receipt
        // is not something it holds, so it cannot be in the body.
        assertFalse(body.contains("ticket"))
        assertTrue(delivered)
        val outcome = vm.stop.value.outcome
        assertEquals(ChatStopDelivery.DELIVERED, outcome?.delivery)
        assertFalse(outcome!!.ended)
        assertNotNull(outcome.message)
        assertTrue(chatStopOutcomeText(outcome).contains("실제로 멈추는지는 그 요청이 정해요"))
        assertFalse(chatStopOutcomeText(outcome).contains("멈췄"))
        // And the picker was re-read, so the sheet is not offering to stop it
        // a second time.
        assertEquals("/api/chat/requests", server.takeRequest().path)
        assertEquals(ChatRequestState.DONE, vm.requests.value.list?.requests?.first()?.state)
    }

    // A refusal arrives as 409 with the whole outcome, and it is an answer about
    // one request — not an error, and not a message that went anywhere else.
    @Test
    fun aRefusalIsAnAnswerAboutThatRequestAndNotADelivery() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(requestList(request(2, ChatRequestState.RUNNING), running = 1)))
        vm.beginRequests()
        vm.loadRequests()
        server.takeRequest()
        server.enqueue(
            MockResponse().setResponseCode(409).setBody(
                """{"key":"2","lane":"parent","message_id":2,"delivery":"refused",""" +
                    """"reason":"the receipt is not the running turn: done",""" +
                    """"ended":true,"end_status":"ok","target":${request(2, ChatRequestState.DONE, endStatus = "ok")}}""",
            ),
        )
        server.enqueue(MockResponse().setBody(requestList(request(2, ChatRequestState.DONE, endStatus = "ok"))))

        val delivered = vm.conveyStop(key = "2", intentId = "stop-1", text = "그만")

        assertFalse("a refusal is not a delivery", delivered)
        val outcome = vm.stop.value.outcome
        assertEquals(ChatStopDelivery.REFUSED, outcome?.delivery)
        assertNull("a refusal is an outcome, not an error", vm.stop.value.error)
        assertEquals(ChatRequestState.DONE, outcome?.target?.state)
        val said = chatStopOutcomeText(outcome!!)
        assertTrue(said.contains("전하지 못했어요"))
        assertTrue("the words must not be said to carry over", said.contains("다른 요청으로 넘어가지 않아요"))
    }

    // The refusal says where that request is **and** why the platform said no.
    // One of the two alone leaves a person guessing which request was refused,
    // or what the platform objected to.
    @Test
    fun aRefusalSaysWhereTheRequestIsAndWhyThePlatformSaidNo() {
        val outcome = ChatStopOutcome(
            key = "2",
            lane = ChatRequestLane.PARENT,
            messageId = 2,
            delivery = ChatStopDelivery.REFUSED,
            reason = "the receipt is not the running turn: done",
            ended = true,
            endStatus = "ok",
            target = ChatInFlightRequest(
                key = "2",
                lane = ChatRequestLane.PARENT,
                messageId = 2,
                state = ChatRequestState.DONE,
                endStatus = "ok",
            ),
        )

        val said = chatStopOutcomeText(outcome)

        assertTrue("the request's own state has to be there", said.contains("끝났어요"))
        assertTrue("the platform's reason has to be there", said.contains("the receipt is not the running turn: done"))
        assertTrue("the reason has to read as the platform's", said.contains("플랫폼의 사유"))
        assertTrue("the words must not be said to carry over", said.contains("다른 요청으로 넘어가지 않아요"))
    }

    // A request this server has no receipt for cannot be named at all. Its own
    // sentence: neither "not yours" nor "it has finished".
    @Test
    fun anUnnameableRequestIsItsOwnSentence() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(
            MockResponse().setResponseCode(422)
                .setBody("""{"code":"request_unidentified","error":"no receipt"}"""),
        )
        server.enqueue(MockResponse().setBody(requestList()))

        vm.conveyStop(key = "2", intentId = "stop-1", text = "그만")
        server.takeRequest()

        assertEquals(ChatStopError.UNIDENTIFIED, vm.stop.value.error)
        assertNull(vm.stop.value.outcome)
        assertTrue(ChatStopError.UNIDENTIFIED.message.contains("요청 자체는 그대로예요"))
    }

    // The two 409s are different facts: one is a refusal of this intent, the
    // other is an id already used for different words.
    @Test
    fun aUsedIntentIdWithDifferentWordsIsNotARefusal() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(
            MockResponse().setResponseCode(409)
                .setBody("""{"code":"stop_conflict","error":"that intent id is already used"}"""),
        )
        server.enqueue(MockResponse().setBody(requestList()))

        vm.conveyStop(key = "2", intentId = "stop-1", text = "다른 말")
        server.takeRequest()

        assertEquals(ChatStopError.CONFLICT, vm.stop.value.error)
        assertNull("a conflict is not a refusal of words that never went out", vm.stop.value.outcome)
    }

    @Test
    fun closingThePickerDropsItAndTheLastOutcome() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody(requestList(request(2, ChatRequestState.RUNNING), running = 1)))
        vm.beginRequests()
        vm.loadRequests()
        server.takeRequest()

        vm.closeRequests()

        assertFalse(vm.requests.value.open)
        assertNull(vm.requests.value.list)
        assertNull(vm.stop.value.outcome)
    }

    // Each state is its own sentence, and none of the four that are not endings
    // may read as one.
    @Test
    fun everyStateSaysWhatItIsAndIsNotAnEnding() {
        val notEndings = mapOf(
            ChatRequestState.LOST to "끝났다는 뜻은 아니에요",
            ChatRequestState.EXPIRED to "끝났다는 뜻은 아니에요",
            ChatRequestState.ABSENT to "끝났다는 뜻은 아니에요",
            ChatRequestState.UNKNOWN to "쉬는 중이라는 뜻은 아니에요",
        )
        notEndings.forEach { (state, reassurance) ->
            val said = chatRequestStateText(ChatInFlightRequest(messageId = 1, state = state))
            assertTrue("$state should say it is not an ending: $said", said.contains(reassurance))
        }
        assertTrue(
            chatRequestStateText(ChatInFlightRequest(state = ChatRequestState.RUNNING)).contains("지금 하고 있어요"),
        )
        assertTrue(
            chatRequestStateText(ChatInFlightRequest(state = ChatRequestState.QUEUED)).contains("기다려요"),
        )
        assertEquals(
            "끝났어요",
            chatRequestStateText(ChatInFlightRequest(state = ChatRequestState.DONE, endStatus = "ok")),
        )
        assertEquals(
            "그만뒀어요",
            chatRequestStateText(ChatInFlightRequest(state = ChatRequestState.DONE, endStatus = "canceled")),
        )
        // A word this build has never heard of is not drawn as resting.
        val future = chatRequestStateText(ChatInFlightRequest(state = "something-new"))
        assertTrue(future.contains("쉬는 중이라는 뜻은 아니에요"))
    }

    // A bounded page must not read as "this is everything".
    @Test
    fun aBoundedPageSaysWhatItLeftOut() {
        val list = ChatRequestList(
            requests = List(6) { ChatInFlightRequest(messageId = it.toLong() + 1, state = ChatRequestState.DONE) },
            examined = 6,
            bound = 6,
            truncated = true,
        )
        assertTrue(chatRequestsNote(list).contains("오래된 요청은 이 목록에 없어요"))
        assertTrue(chatRequestsNote(ChatRequestList(monitorObserved = true)).contains("없어요"))
        // The monitor not answering is its own sentence, never an empty list.
        assertTrue(chatRequestsNote(ChatRequestList()).contains("없다는 뜻은 아니에요"))
    }

    // A handed-over request is picked and told by the same path a parent request
    // is — the lane is the server's business, and the key is the only thing the
    // app holds. The key goes into the path **as the server named it**: it is one
    // path segment, and `:` is legal in one, so nothing about it is rewritten on
    // the way out. Escaping it would arrive as a different key and name nothing.
    @Test
    fun aHandedOverRequestIsNamedByTheKeyTheServerGaveIt() = runTest {
        val key = "monitor:3f2a1b0c9d8e7f60"
        val handedOver = """{"key":"$key","lane":"monitor","message_id":0,"content":"",""" +
            """"task_id":"T-7","created_at":1,"state":"${ChatRequestState.RUNNING}","seq":1,""" +
            """"end_status":"","stoppable":true}"""
        val vm = ChatViewModel(api())
        server.enqueue(
            MockResponse().setBody(
                """{"requests":[$handedOver],"running":1,"queued":0,"examined":1,"bound":6,""" +
                    """"truncated":false,"handed_over":1,"monitor_observed":true}""",
            ),
        )
        vm.beginRequests()
        vm.loadRequests()
        server.takeRequest()

        // Read back as the monitor's, labelled as handed over rather than by a
        // message body it has none of.
        val row = vm.requests.value.list!!.requests.single()
        assertEquals(ChatRequestLane.MONITOR, row.lane)
        assertEquals(key, row.key)
        assertTrue(row.stoppable)
        // An older backend may still send the work record; the label does not use it.
        assertEquals("인계된 요청", chatRequestLabel(row))

        server.enqueue(
            MockResponse().setBody(
                """{"key":"$key","lane":"monitor","message_id":0,"delivery":"delivered",""" +
                    """"ended":false,"target":$handedOver}""",
            ),
        )
        server.enqueue(MockResponse().setBody("""{"requests":[],"examined":0,"bound":6,"monitor_observed":true}"""))

        assertTrue(vm.conveyStop(key = key, intentId = "stop-m1", text = "그만해 주세요"))

        val sent = server.takeRequest()
        assertEquals("/api/chat/requests/$key/stop", sent.path)
        // The receipt the key stands for is the server's alone — it cannot be in
        // what the app sent, in either direction.
        assertFalse(sent.body.readUtf8().contains("ticket"))
        val outcome = vm.stop.value.outcome!!
        assertEquals(ChatRequestLane.MONITOR, outcome.lane)
        assertFalse(outcome.ended)
    }

    // A key that names nothing is answered about that key, and the words are not
    // re-aimed at whatever else is running.
    @Test
    fun aKeyThatNamesNothingIsRefusedAboutThatKey() = runTest {
        val vm = ChatViewModel(api())
        server.enqueue(MockResponse().setBody("""{"requests":[],"examined":0,"bound":6,"monitor_observed":true}"""))
        vm.beginRequests()
        vm.loadRequests()
        server.takeRequest()
        server.enqueue(
            MockResponse().setResponseCode(404).setBody(
                """{"code":"request_not_found","error":"that request is not one this conversation can name now"}""",
            ),
        )

        assertFalse(vm.conveyStop(key = "monitor:ffffffffffffffff", intentId = "stop-m2", text = "그만"))

        assertEquals("/api/chat/requests/monitor:ffffffffffffffff/stop", server.takeRequest().path)
        // Not decoded as a refusal about a request — there is no request to
        // report on, so it stays an error the sheet shows as one.
        assertNull(vm.stop.value.outcome)
        assertNotNull(vm.stop.value.error)
    }

    // Only a refusal is read out of a 409 body; anything else stays an error.
    @Test
    fun onlyARefusalIsDecodedFromARejectedBody() {
        assertNotNull(chatStopRefusal("""{"key":"2","delivery":"refused","reason":"x"}"""))
        assertNull(chatStopRefusal("""{"code":"stop_conflict","error":"x"}"""))
        assertNull(chatStopRefusal("not json at all"))
        assertNull(chatStopRefusal("""{"key":"2","delivery":"delivered"}"""))
    }
}
