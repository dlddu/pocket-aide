package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// Winding down **one** request of this conversation (PRD-1 AC12, platform
// AC-J9's targeted mid-turn message).
//
// The chat already had a mid-turn path: a message sent while a reply is being
// written is offered to the turn in progress. What it could not do is say
// *which* request it was for — so by the time a tap arrived, the request the
// person was looking at may have ended and the next one started, and an intent
// to stop reached a request nobody asked to stop.
//
// Three things this screen does not do, each because the server does it once so
// every surface agrees:
//
//  - it does not decide what is stoppable. [ChatInFlightRequest.stoppable] is
//    the server's, so a state a newer platform starts sending is not offered as
//    stoppable by an older build that never heard of it;
//  - it does not hold the platform receipt. A request is named by the id of the
//    person's own chat message, and the receipt — which names a run of a
//    conversation inside the session's pod — is not in any answer the app reads;
//  - it does not read "delivered" as "stopped". Those are two fields on purpose.

/** The two conversations of this session a request can belong to (platform AC-N11). */
object ChatRequestLane {
    /** A request this chat sent itself. The parent runs one turn at a time. */
    const val PARENT = "parent"

    /** A request already handed to the separate monitor, which runs it in its
     * own lane — concurrently with the parent's turn. */
    const val MONITOR = "monitor"
}

@Serializable
data class ChatInFlightRequest(
    /**
     * The name this request is picked by, stable across lanes. A parent row is
     * its message id; a handed-over turn is `monitor:<digest>`. Both lanes
     * number their turns independently, so a key that was only the number
     * could land in the other lane.
     */
    val key: String = "",
    /** Which conversation runs it — one of [ChatRequestLane]. */
    val lane: String = ChatRequestLane.PARENT,
    @SerialName("message_id") val messageId: Long = 0,
    val content: String = "",
    @SerialName("created_at") val createdAt: Long = 0,
    val state: String = "",
    // The turn this request became in the session's conversation, 0 before it
    // started. It lines a row up with the transcript and is nothing to act on.
    val seq: Int = 0,
    // The turn's own end status once it is done — ok · error · timeout ·
    // canceled. The only field here that reports an ending.
    @SerialName("end_status") val endStatus: String = "",
    // Whether an intent can be delivered to this request right now. Derived by
    // the server, once, and never re-derived from [state] here: a screen that
    // did would offer to stop something a newer platform says is not running.
    val stoppable: Boolean = false,
)

/**
 * What this conversation has in flight.
 *
 * [running] and [queued] are carried rather than counted here, and [examined]
 * with [bound] and [truncated] say what the page covers — a list that is empty
 * for want of a receipt and one that is empty because nothing is running are
 * the same list and a different fact.
 */
@Serializable
data class ChatRequestList(
    val requests: List<ChatInFlightRequest> = emptyList(),
    val running: Int = 0,
    val queued: Int = 0,
    val examined: Int = 0,
    val bound: Int = 0,
    val truncated: Boolean = false,
    /** How many rows are the monitor's. Counted rather than derived, because a
     * merged list makes "nothing of mine is running" and "nothing is handed
     * over" easy to confuse. */
    @SerialName("handed_over") val handedOver: Int = 0,
    /** Whether the monitor answered about itself. False with no handed-over
     * rows is **not** "nothing is handed over" — it is "the monitor did not
     * say", which must never be drawn as idle. */
    @SerialName("monitor_observed") val monitorObserved: Boolean = false,
)

/**
 * What one intent did.
 *
 * [delivery] says what became of the **words**; [ended] and [endStatus] report
 * the **turn**, and only ever because the target's own state says it is over. A
 * delivered intent leaves [ended] false: the turn was told, and whether it winds
 * down is its own business.
 */
@Serializable
data class ChatStopOutcome(
    /** The request this intent named, in the app's own vocabulary. */
    val key: String = "",
    /** Which conversation held it. */
    val lane: String = "",
    @SerialName("message_id") val messageId: Long = 0,
    val delivery: String = "",
    // The platform's own words for a refusal, relayed unchanged.
    val reason: String = "",
    val target: ChatInFlightRequest? = null,
    val ended: Boolean = false,
    @SerialName("end_status") val endStatus: String = "",
    // The intent as it was stored in the conversation, present exactly when it
    // was delivered — it is then part of that turn and reads as a message that
    // went out.
    val message: ChatMessage? = null,
)

