package com.dlddu.pocketaide.debug

import com.dlddu.pocketaide.api.ApiClient
import kotlinx.serialization.Serializable

// The app's half of a debug session. An agent cannot look at this phone, so
// when it needs to know what the app is actually running against it leaves a
// session on the backend; the app finds it on its own poll, turns debugging
// mode on, writes what it sees into that session, and the agent reads the
// answer by the id it was given.
//
// Nothing here is a channel out of the phone. The app does not choose what may
// be written: every observation names an item from a list the backend owns, and
// an item the backend does not know — or one outside the aspects the agent
// asked for — is refused rather than stored. There is no free-text field.

/** One thing the app saw. Mirrors backend debugsession.Observation. */
@Serializable
data class DebugObservation(
    val at: Long,
    val item: String,
    val value: String,
)

/** A debug session as the app reads it. Mirrors backend debugsession.Session. */
@Serializable
data class DebugSessionView(
    val id: String,
    val status: String = "",
    val requester: String = "",
    val aspects: List<String> = emptyList(),
)

@Serializable
internal data class ActiveDebugSessionBody(val session: DebugSessionView? = null)

/** Activating says only that it happened, so the body carries nothing. */
@Serializable
internal class DebugActivateBody

@Serializable
internal data class DebugObservationsPayload(val observations: List<DebugObservation>)

@Serializable
internal data class DebugObservationsReceipt(
    val kept: Int = 0,
    val dropped: Int = 0,
    val status: String = "",
)

/** The aspects an agent can ask for, as the app's probes know them. */
object DebugAspect {
    const val APP_BUILD = "app_build"
    const val DEVICE = "device"
    const val DISPLAY = "display"
    const val CONNECTIVITY = "connectivity"
    const val PERMISSIONS = "permissions"
    const val CHAT_STATE = "chat_state"
}

/** The statuses the backend reports, as the app branches on them. */
object DebugSessionStatus {
    const val PENDING = "pending"
    const val ACTIVE = "active"
    const val EXPIRED = "expired"
}

/** Whether the app should be collecting for [this] at all. */
fun DebugSessionView.isLive(): Boolean =
    status == DebugSessionStatus.PENDING || status == DebugSessionStatus.ACTIVE

/** Asks whether there is a session to be in debugging mode for. */
suspend fun ApiClient.activeDebugSession(): DebugSessionView? =
    get("/api/debug-sessions/active", ActiveDebugSessionBody.serializer()).session

/** Says debugging mode is on, so the agent can see it started. */
internal suspend fun ApiClient.activateDebugSession(id: String): DebugSessionView =
    post(
        "/api/debug-sessions/$id/activate",
        DebugActivateBody(),
        DebugActivateBody.serializer(),
        DebugSessionView.serializer(),
    )

/** Writes what the app saw into the session the agent opened. */
internal suspend fun ApiClient.postDebugObservations(
    id: String,
    observations: List<DebugObservation>,
): DebugObservationsReceipt =
    post(
        "/api/debug-sessions/$id/observations",
        DebugObservationsPayload(observations),
        DebugObservationsPayload.serializer(),
        DebugObservationsReceipt.serializer(),
    )
