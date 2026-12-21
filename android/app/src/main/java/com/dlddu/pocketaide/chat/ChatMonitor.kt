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
// Three readings stay apart here, and in each the wrong one is the reassuring
// one:
//
//  - **no separate monitor** is a session that runs one conversation, not a
//    monitor with nothing to do;
//  - **not observed** is the monitor not answering about itself, not an idle
//    monitor;
//  - **this run only** is what the recent-activity list covers, so an empty
//    list after a restart is not a quiet monitor.
//
// There is no list of requests owed to the monitor: the platform tells it about
// a review answer once and keeps no record (2026-12-13), and an answer it
// missed is an open turn the task panel already shows.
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
    val activity: ChatMonitorActivity? = null,
    // The monitor's regular round — whether it is coming back at all (platform
    // AC-P5). The two above say what it is doing now, which cannot tell a
    // monitor resting between rounds from one with no rounds left.
    val round: ChatMonitorRound? = null,
)

@Serializable
data class ChatMonitorRound(
    // Read first, like the lane's own: false means nobody could ask, and it is
    // **not** the same as the round being off. Off is a fact a person acts on
    // by pressing the switch; drawing it for "nobody could ask" would have them
    // turn on a round that is already running.
    val observed: Boolean = false,
    val unobserved: String = "",
    val enabled: Boolean = false,
    // Absent while the round is off — a remembered "30분마다" beside an off
    // switch reads as a round that is merely paused.
    val interval: String = "",
    @SerialName("next_run_at") val nextRunAt: String = "",
    // A round in flight right now, which is not what [enabled] means: an
    // enabled round is usually between rounds.
    val running: Boolean = false,
    val runs: Int = 0,
)

/** The switch body: the state the caller wants. */
@Serializable
data class ChatMonitorRoundSwitch(
    val enabled: Boolean,
    // Empty takes the platform's own default rather than naming one here.
    val interval: String = "",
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
    // What the monitor did in that turn: its own sentences and the display
    // names of the tools it called. The platform publishes nothing else —
    // no tool arguments, no results, no failure text, no reasoning.
    val steps: List<ChatMonitorStep> = emptyList(),
    // How many steps the platform's own bound left out.
    val dropped: Int = 0,
    // Whether the platform was recording that turn's steps at all. **False is
    // "cannot be determined"** — a turn of a previous run of the monitor, or
    // any turn from before the platform published any of this. It is not "the
    // monitor did nothing", and the screen must not draw it as that.
    val collected: Boolean = false,
)

@Serializable
data class ChatMonitorStep(
    val kind: String = "",
    val text: String = "",
    // The platform cut this sentence at its own bound; the monitor's own
    // conversation has it whole.
    val truncated: Boolean = false,
    // `<server>.<tool>`, the name the monitor's conversation already shows.
    val tool: String = "",
    val status: String = "",
    val at: String = "",
)

/** The step kinds and tool statuses the backend answers with. */
object ChatMonitorStepKind {
    const val MESSAGE = "message"
    const val TOOL = "tool"
}

object ChatMonitorToolStatus {
    const val STARTED = "started"
    const val FAILED = "failed"
}

/**
 * What one step's row says.
 *
 * A tool step is drawn as a tool, never as something the monitor said — the two
 * are separate kinds for that reason, and a row that mixed them would put a
 * tool name in the monitor's mouth.
 */
fun monitorStepText(step: ChatMonitorStep): String = when (step.kind) {
    ChatMonitorStepKind.TOOL -> when (step.status) {
        ChatMonitorToolStatus.FAILED -> "도구 ${step.tool} · 실패"
        else -> "도구 ${step.tool}"
    }
    ChatMonitorStepKind.MESSAGE -> if (step.truncated) step.text + " …(줄임)" else step.text
    // A kind this build does not know is not drawn as a blank row.
    else -> ""
}

