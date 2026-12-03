package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// Where the separate monitor of this conversation stands.
//
// The task panel answers about *tasks*. This answers about the thing that moves
// them: a request a person sends on a task waiting for their judgement is handed
// to a monitor conversation they cannot see (platform AC-N14), so the panel
// could show a task sitting in review and nothing about whether anything was
// looking at it.
//
// Four readings stay apart here, and in each the wrong one is the reassuring
// one:
//
//  - **no separate monitor** is a session that runs one conversation, not a
//    monitor with nothing to do;
//  - **not observed** is the monitor not answering about itself, not an idle
//    monitor;
//  - **lost with a restart** is the queued prompt going with the monitor's
//    previous run — the request itself is still owed;
//  - **this run only** is what the recent-activity list covers, so an empty
//    list after a restart is not a quiet monitor.
//
// Nothing here writes. The summary line and the panel are reads, and the one
// thing a person can do from them is open one turn's own log.

@Serializable
data class ChatMonitor(
    @SerialName("session_id") val sessionId: String = "",
    // Whether this conversation's session runs a separate monitor at all.
    // Everything below is absent when it does not.
    val paired: Boolean = false,
    val lane: ChatMonitorLane? = null,
    val requests: List<ChatMonitorRequest> = emptyList(),
    val counts: ChatMonitorCounts? = null,
    val activity: ChatMonitorActivity? = null,
    // The platform's queue was itself a window onto more.
    val truncated: Boolean = false,
)

@Serializable
data class ChatMonitorLane(
    // Read first: everything else means nothing when this is false.
    val observed: Boolean = false,
    val unobserved: String = "",
    // Which run of the monitor this is about. Two reads naming different runs
    // are how a restart becomes visible from outside — the monitor's
    // conversation and its receipts both start again and neither says it used
    // to be otherwise.
    val run: String = "",
    val working: Boolean = false,
    val finished: Long = 0,
)

@Serializable
data class ChatMonitorRequest(
    @SerialName("turn_id") val turnId: Long = 0,
    @SerialName("task_id") val taskId: String = "",
    @SerialName("request_id") val requestId: String = "",
    val outcome: String = "",
    // The two readings that must never be drawn as progress. The backend sets
    // them so every surface agrees; the app does not re-derive them from
    // [outcome], which would miss a word a newer platform starts sending.
    val lost: Boolean = false,
    val unobserved: Boolean = false,
    // The turn this prompt became in the monitor's conversation, once started.
    // Zero means it has not started, and it is what lines a request up with a
    // row of the recent activity.
    val turn: Int = 0,
    val attempts: Long = 0,
    @SerialName("handed_at") val handedAt: String = "",
)

@Serializable
data class ChatMonitorCounts(
    val waiting: Int = 0,
    val running: Int = 0,
    val lost: Int = 0,
    val unknown: Int = 0,
    val total: Int = 0,
)

@Serializable
data class ChatMonitorActivity(
    // Always true, and carried rather than assumed: the one thing the app must
    // not do is show this list as the monitor's history.
    @SerialName("this_run_only") val thisRunOnly: Boolean = false,
    val observed: Boolean = false,
    val unobserved: String = "",
    val turns: List<ChatMonitorTurn> = emptyList(),
    val kept: Int = 0,
    val truncated: Boolean = false,
)

@Serializable
data class ChatMonitorTurn(
    // The platform's own id for this turn of the monitor. Opaque to the app and
    // the only thing the log read is asked for.
    val receipt: String = "",
    val state: String = "",
    val turn: Int = 0,
    val ended: Boolean = false,
    // A turn that ended badly is a result, not a missing one.
    val failed: Boolean = false,
    val status: String = "",
    @SerialName("queued_at") val queuedAt: String = "",
    @SerialName("started_at") val startedAt: String = "",
    @SerialName("ended_at") val endedAt: String = "",
)

/** One turn of the monitor as a person opens it from the panel. */
@Serializable
data class ChatMonitorLog(
    @SerialName("session_id") val sessionId: String = "",
    val receipt: String = "",
    val run: String = "",
    val turn: Int = 0,
    val state: String = "",
    val ended: Boolean = false,
    val failed: Boolean = false,
    val status: String = "",
    val answer: String = "",
    @SerialName("ended_at") val endedAt: String = "",
    // The turn has not ended, so this account can still change. Shown as such
    // rather than presented as the monitor's final word.
    val partial: Boolean = false,
)

