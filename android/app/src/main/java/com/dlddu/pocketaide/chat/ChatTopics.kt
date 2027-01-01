package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import java.net.URLEncoder
import java.util.UUID
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// PRD-AI채팅 AC17~AC20: topics line up what to talk about next over the one
// conversation. They share its AI context; only what a message belongs to, and
// what is shown, is kept apart.

/** Where the topics stand, as every conversation read carries it. A moved [rev] means re-read the list. */
@Serializable
data class ChatTopicStatus(
    @SerialName("active_id") val activeId: Long = 0,
    @SerialName("active_title") val activeTitle: String = "",
    val waiting: Int = 0,
    val held: Int = 0,
    val rev: Long = 0,
)

@Serializable
data class ChatTopicSummary(
    val agreed: String = "",
    val result: String = "",
    val open: String = "",
    val next: String = "",
    /** The topic went on after this was written. */
    val stale: Boolean = false,
)

@Serializable
data class ChatTopicInvestigation(
    val state: String = "",
    val question: String = "",
    val result: String = "",
    val at: Long = 0,
) {
    val isOngoing: Boolean get() = state == "queued" || state == "running"
}

@Serializable
data class ChatTopicTask(
    @SerialName("task_id") val taskId: String,
    val title: String = "",
    val source: String = "",
)

@Serializable
data class ChatTopicNote(
    val id: Long,
    val content: String = "",
    val delivered: Boolean = false,
    @SerialName("created_at") val createdAt: Long = 0,
    val attachments: List<SentAttachment> = emptyList(),
)

@Serializable
data class ChatTopic(
    val id: Long,
    val title: String = "",
    @SerialName("title_source") val titleSource: String = "",
    val state: String = WAITING,
    val position: Long = 0,
    val summary: ChatTopicSummary? = null,
    val proposal: String = "",
    val investigation: ChatTopicInvestigation? = null,
    val tasks: List<ChatTopicTask> = emptyList(),
    @SerialName("note_count") val noteCount: Int = 0,
    @SerialName("pending_notes") val pendingNotes: Int = 0,
    @SerialName("last_message_id") val lastMessageId: Long = 0,
    @SerialName("created_at") val createdAt: Long = 0,
    @SerialName("updated_at") val updatedAt: Long = 0,
    val notes: List<ChatTopicNote> = emptyList(),
) {
    val isActive: Boolean get() = state == ACTIVE
    val isDone: Boolean get() = state == DONE

    /** How many of the linked tasks are among [reviews], the ones waiting for the person's review. */
    fun reviewsWaiting(reviews: Set<String>): Int = tasks.count { it.taskId in reviews }

    /** The AI thinks this one can be wrapped up. Only the person's tap does it. */
    val proposesWrapUp: Boolean get() = proposal == "wrap_up"

    val stateLabel: String
        get() = when (state) {
            ACTIVE -> "진행 중"
            HELD -> "보류"
            DONE -> "마무리"
            else -> "대기"
        }

    companion object {
        const val ACTIVE = "active"
        const val WAITING = "waiting"
        const val HELD = "held"
        const val DONE = "done"
    }
}

@Serializable
internal data class ChatTopicList(val topics: List<ChatTopic> = emptyList())

@Serializable
internal data class ChatTopicCreatePayload(
    val title: String,
    val note: String,
    @SerialName("attachment_ids") val attachmentIds: List<String>,
    val front: Boolean,
    val investigate: Boolean,
    @SerialName("client_key") val clientKey: String,
)

@Serializable
internal data class ChatTopicPatchPayload(
    val title: String? = null,
    val state: String? = null,
    @SerialName("dismiss_proposal") val dismissProposal: Boolean? = null,
)

@Serializable
internal data class ChatTopicNotePayload(
    val content: String,
    @SerialName("attachment_ids") val attachmentIds: List<String>,
    @SerialName("client_key") val clientKey: String,
)

@Serializable
internal data class ChatTopicActivatePayload(
    @SerialName("expected_active_id") val expectedActiveId: Long,
    val resolution: String? = null,
)