/**
 * What the step list says about itself above the rows.
 *
 * The three cases are three different sentences, and the first is the one this
 * whole surface exists for: a turn nobody recorded is **not** a turn in which
 * nothing happened.
 */
fun monitorStepsNote(log: ChatMonitorLog): String = when {
    !log.collected ->
        "이 회차의 진행 내역은 기록되지 않아 확인할 수 없어요 — 모니터가 이 기능보다 먼저 돌던 회차예요. " +
            "아래 남긴 말은 그대로예요."
    log.steps.isEmpty() && log.partial -> "아직 보여 줄 진행 내역이 없어요."
    log.steps.isEmpty() -> "이 회차에는 보여 줄 진행 내역이 없었어요."
    log.dropped > 0 -> "진행 내역 ${log.steps.size}개 (${log.dropped}개는 생략됐어요)"
    else -> "진행 내역 ${log.steps.size}개"
}

/**
 * What the summary line says, as one value the line and its tests agree on.
 *
 * It is a type rather than a formatted string because the cases are different
 * sentences, and deciding between them in the composable would put
 * the decision where no test can reach it without drawing a screen.
 */
sealed interface ChatMonitorSummary {
    /** This conversation's session runs one lane — there is no separate monitor. */
    data object NotPaired : ChatMonitorSummary

    /** The monitor did not answer about itself. Not idle. */
    data object Unobserved : ChatMonitorSummary

    /** The monitor answered, and [working] is whether it is busy right now. */
    data class Standing(val working: Boolean) : ChatMonitorSummary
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
    return ChatMonitorSummary.Standing(working = answered.working)
}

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
    // The log went with the monitor's restart. The work it was about is still
    // in the task's turns, so this says the record is gone and never that the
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

/**
 * Turn the monitor's regular round on or off (platform AC-P5).
 *
 * A PUT of the wanted state, so a button pressed twice or a reply this app
 * never saw cannot leave the round toggled. It answers with the whole panel
 * re-read from the platform rather than with an echo, which is what lets the
 * screen draw one state: whatever it shows after a press is what the platform
 * actually holds.
 *
 * It queues the monitor nothing. The round's first pass is started by the
 * platform's own timer in the monitor's conversation, so pressing this never
 * puts a turn in the person's chat.
 */
suspend fun ApiClient.setChatMonitorRound(enabled: Boolean, interval: String = ""): ChatMonitor =
    put(
        "/api/chat/monitor/round",
        ChatMonitorRoundSwitch(enabled = enabled, interval = interval),
        ChatMonitorRoundSwitch.serializer(),
        ChatMonitor.serializer(),
    )

/**
 * What the round row says, as one value the row and its tests agree on.
 *
 * A type rather than a formatted string for the same reason
 * [ChatMonitorSummary] is one: the cases are different sentences and a switch
 * that is offered in some of them and not others, and deciding that inside the
 * composable would put the decision where no test can reach it without drawing
 * a screen.
 */
sealed interface ChatMonitorRoundState {
    /** No separate monitor, so there is no round and nothing to switch. */
    data object NotPaired : ChatMonitorRoundState

    /**
     * Nobody could ask. **Not off** — the switch is not offered here, because
     * turning "on" a round that may already be running is the one mistake this
     * distinction exists to prevent.
     */
    data class Unobserved(val why: String) : ChatMonitorRoundState

    /** The platform answered: the round is off, and can be turned on. */
    data object Off : ChatMonitorRoundState

    /** The platform answered: the round is on. */
    data class On(
        val interval: String,
        val nextRunAt: String,
        val running: Boolean,
        val runs: Int,
    ) : ChatMonitorRoundState
}