/** The states the backend answers with. Kept as constants so one typo is one
 * place rather than a row that silently draws as unknown. */
object ChatRequestState {
    const val RUNNING = "running"
    const val QUEUED = "queued"
    const val DONE = "done"
    const val LOST = "lost"
    const val EXPIRED = "expired"
    const val ABSENT = "absent"
    const val UNKNOWN = "unknown"
}

object ChatStopDelivery {
    const val DELIVERED = "delivered"
    const val REPLAYED = "replayed"
    const val REFUSED = "refused"
}

/**
 * What a row is called. A parent row is the person's own words; a handed-over
 * one has none in this conversation, so it is named only as handed over —
 * making words up would put them in the person's mouth.
 */
fun chatRequestLabel(request: ChatInFlightRequest): String = when {
    request.lane == ChatRequestLane.MONITOR -> "인계된 요청"
    request.content.isNotBlank() -> request.content
    else -> "내가 보낸 요청"
}

/**
 * What one request's row says about where it stands. Every case is its own
 * sentence, and in each the reassuring reading is the wrong one.
 */
fun chatRequestStateText(request: ChatInFlightRequest): String = when (request.state) {
    ChatRequestState.RUNNING -> "지금 하고 있어요"
    ChatRequestState.QUEUED -> "접수됐고 앞 요청이 끝나길 기다려요"
    ChatRequestState.DONE -> when (request.endStatus) {
        "", "ok" -> "끝났어요"
        "canceled" -> "그만뒀어요"
        else -> "잘 끝나지 못했어요 (${request.endStatus})"
    }
    ChatRequestState.LOST ->
        "이 요청을 맡았던 세션 실행이 다시 시작돼, 지금 상태를 알 수 없어요 — 끝났다는 뜻은 아니에요"
    ChatRequestState.EXPIRED -> "세션이 이 요청의 기록을 더는 갖고 있지 않아요 — 끝났다는 뜻은 아니에요"
    ChatRequestState.ABSENT -> "세션이 이 요청을 모른다고 해요 — 끝났다는 뜻은 아니에요"
    else -> "상태를 읽지 못했어요 — 쉬는 중이라는 뜻은 아니에요"
}

/**
 * What the picker says about itself above the rows.
 *
 * An empty page and a page the bound cut short are different sentences: a
 * bounded page that read as "this is everything" would tell a person nothing of
 * theirs is running when older requests were never asked about.
 */
fun chatRequestsNote(list: ChatRequestList): String = when {
    // The monitor not answering is its own sentence. An empty list drawn for it
    // would say nothing is handed over, which nobody checked.
    list.requests.isEmpty() && !list.monitorObserved ->
        "지금 내가 보낸 요청은 없고, 인계된 요청은 모니터가 알려 주지 않았어요 — 없다는 뜻은 아니에요."
    list.requests.isEmpty() -> "지금 진행 중이거나 접수된 요청이 없어요."
    list.truncated -> "최근 ${list.examined}건만 확인했어요 — 그보다 오래된 요청은 이 목록에 없어요."
    else ->
        "최근 ${list.examined}건을 확인했어요 · 진행 중 ${list.running}건 · 대기 ${list.queued}건" +
            " · 인계된 요청 ${list.handedOver}건"
}

/**
 * What the outcome of one intent says.
 *
 * "전달했어요" never becomes "멈췄어요": the turn was handed the words, and the
 * only thing that reports an ending is the target's own state. Saying otherwise
 * would tell a person their work stopped when it may well be carrying on.
 */
fun chatStopOutcomeText(outcome: ChatStopOutcome): String = when (outcome.delivery) {
    ChatStopDelivery.DELIVERED, ChatStopDelivery.REPLAYED ->
        if (outcome.ended) {
            "전달했고, 그 요청은 이미 끝났어요."
        } else {
            "진행 중인 그 요청에 전달했어요 — 실제로 멈추는지는 그 요청이 정해요."
        }
    ChatStopDelivery.REFUSED -> {
        // A refusal is an answer about one request, so it says where that
        // request is **and** the platform's own words for saying no. The state
        // alone leaves a person guessing what the platform objected to, and the
        // reason alone leaves them guessing which request was refused.
        val where = outcome.target?.let { chatRequestStateText(it) }
        val parts = listOfNotNull(
            where?.takeIf { it.isNotBlank() },
            outcome.reason.takeIf { it.isNotBlank() }?.let { "플랫폼의 사유: $it" },
        )
        val why = parts.joinToString(". ")
        "전하지 못했어요${if (why.isEmpty()) "" else ": $why"}. 이 말은 다른 요청으로 넘어가지 않아요."
    }
    else -> "결과를 읽지 못했어요."
}

