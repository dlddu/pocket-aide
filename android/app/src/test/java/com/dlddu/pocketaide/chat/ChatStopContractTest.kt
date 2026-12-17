package com.dlddu.pocketaide.chat

import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * The app decoding the **server's own** bodies for AC12.
 *
 * Every other test here reads fixtures the app's authors wrote, which is exactly
 * the gap this one closes: a field renamed on both sides of a hand-written
 * fixture leaves both suites green and the real app blank. The file read below
 * is recorded by the backend's own test from the real router
 * (`backend/internal/handlers/chat_stop_contract_test.go`, `-update` to rewrite
 * it), so a rename there fails here — in the app's CI job, where the app is what
 * breaks.
 *
 * It is read from the repo rather than copied into the app's resources for the
 * same reason: a copy is a second fixture, and a second fixture drifts.
 */
class ChatStopContractTest {
    private val json = Json { ignoreUnknownKeys = true }

    private fun contract(): JsonObject {
        // The unit-test working directory is the Gradle module, but that is not
        // worth depending on — walk up for the file instead, so the test says
        // "the recording is missing" rather than "the path was wrong".
        var dir: File? = File("").absoluteFile
        while (dir != null) {
            val candidate = File(dir, "backend/internal/handlers/testdata/chat_stop_contract.json")
            if (candidate.isFile) return json.parseToJsonElement(candidate.readText()) as JsonObject
            dir = dir.parentFile
        }
        throw AssertionError(
            "backend/internal/handlers/testdata/chat_stop_contract.json was not found above " +
                File("").absolutePath +
                " — the backend records it (go test ./internal/handlers -run WireContract -update).",
        )
    }

    private fun <T> decode(key: String, serializer: KSerializer<T>): T {
        val body = contract()[key] ?: throw AssertionError("the recording has no \"$key\" body")
        return json.decodeFromString(serializer, body.toString())
    }

    // The picker, as the server really answers it.
    @Test
    fun theAppReadsTheServersOwnRequestList() {
        val list = decode("requests", ChatRequestList.serializer())

        assertEquals(2, list.requests.size)
        assertEquals(1, list.running)
        assertFalse(list.truncated)
        assertTrue("the bound has to arrive, or the note cannot be written", list.bound > 0)
        val running = list.requests.first { it.state == ChatRequestState.RUNNING }
        assertTrue("the content is what the picker shows", running.content.isNotBlank())
        assertTrue(running.messageId > 0)
        assertTrue("the key must arrive or nothing can be picked", running.key.isNotBlank())
        assertEquals(ChatRequestLane.PARENT, running.lane)
        assertTrue("stoppable is the server's and has to arrive", running.stoppable)
        val done = list.requests.first { it.state == ChatRequestState.DONE }
        assertEquals("ok", done.endStatus)
        assertFalse(done.stoppable)
        // The receipt names a run inside the session's pod. It must not be in
        // anything the app receives.
        val raw = contract()["requests"].toString()
        assertFalse("the receipt leaked into the picker: $raw", raw.contains("ticket"))
        assertFalse(raw.contains("epoch"))
    }

    // A delivery, which reports no ending.
    @Test
    fun theAppReadsADeliveryAndSeesNoEnding() {
        val outcome = decode("delivered", ChatStopOutcome.serializer())

        assertEquals(ChatStopDelivery.DELIVERED, outcome.delivery)
        assertFalse("a delivery is not an ending", outcome.ended)
        assertEquals("", outcome.endStatus)
        assertEquals(ChatRequestState.RUNNING, outcome.target?.state)
        assertNotNull("a delivered intent reads as a message that went out", outcome.message)
        assertEquals(ChatMessage.ROLE_USER, outcome.message?.role)
        assertEquals(ChatRequestLane.PARENT, outcome.lane)
        assertTrue(outcome.key.isNotBlank())
        assertTrue(chatStopOutcomeText(outcome).contains("실제로 멈추는지는 그 요청이 정해요"))
    }

    // A refusal, which arrives on a 409 and carries the request's own state.
    @Test
    fun theAppReadsARefusalOutOfTheRejectedBody() {
        val body = contract()["refused"].toString()
        val outcome = chatStopRefusal(body)

        assertNotNull("the 409 body has to decode as a refusal", outcome)
        assertEquals(ChatStopDelivery.REFUSED, outcome!!.delivery)
        assertTrue("the platform's reason has to arrive", outcome.reason.isNotBlank())
        assertEquals(ChatRequestState.DONE, outcome.target?.state)
        assertEquals("ok", outcome.target?.endStatus)
        assertNull("a refusal stores nothing", outcome.message)
        // The recorded bytes carry the platform's reason, and the screen has to
        // show it next to the request's state — the state alone says nothing
        // about why the platform refused.
        val said = chatStopOutcomeText(outcome)
        assertTrue("the platform's reason has to reach the screen", said.contains(outcome.reason))
        assertTrue("the request's own state has to reach the screen too", said.contains("끝났어요"))
        assertTrue(said.contains("다른 요청으로 넘어가지 않아요"))
    }

    // The three codes that are not about one request. The app maps each to its
    // own sentence, and these are the strings it maps.
    @Test
    fun theAppTellsTheThreeNonRefusalAnswersApart() {
        val codes = listOf("unidentified", "not_found", "unavailable").associateWith {
            json.parseToJsonElement(contract()[it].toString()).let { body ->
                (body as JsonObject)["code"].toString().trim('"')
            }
        }
        assertEquals("request_unidentified", codes["unidentified"])
        assertEquals("request_not_found", codes["not_found"])
        assertEquals("stop_unavailable", codes["unavailable"])
        // And a refusal body is not one of them, so the app cannot read a
        // conflict as a refusal or the other way round.
        assertNull(chatStopRefusal(contract()["unidentified"].toString()))
        assertNull(chatStopRefusal(contract()["unavailable"].toString()))
    }
}
