package com.dlddu.pocketaide.sessions

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException

@Serializable
data class AgentSessionPluginRefresh(
    val state: String = "",
    val added: List<String> = emptyList(),
    val updated: List<String> = emptyList(),
    val removed: List<String> = emptyList(),
) {
    val notice: String
        get() = when {
            state == "unconfigured" -> "이 세션에는 새로 받을 스킬이 없어요."
            added.isEmpty() && updated.isEmpty() && removed.isEmpty() -> "스킬이 이미 최신이에요."
            else -> "스킬을 새로 받았어요 — 추가 ${added.size} · 수정 ${updated.size} · 삭제 ${removed.size}. 다음 턴부터 반영돼요."
        }
}

/** The one turn a person chose to stop, kept as it was when they chose it. */
data class AgentSessionStopTarget(val turn: AgentSessionRunningTurn, val request: String)

/** What became of the words. An ending is only ever [turnState]'s to report. */
@Serializable
data class AgentSessionStopOutcome(
    val delivery: String = "",
    val turnState: String = "",
    val endStatus: String = "",
) {
    val isRefused: Boolean get() = delivery != DELIVERED && delivery != REPLAYED

    val message: String
        get() = when {
            delivery == DELIVERED -> "이 턴에 전했어요. 실제로 멈추는지는 그 턴이 정해요."
            delivery == REPLAYED -> "같은 말을 이미 이 턴에 전했어요. 실제로 멈추는지는 그 턴이 정해요."
            turnState == "done" -> "이 턴은 이미 끝나서 전하지 않았어요."
            turnState == "unknown_run" -> "세션 환경이 새로 떠서 이 턴을 찾을 수 없어요. 전하지 않았어요."
            else -> "이 턴이 지금 실행 중이 아니어서 전하지 않았어요."
        }

    companion object {
        const val DELIVERED = "delivered"
        const val REPLAYED = "replayed"
        const val REFUSED = "refused"

        internal fun refusalIn(body: String): AgentSessionStopOutcome? = try {
            ApiClient.json.decodeFromString(serializer(), body).takeIf { it.delivery == REFUSED }
        } catch (_: SerializationException) {
            null
        }
    }
}

object AgentSessionStopText {
    const val MAX_LENGTH = 4_000

    fun canSend(text: String): Boolean = text.isNotBlank() && text.trim().length <= MAX_LENGTH
}

@Serializable
internal data class AgentSessionStopPayload(val ticket: String, val seq: Int, val text: String)

suspend fun ApiClient.refreshAgentSessionPlugins(id: String): AgentSessionPluginRefresh =
    post(
        "/api/sessions/$id/refresh-plugins",
        AgentSessionEmptyPayload(),
        AgentSessionEmptyPayload.serializer(),
        AgentSessionPluginRefresh.serializer(),
    )

/** Conveys [text] to [turn] alone. A refusal is an outcome about that turn, so it is returned rather than thrown. */
suspend fun ApiClient.stopAgentSessionTurn(id: String, turn: AgentSessionRunningTurn, text: String): AgentSessionStopOutcome =
    try {
        post(
            "/api/sessions/$id/stop",
            AgentSessionStopPayload(ticket = turn.ticket, seq = turn.seq, text = text),
            AgentSessionStopPayload.serializer(),
            AgentSessionStopOutcome.serializer(),
        )
    } catch (e: ApiException.BadStatus) {
        AgentSessionStopOutcome.refusalIn(e.body) ?: throw e
    }