@Serializable
internal data class ChatTopicInvestigatePayload(val question: String? = null)

@Serializable
internal data class ChatTopicTaskPayload(@SerialName("from_topic_id") val fromTopicId: Long? = null)

@Serializable
internal data class ChatTopicOrderPayload(val ids: List<Long>)

/** Why a topic action did not happen. Each refusal has its own code because each is a different thing to do next. */
enum class ChatTopicError(val message: String) {
    EMPTY("제목이나 내용, 첨부 중 하나는 있어야 해요."),
    KEY_REUSED("저장하던 내용이 바뀌어 저장하지 않았어요. 다시 저장해 주세요."),
    TOO_LARGE("내용이 너무 길어요. 16 KB 이하로 줄여 주세요."),
    TOO_MANY_FILES("첨부가 너무 많아요. 개수나 용량을 줄여 주세요."),
    ATTACHMENT_GONE("보관 기한이 지난 첨부가 있어 저장하지 않았어요. 표시된 첨부를 빼거나 다시 골라 주세요. 글과 다른 첨부는 그대로예요."),
    ORDER_CHANGED("그 사이 대기 순서가 바뀌었어요. 새 순서를 불러왔으니 다시 옮겨 주세요."),
    NOT_FOUND("이 주제를 찾지 못했어요."),
    STATE_CHANGED("그 사이 주제 상태가 바뀌었어요. 지금 상태를 다시 불러왔어요."),
    ACTIVE_CHANGED("그 사이 진행 중인 주제가 바뀌었어요. 확인하고 다시 골라 주세요."),
    INVESTIGATING("이미 사전 조사를 하고 있어요."),
    TASK_NOT_FOUND("이 작업을 찾지 못했어요."),
    TASK_MOVED("그 사이 이 작업의 연결이 바뀌었어요. 지금 연결을 다시 불러왔어요."),
    TASKS_UNAVAILABLE("지금은 작업 목록을 읽지 못해 연결할 수 없어요."),
    UNREACHABLE("서버에 연결하지 못했어요. 쓴 내용은 그대로 두었으니 다시 시도해 주세요."),
    FAILED("요청을 처리하지 못했어요."),
    ;

    /** The screen's idea of the topics is stale, so it reads them again. */
    val rereadsTopics: Boolean
        get() = this == ORDER_CHANGED || this == NOT_FOUND || this == STATE_CHANGED ||
            this == ACTIVE_CHANGED || this == INVESTIGATING || this == TASK_MOVED

    /** Whether the request may still have been carried out, so a retry has to be the same request. */
    val isUncertain: Boolean get() = this == UNREACHABLE || this == FAILED

    companion object {
        private val CODES = mapOf(
            "topic_empty" to EMPTY,
            "client_key_reused" to KEY_REUSED,
            "topic_order_changed" to ORDER_CHANGED,
            "topic_not_found" to NOT_FOUND,
            "topic_state" to STATE_CHANGED,
            "topic_active_changed" to ACTIVE_CHANGED,
            "topic_resolution_required" to ACTIVE_CHANGED,
            "topic_investigation_active" to INVESTIGATING,
            "attachments_gone" to ATTACHMENT_GONE,
            "task_not_found" to TASK_NOT_FOUND,
            "topic_task_moved" to TASK_MOVED,
            "tasks_unavailable" to TASKS_UNAVAILABLE,
        )

        fun from(e: Exception): ChatTopicError = when (e) {
            is ApiException.BadStatus -> CODES.entries.firstOrNull { e.hasCode(it.key) }?.value ?: when (e.status) {
                413 -> TOO_LARGE
                422 -> TOO_MANY_FILES
                404 -> ATTACHMENT_GONE
                502, 503, 504 -> UNREACHABLE
                else -> FAILED
            }
            is ApiException.Transport -> UNREACHABLE
            else -> FAILED
        }
    }
}

private const val TOPICS = "/api/chat/topics"

suspend fun ApiClient.chatTopics(query: String = ""): List<ChatTopic> =
    get(
        if (query.isBlank()) TOPICS else "$TOPICS?q=" + URLEncoder.encode(query.trim(), "UTF-8"),
        ChatTopicList.serializer(),
    ).topics