/**
 * What the summary line says, as one value the line and its tests agree on.
 *
 * It is a type rather than a formatted string because the five cases are five
 * different sentences, and deciding between them in the composable would put
 * the decision where no test can reach it without drawing a screen.
 */
sealed interface ChatMonitorSummary {
    /** This conversation's session runs one lane — there is no separate monitor. */
    data object NotPaired : ChatMonitorSummary

    /** The monitor did not answer about itself. Not idle. */
    data object Unobserved : ChatMonitorSummary

    /**
     * The monitor answered. [running] is what it is carrying, [waiting] what is
     * still owed to it, and [attention] is what needs somebody to look —
     * prompts lost with a restart plus rows nobody could ask about.
     */
    data class Standing(
        val working: Boolean,
        val running: Int,
        val waiting: Int,
        val attention: Int,
    ) : ChatMonitorSummary
}

/**
 * The summary of one read.
 *
 * A paired monitor whose lane half is missing is [ChatMonitorSummary.Unobserved]
 * rather than a resting monitor: an answer the app cannot read is not an answer
 * that nothing is happening.
 */
fun ChatMonitor.summary(): ChatMonitorSummary {
    val answered = lane
    if (!paired) return ChatMonitorSummary.NotPaired
    if (answered == null || !answered.observed) return ChatMonitorSummary.Unobserved
    return ChatMonitorSummary.Standing(
        working = answered.working,
        running = counts?.running ?: 0,
        waiting = counts?.waiting ?: 0,
        attention = (counts?.lost ?: 0) + (counts?.unknown ?: 0),
    )
}

/**
 * The activity row that belongs to one handed-over request, or null when none
 * does.
 *
 * The join is the turn number, which both sides carry for exactly this: a
 * request that has not started has no turn and so no log to open, and matching
 * on anything else would offer a person the log of a different turn.
 */
fun ChatMonitor.turnOf(request: ChatMonitorRequest): ChatMonitorTurn? =
    if (request.turn == 0) null else activity?.turns?.firstOrNull { it.turn == request.turn }

/**
 * Why the panel cannot show the monitor. Each is its own sentence — "there is
 * no separate monitor" is an answer, never one of these.
 */
enum class ChatMonitorError(val message: String) {
    UNSUPPORTED("이 대화의 세션은 분리된 모니터를 두지 않아요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아 모니터 상태를 읽지 못했어요. 메시지를 보내면 다시 읽어요."),
    UNREACHABLE("모니터 상태를 불러오지 못했어요. 잠시 뒤 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatMonitorError = when (e) {
            is ApiException.BadStatus -> when (e.status) {
                // The backend's own distinction, and the same two statuses the
                // task panel reads: 501 = this session keeps no work records,
                // 409 = it keeps them but is not awake to be read.
                501 -> UNSUPPORTED
                409 -> UNAVAILABLE
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}

/** Why one turn's log cannot be shown. */
enum class ChatMonitorLogError(val message: String) {
    // The log went with the monitor's restart. The request it belonged to may
    // well still be owed, so this says the record is gone and never that the
    // work is.
    GONE("그 회차의 기록은 지금 모니터에 없어요. 모니터가 다시 시작하면 회차 기록은 남지 않아요 — 요청 자체는 그대로예요."),
    UNSUPPORTED("이 대화의 세션은 분리된 모니터를 두지 않아요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아 회차 기록을 읽지 못했어요."),
    UNREACHABLE("회차 기록을 불러오지 못했어요. 잠시 뒤 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatMonitorLogError = when (e) {
            is ApiException.BadStatus -> when (e.status) {
                404 -> GONE
                501 -> UNSUPPORTED
                409 -> UNAVAILABLE
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}

/** Where the separate monitor of this conversation stands. A read: it starts nothing. */
suspend fun ApiClient.chatMonitor(): ChatMonitor =
    get("/api/chat/monitor", ChatMonitor.serializer())

/**
 * One turn of that monitor.
 *
 * Unlike the read above this one reaches the monitor's own conversation, which
 * is an access to the session and can wake it. It is called only when a person
 * asks for that one turn — never while the panel is merely on screen.
 */
suspend fun ApiClient.chatMonitorLog(receipt: String): ChatMonitorLog =
    get("/api/chat/monitor/turns/$receipt", ChatMonitorLog.serializer())