/** Why the picker cannot be shown. Each is its own sentence. */
enum class ChatRequestsError(val message: String) {
    UNSUPPORTED("이 대화의 세션은 진행 중인 요청에 말을 전하는 길이 없어요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아, 지금 진행 중인 요청이 없어요."),
    UNREACHABLE("진행 중인 요청을 불러오지 못했어요. 잠시 뒤 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatRequestsError = when (e) {
            is ApiException.BadStatus -> when (e.status) {
                501 -> UNSUPPORTED
                409 -> UNAVAILABLE
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}

/**
 * Why one intent could not be answered at all.
 *
 * A **refusal** is not here: it is an outcome with the request's own state, and
 * folding it in with these would lose the one thing a person acts on.
 */
enum class ChatStopError(val message: String) {
    // The server has no receipt for that request, so it cannot be named. Not
    // "it is not yours" and not "it has finished".
    UNIDENTIFIED("이 요청은 접수 번호가 없어 지목할 수 없어요. 요청 자체는 그대로예요."),
    NOT_FOUND("이 대화에 그 요청이 없어요."),
    CONFLICT("같은 요청에 다른 말이 이미 전해졌어요. 화면을 다시 읽어 주세요."),
    INVALID("전할 말을 한 글자 이상 적어 주세요."),
    UNSUPPORTED("이 대화의 세션은 진행 중인 요청에 말을 전하는 길이 없어요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아 전하지 못했어요."),
    UNREACHABLE("전하지 못했어요. 잠시 뒤 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatStopError = when (e) {
            is ApiException.BadStatus -> when (e.status) {
                400 -> INVALID
                404 -> NOT_FOUND
                409 -> if (e.body.contains("stop_conflict")) CONFLICT else UNAVAILABLE
                422 -> UNIDENTIFIED
                501 -> UNSUPPORTED
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}

private val stopJson = Json { ignoreUnknownKeys = true }

/**
 * The refusal inside a 409, or null when that 409 was about something else.
 *
 * A refused intent comes back as 409 **with the whole outcome**, because the
 * reason and the request's own state are what a person acts on. The other 409 —
 * an intent id already used for different words — carries a code and no
 * delivery, and must stay an error rather than being drawn as a refusal of
 * words that were never sent.
 */
fun chatStopRefusal(body: String): ChatStopOutcome? {
    val decoded = try {
        stopJson.decodeFromString(ChatStopOutcome.serializer(), body)
    } catch (_: Exception) {
        return null
    }
    return decoded.takeIf { it.delivery == ChatStopDelivery.REFUSED }
}

@Serializable
internal data class ChatStopPayload(val id: String, val text: String)

/**
 * Which of this person's own recent requests the session is running.
 *
 * A read somebody takes — the picker they open before naming one — not something
 * a poll does: it costs one platform read per candidate, and the screen has no
 * reason to refresh while nobody is looking.
 */
suspend fun ApiClient.chatRequests(): ChatRequestList =
    get("/api/chat/requests", ChatRequestList.serializer())

/**
 * Conveys one intent to the single request [key] names, in whichever of this
 * session's two conversations holds it.
 *
 * [intentId] is the idempotency key: the same id with the same words is answered
 * from the first delivery rather than reaching the turn twice. A refusal is
 * returned as an outcome, not thrown — the words did not reach a turn, and the
 * screen has to say which request they were for and where it stands.
 */
suspend fun ApiClient.stopChatRequest(key: String, intentId: String, text: String): ChatStopOutcome =
    try {
        post(
            // The key goes in as the server named it. It is one path segment and
            // `:` is legal in one, so a monitor key needs no escaping — and
            // escaping it here would be escaped a second time when the segment
            // is built, arriving as `monitor%253A…`, which names nothing.
            "/api/chat/requests/$key/stop",
            ChatStopPayload(id = intentId, text = text),
            ChatStopPayload.serializer(),
            ChatStopOutcome.serializer(),
        )
    } catch (e: ApiException.BadStatus) {
        chatStopRefusal(e.body) ?: throw e
    }