/** The round of one read. */
fun ChatMonitor.roundState(): ChatMonitorRoundState {
    if (!paired) return ChatMonitorRoundState.NotPaired
    val answered = round ?: return ChatMonitorRoundState.Unobserved(
        "모니터의 정기 확인 상태를 읽지 못했어요.",
    )
    if (!answered.observed) {
        return ChatMonitorRoundState.Unobserved(
            answered.unobserved.ifBlank { "모니터의 정기 확인 상태를 읽지 못했어요." },
        )
    }
    if (!answered.enabled) return ChatMonitorRoundState.Off
    return ChatMonitorRoundState.On(
        interval = answered.interval,
        nextRunAt = answered.nextRunAt,
        running = answered.running,
        runs = answered.runs,
    )
}

/**
 * How often the round runs, in words.
 *
 * Only the periods the platform's own switch can produce are spelled out; an
 * ISO period this build does not know is shown as itself rather than guessed
 * at, because a wrong "30분마다" is worse than an unfamiliar `PT45M`.
 */
fun monitorRoundIntervalText(interval: String): String = when (interval) {
    "PT1M" -> "1분마다"
    "PT5M" -> "5분마다"
    "PT10M" -> "10분마다"
    "PT15M" -> "15분마다"
    "PT30M" -> "30분마다"
    "PT1H" -> "1시간마다"
    "PT2H" -> "2시간마다"
    "PT6H" -> "6시간마다"
    "PT12H" -> "12시간마다"
    "P1D", "PT24H" -> "하루마다"
    "" -> ""
    else -> interval
}

/**
 * What the round row reads as.
 *
 * "꺼짐" is said only when the platform actually answered that it is off. The
 * unobserved case gets its own sentence, so a person is never told the round is
 * off because nobody could ask.
 */
fun monitorRoundText(state: ChatMonitorRoundState): String = when (state) {
    ChatMonitorRoundState.NotPaired -> "이 대화에는 분리된 모니터가 없어요."
    is ChatMonitorRoundState.Unobserved -> state.why
    ChatMonitorRoundState.Off -> "정기 확인 꺼짐 — 모니터가 스스로 다시 보지 않아요."
    is ChatMonitorRoundState.On -> buildString {
        append("정기 확인 켜짐")
        val every = monitorRoundIntervalText(state.interval)
        if (every.isNotBlank()) append(" · ").append(every)
        if (state.running) {
            append(" · 지금 확인 중")
        } else if (state.nextRunAt.isNotBlank()) {
            append(" · 다음 ").append(monitorRoundNextText(state.nextRunAt))
        }
    }
}

/**
 * The next round's time as the row shows it: the device's own clock, `HH:mm`.
 *
 * A timestamp this build cannot parse comes back as itself rather than as a
 * blank or a guess — an unfamiliar string is honest, an invented time is not.
 */
fun monitorRoundNextText(nextRunAt: String): String = try {
    java.time.OffsetDateTime.parse(nextRunAt)
        .atZoneSameInstant(java.time.ZoneId.systemDefault())
        .format(java.time.format.DateTimeFormatter.ofPattern("HH:mm"))
} catch (_: java.time.format.DateTimeParseException) {
    nextRunAt
}

/** Why the round could not be switched. Each is its own sentence. */
enum class ChatMonitorRoundError(val message: String) {
    // There is nothing to turn on — not a failure to retry.
    NO_MONITOR("이 대화의 세션은 분리된 모니터를 두지 않아 정기 확인이 없어요."),
    UNSUPPORTED("이 대화의 세션은 정기 확인을 켜고 끌 수 없어요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아 정기 확인을 바꾸지 못했어요. 메시지를 보내면 다시 시도할 수 있어요."),
    INVALID("그 주기로는 정기 확인을 돌릴 수 없어요."),
    UNREACHABLE("정기 확인을 바꾸지 못했어요. 잠시 뒤 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatMonitorRoundError = when (e) {
            is ApiException.BadStatus -> when {
                // 409 carries two different facts and the backend's own code
                // tells them apart: there is no monitor, or it is not awake.
                e.status == 409 && e.body.contains("monitor_round_unavailable") -> NO_MONITOR
                e.status == 409 -> UNAVAILABLE
                e.status == 501 -> UNSUPPORTED
                e.status == 400 -> INVALID
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}