suspend fun ApiClient.chatTopic(id: Long): ChatTopic = get("$TOPICS/$id", ChatTopic.serializer())

suspend fun ApiClient.createChatTopic(
    title: String,
    note: String,
    attachmentIds: List<String>,
    front: Boolean,
    investigate: Boolean,
    clientKey: String,
): ChatTopic = post(
    TOPICS,
    ChatTopicCreatePayload(title, note, attachmentIds, front, investigate, clientKey),
    ChatTopicCreatePayload.serializer(),
    ChatTopic.serializer(),
)

private suspend fun ApiClient.patchChatTopic(id: Long, change: ChatTopicPatchPayload): ChatTopic =
    patch("$TOPICS/$id", change, ChatTopicPatchPayload.serializer(), ChatTopic.serializer())

suspend fun ApiClient.renameChatTopic(id: Long, title: String): ChatTopic =
    patchChatTopic(id, ChatTopicPatchPayload(title = title))

suspend fun ApiClient.setChatTopicState(id: Long, state: String): ChatTopic =
    patchChatTopic(id, ChatTopicPatchPayload(state = state))

suspend fun ApiClient.dismissChatTopicProposal(id: Long): ChatTopic =
    patchChatTopic(id, ChatTopicPatchPayload(dismissProposal = true))

/**
 * Makes [id] the active topic. [expectedActiveId] is the one the person was
 * shown, and [resolution] what they chose to do with it, so a choice made about
 * one topic is never applied to another that took its place.
 */
suspend fun ApiClient.activateChatTopic(id: Long, expectedActiveId: Long, resolution: String?): ChatTopic =
    post(
        "$TOPICS/$id/activate",
        ChatTopicActivatePayload(expectedActiveId, resolution),
        ChatTopicActivatePayload.serializer(),
        ChatTopic.serializer(),
    )

suspend fun ApiClient.addChatTopicNote(
    id: Long,
    content: String,
    attachmentIds: List<String>,
    clientKey: String,
): ChatTopic = post(
    "$TOPICS/$id/notes",
    ChatTopicNotePayload(content, attachmentIds, clientKey),
    ChatTopicNotePayload.serializer(),
    ChatTopic.serializer(),
)

suspend fun ApiClient.investigateChatTopic(id: Long, question: String = ""): ChatTopic =
    post(
        "$TOPICS/$id/investigate",
        ChatTopicInvestigatePayload(question.trim().ifEmpty { null }),
        ChatTopicInvestigatePayload.serializer(),
        ChatTopic.serializer(),
    )

suspend fun ApiClient.orderChatTopics(ids: List<Long>) {
    put(
        "$TOPICS/order",
        ChatTopicOrderPayload(ids),
        ChatTopicOrderPayload.serializer(),
        com.dlddu.pocketaide.api.EmptyResponse.serializer(),
    )
}

/** Links a task, or with [fromTopicId] takes the link over from that topic in one step. */
suspend fun ApiClient.linkChatTopicTask(id: Long, taskId: String, fromTopicId: Long? = null): ChatTopic =
    put(
        "$TOPICS/$id/tasks/${segment(taskId)}",
        ChatTopicTaskPayload(fromTopicId),
        ChatTopicTaskPayload.serializer(),
        ChatTopic.serializer(),
    )

suspend fun ApiClient.unlinkChatTopicTask(id: Long, taskId: String) {
    delete("$TOPICS/$id/tasks/${segment(taskId)}")
}

private fun segment(value: String): String = URLEncoder.encode(value, "UTF-8").replace("+", "%20")

/** The topic's own messages, newest page first asked for with [beforeId] 0. */
suspend fun ApiClient.chatTopicMessages(id: Long, beforeId: Long, limit: Int): ChatMessagePage =
    get(
        "$TOPICS/$id/messages?limit=$limit" + if (beforeId > 0) "&before=$beforeId" else "",
        ChatMessagePage.serializer(),
    )

internal fun newChatClientKey(): String = "app-" + UUID.randomUUID().toString().replace("-", "")
