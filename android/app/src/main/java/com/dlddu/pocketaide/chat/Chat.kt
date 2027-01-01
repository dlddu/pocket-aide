package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.api.Conditional
import com.dlddu.pocketaide.api.isAuthPoolExhausted
import java.net.URLEncoder
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// PRD-1: the chat tab is one long conversation with the user's codex session
// on session-platform. The backend answers a send at once (202) and the reply
// arrives through GET /api/chat, so the screen polls while one is pending.

@Serializable
data class ChatConversation(
    val id: Long,
    val title: String = "",
    @SerialName("created_at") val createdAt: Long = 0,
    @SerialName("updated_at") val updatedAt: Long = 0,
    /**
     * The codex session answering this conversation, empty until the first
     * message opens one. The screen names it when it archives (PRD-1 AC15),
     * so the archive cannot land on a session that took over since.
     */
    @SerialName("session_id") val sessionId: String = "",
)

/**
 * One file a sent message carried, as the history remembers it.
 *
 * Not the same thing as [ChatAttachment], which is a file on the composer
 * waiting to be sent and can still be removed. This one is a record: the send
 * already happened, the transfer copy is gone or going, and what is left says
 * *which* file it was. There is no id because there is nothing left to name —
 * the bytes are deleted twenty-four hours after the upload.
 */
@Serializable
data class SentAttachment(
    val filename: String = "",
    val kind: String = "",
    val bytes: Long = 0,
    val sha256: String = "",
)

@Serializable
data class ChatMessage(
    val id: Long,
    val role: String,
    val content: String,
    @SerialName("created_at") val createdAt: Long = 0,
    /**
     * What this message carried, empty for the messages that carried nothing —
     * which is every message an older backend returns, since the field is
     * absent there rather than empty.
     */
    val attachments: List<SentAttachment> = emptyList(),
    /** The topic this message belonged to when it was sent; 0 is the general conversation. */
    @SerialName("topic_id") val topicId: Long = 0,
    /** [KIND_INVESTIGATION] for a background look-up, empty for the conversation itself. */
    @SerialName("topic_kind") val topicKind: String = "",
) {
    val isInvestigation: Boolean get() = topicKind == KIND_INVESTIGATION
    val isMine: Boolean get() = role == ROLE_USER

    companion object {
        const val ROLE_USER = "user"
        const val KIND_INVESTIGATION = "investigation"
    }
}

@Serializable
data class ChatPending(
    val content: String = "",
    @SerialName("started_at") val startedAt: Long = 0,
    @SerialName("topic_id") val topicId: Long = 0,
)

@Serializable
data class ChatQueued(
    val id: String = "",
    val content: String = "",
    @SerialName("queued_at") val queuedAt: Long = 0,
    @SerialName("topic_id") val topicId: Long = 0,
    /** Empty while it simply waits; otherwise one of the two below. */
    val state: String = "",
) {
    /** It was handed over and nobody can say yet whether it was taken. */
    val isUnconfirmed: Boolean get() = state == UNCONFIRMED

    /** It was turned down too often to be tried again on its own. */
    val isRefused: Boolean get() = state == REFUSED

    companion object {
        const val UNCONFIRMED = "unconfirmed"
        const val REFUSED = "refused"
    }
}

/**
 * The conversation as the server answers it — one page of it, never all of it.
 *
 * [hasMore] and [prevCursor] belong to the newest page only: they say that the
 * conversation goes on before this page and what to ask for it by. An
 * incremental read (`?after=`) leaves them out, because what came after the
 * last read says nothing about the far past — so they are read on a first page
 * and ignored on a merge.
 */
@Serializable
data class ChatView(
    val conversation: ChatConversation,
    val messages: List<ChatMessage> = emptyList(),
    val pending: ChatPending? = null,
    val queued: ChatQueued? = null,
    @SerialName("has_more") val hasMore: Boolean = false,
    @SerialName("prev_cursor") val prevCursor: Long = 0,
    /** Null from a server that has no topics, which is what hides them. */
    val topics: ChatTopicStatus? = null,
)

/** One page of the conversation's past, oldest first. */
@Serializable
data class ChatMessagePage(
    val messages: List<ChatMessage> = emptyList(),
    @SerialName("has_more") val hasMore: Boolean = false,
    @SerialName("prev_cursor") val prevCursor: Long = 0,
    @SerialName("has_newer") val hasNewer: Boolean = false,
)

/**
 * The message being written but not sent, and the conversation it was written
 * in.
 *
 * It is held beside the conversation rather than by the screen so that leaving
 * the chat tab — which takes the screen out of composition entirely, there
 * being no saved-state holder around the tab switch — does not take the words
 * with it. What survives a restart is the copy [ChatTopicBook] keeps per topic.
 *
 * [conversationId] is what keeps two conversations' drafts apart. Null is a
 * draft written before any conversation was known, which the first one read
 * adopts; any *other* conversation arriving means these words were written
 * somewhere else, and they are dropped rather than shown under it.
 */
data class ChatDraft(val conversationId: Long? = null, val text: String = "") {
    fun belongingTo(conversationId: Long): ChatDraft = when (this.conversationId) {
        conversationId -> this
        null -> copy(conversationId = conversationId)
        else -> ChatDraft(conversationId = conversationId)
    }
}

/** A send either went out at once or, with a reply already in progress, is
 * held to go right after (PRD-1 AC1, 2026-11-09 개정). */
sealed class ChatSendOutcome {
    data class Sent(val message: ChatMessage) : ChatSendOutcome()
    data class Queued(val queued: ChatQueued) : ChatSendOutcome()

    /** Handed over, but whether it was taken is not known. Only the same key may ask again. */
    data object Unconfirmed : ChatSendOutcome()

    /** This key's message was cancelled before it went out. */
    data object Canceled : ChatSendOutcome()
}

@Serializable
data class ChatPluginRefresh(
    val state: String = "",
    val revision: String? = null,
    val added: List<String> = emptyList(),
    val updated: List<String> = emptyList(),
    val removed: List<String> = emptyList(),
) {
    val changedCount: Int get() = added.size + updated.size + removed.size
}

/**
 * What became of the session, as the server read it back from the platform
 * (PRD-1 AC15). [archived] is false when the platform took the request without
 * the record reading archived yet — the request was accepted, and saying the
 * environment is already handed back would be more than we know.
 */
@Serializable
data class ChatArchiveResult(
    @SerialName("session_id") val sessionId: String = "",
    val state: String = "",
    val archived: Boolean = false,
    val checkpoint: ChatArchiveCheckpoint? = null,
)

@Serializable
data class ChatArchiveCheckpoint(
    val createdAt: String = "",
    val sizeBytes: Long? = null,
)

@Serializable
internal data class ChatArchivePayload(@SerialName("session_id") val sessionId: String)

@Serializable
internal data class ChatSendPayload(
    val content: String,
    @SerialName("attachment_ids") val attachmentIds: List<String>? = null,
    @SerialName("topic_id") val topicId: Long? = null,
    @SerialName("client_key") val clientKey: String? = null,
)

@Serializable
internal data class ChatSendReceipt(val state: String = "")

@Serializable
internal data class ChatSendResponse(
    val message: ChatMessage? = null,
    val queued: ChatQueued? = null,
    val send: ChatSendReceipt? = null,
)

@Serializable
internal class ChatEmptyPayload

enum class ChatError(val message: String) {
    BUSY("이전 답이 끝난 뒤에 다시 해 주세요."),
    NO_CONVERSATION("먼저 메시지를 한 번 보내 주세요."),
    TOO_LARGE("메시지가 너무 깁니다."),
    UNREACHABLE("세션 플랫폼에 연결하지 못했어요. 잠시 뒤 다시 시도해 주세요."),
    SLOTS_BUSY("로그인 슬롯이 모두 사용 중이에요. 다른 세션이 끝난 뒤 다시 시도해 주세요."),
    FAILED("요청을 처리하지 못했어요."),
    TOPIC_NOT_ACTIVE("이 주제는 지금 진행 중이 아니에요. 쓴 내용은 그대로 두었어요."),
    TOPIC_GONE("이 주제를 찾지 못했어요. 쓴 내용은 그대로 두었어요."),
    QUEUE_FULL("이미 기다리는 메시지가 있어요. 그 메시지가 나간 뒤에 다시 보내 주세요."),
    KEY_REUSED("보낸 내용이 바뀌어 보내지 않았어요. 다시 보내 주세요."),
    UNCONFIRMED("메시지가 접수됐는지 확인하지 못했어요. 그대로 다시 보내면 같은 메시지로 확인하고 두 번 보내지 않아요."),
    ATTACHMENT_GONE("보관 기한이 지난 첨부가 있어 보내지 않았어요. 표시된 첨부를 빼거나 다시 골라 주세요. 글과 다른 첨부는 그대로예요."),
    CANCELED("취소한 메시지라 보내지 않았어요. 보내려면 다시 눌러 주세요."),
    ;

    companion object {
        fun from(e: Exception, refreshing: Boolean = false): ChatError = when (e) {
            is ApiException.BadStatus -> if (e.hasCode("topic_not_active")) {
                TOPIC_NOT_ACTIVE
            } else if (e.hasCode("topic_not_found")) {
                TOPIC_GONE
            } else if (e.hasCode("queue_full")) {
                QUEUE_FULL
            } else if (e.hasCode("client_key_reused")) {
                KEY_REUSED
            } else if (e.hasCode("attachments_gone")) {
                ATTACHMENT_GONE
            } else when (e.status) {
                409 -> if (refreshing && e.body.contains("send a message first")) NO_CONVERSATION else BUSY
                413 -> TOO_LARGE
                503 -> if (e.isAuthPoolExhausted()) SLOTS_BUSY else UNREACHABLE
                502, 504 -> UNREACHABLE
                else -> FAILED
            }
            is ApiException.Transport -> UNREACHABLE
            else -> FAILED
        }
    }
}

/**
 * Why an archive did not happen (PRD-1 AC15). The server gives each refusal
 * its own code because each is a different thing to say — and [DISABLED] is
 * not a failure at all: the session stays up and nothing is lost.
 */
enum class ChatArchiveError(val message: String) {
    NO_SESSION("아직 이 대화를 맡은 세션이 없어요. 먼저 메시지를 한 번 보내 주세요."),
    SESSION_CHANGED("그 사이 다른 세션이 이 대화를 맡았어요. 지금 담당 세션을 다시 읽었으니 확인하고 다시 해 주세요."),
    QUEUED("보낼 메시지가 기다리고 있어요. 그 메시지가 나간 뒤에 다시 해 주세요."),
    BUSY("답을 쓰는 중이에요. 답이 끝난 뒤에 다시 해 주세요."),
    GONE("이 대화를 맡았던 세션은 이미 사라졌어요. 대화 기록은 그대로이고, 다음 메시지가 새 세션을 열어요."),
    DISABLED("이 환경에서는 아카이브가 꺼져 있어요. 세션은 그대로 유지되고 데이터는 사라지지 않아요."),
    SLOTS_BUSY("로그인 슬롯이 모두 사용 중이에요. 다른 세션이 끝난 뒤 다시 시도해 주세요."),
    UNREACHABLE("세션 플랫폼에 연결하지 못했어요. 잠시 뒤 다시 시도해 주세요."),
    FAILED("아카이브하지 못했어요."),
    ;

    /** The refusal that means the screen's idea of the session is stale, so it reads the conversation again. */
    val rereadsConversation: Boolean get() = this == SESSION_CHANGED || this == GONE

    companion object {
        fun from(e: Exception): ChatArchiveError = when (e) {
            is ApiException.BadStatus -> when {
                // Read by code, not by status: two of these share 409 and two
                // share 503, and the app says something different for each.
                e.hasCode("chat_archive_no_session") -> NO_SESSION
                e.hasCode("chat_archive_session_changed") -> SESSION_CHANGED
                e.hasCode("chat_archive_queued") -> QUEUED
                e.hasCode("chat_archive_busy") -> BUSY
                e.hasCode("chat_archive_session_gone") -> GONE
                e.hasCode("chat_archive_disabled") -> DISABLED
                e.isAuthPoolExhausted() -> SLOTS_BUSY
                e.status == 502 || e.status == 503 || e.status == 504 -> UNREACHABLE
                else -> FAILED
            }
            is ApiException.Transport -> UNREACHABLE
            else -> FAILED
        }
    }
}

internal fun ApiException.BadStatus.hasCode(code: String): Boolean = body.contains("\"$code\"")

const val CHAT_MAX_MESSAGE_BYTES = 16 * 1024

private val CHAT_URL = Regex("""https?://[^\s<>"'`]+""")
private const val CHAT_URL_TRAILING = ".,;:!?'\""
private val CHAT_URL_CLOSERS = mapOf(')' to '(', ']' to '[', '}' to '{')

/**
 * Where the web addresses in a message are, so the screen can make them
 * tappable — the ChatGPT sign-in a codex session asks for arrives as one.
 * Punctuation that ends a sentence is not part of the address, and neither is
 * a closing bracket the address never opened — so `(https://x.io/a)를` and
 * `[PR](https://x.io/pull/1)을` stop before the `)`, while
 * `https://x.io/wiki/A_(b)` keeps its own pair.
 */
fun chatLinkRanges(text: String): List<IntRange> =
    CHAT_URL.findAll(text).map { match -> match.range.first..chatLinkEnd(text, match.range) }
        .filter { it.last - it.first + 1 > "https://".length }.toList()

private fun chatLinkEnd(text: String, match: IntRange): Int {
    val open = mutableMapOf<Char, Int>()
    var end = match.last
    for (i in match) {
        val c = text[i]
        val opener = CHAT_URL_CLOSERS[c]
        if (c in CHAT_URL_CLOSERS.values) {
            open[c] = (open[c] ?: 0) + 1
        } else if (opener != null) {
            val depth = open[opener] ?: 0
            if (depth == 0) {
                end = i - 1
                break
            }
            open[opener] = depth - 1
        }
    }
    while (end > match.first && text[end] in CHAT_URL_TRAILING) end--
    return end
}

/**
 * The newest [limit] messages of the conversation, with what is in progress on
 * it. This is what opening the screen reads — one page, not the conversation,
 * which on a long one was megabytes (PRD-AI채팅.AC1, 2026-11-28 개정).
 */
suspend fun ApiClient.chatLatest(limit: Int): ChatView =
    get("/api/chat?limit=$limit", ChatView.serializer())

/** Only the messages after [afterId], or [Conditional.NotModified] when nothing changed since [etag]. */
suspend fun ApiClient.chatAfter(afterId: Long, etag: String?): Conditional<ChatView> =
    getConditional("/api/chat?after=$afterId", ChatView.serializer(), etag)

/**
 * The page of the conversation right before [beforeId], oldest first — what
 * «이전 대화 더 보기» reads.
 *
 * Its own route, so a page of the past carries no reply in progress and no
 * waiting message: prepending history must not touch what the screen is
 * showing of either.
 */
suspend fun ApiClient.chatMessagesBefore(beforeId: Long, limit: Int): ChatMessagePage =
    get("/api/chat/messages?before=$beforeId&limit=$limit", ChatMessagePage.serializer())

/** The page with [messageId] in it, or the one right after it; in topic [topicId], 0 for the whole conversation. */
suspend fun ApiClient.chatMessagesAt(topicId: Long, messageId: Long, after: Boolean, limit: Int): ChatMessagePage {
    val of = if (topicId == 0L) "/api/chat/messages" else "/api/chat/topics/$topicId/messages"
    return get("$of?${if (after) "after" else "around"}=$messageId&limit=$limit", ChatMessagePage.serializer())
}

/** These messages and [newer] together, each id once, oldest first. */
fun List<ChatMessage>.merging(newer: List<ChatMessage>): List<ChatMessage> =
    (this + newer).associateBy { it.id }.values.sortedBy { it.id }

/** Always safe to call whether or not a reply is in progress: the server
 * sends at once when it can, and otherwise holds the message to send right
 * after (PRD-1 AC1, 2026-11-09 개정). */
suspend fun ApiClient.sendChatMessage(
    content: String,
    attachmentIds: List<String> = emptyList(),
    topicId: Long = 0,
    clientKey: String? = null,
): ChatSendOutcome {
    val response = post(
        "/api/chat/messages",
        ChatSendPayload(content, attachmentIds.takeIf { it.isNotEmpty() }, topicId.takeIf { it != 0L }, clientKey),
        ChatSendPayload.serializer(),
        ChatSendResponse.serializer(),
    )
    response.message?.let { return ChatSendOutcome.Sent(it) }
    response.queued?.let { return ChatSendOutcome.Queued(it) }
    when (response.send?.state) {
        "canceled" -> return ChatSendOutcome.Canceled
        "unconfirmed", "refused" -> return ChatSendOutcome.Unconfirmed
    }
    error("chat send answered with neither a message nor a queued one")
}

/** Drops the message held for after the reply in progress, if it has not
 * already been sent. */
suspend fun ApiClient.cancelQueuedChatMessage(id: String) {
    delete("/api/chat/queue?id=" + URLEncoder.encode(id, "UTF-8"))
}

/**
 * Hands back the environment of [sessionId] — the session the person was
 * shown and confirmed (PRD-1 AC15). The server refuses if that is no longer
 * the session answering this conversation, so a confirmation the screen drew
 * before a handover cannot archive the one that took over.
 */
suspend fun ApiClient.archiveChatSession(sessionId: String): ChatArchiveResult =
    post(
        "/api/chat/archive",
        ChatArchivePayload(sessionId),
        ChatArchivePayload.serializer(),
        ChatArchiveResult.serializer(),
    )

suspend fun ApiClient.refreshChatPlugins(): ChatPluginRefresh =
    post(
        "/api/chat/refresh-plugins",
        ChatEmptyPayload(),
        ChatEmptyPayload.serializer(),
        ChatPluginRefresh.serializer(),
    )

/**
 * One photo the composer is holding for the next message.
 *
 * The bytes live on the server once this exists; the app keeps only what a chip
 * needs to show — a name, a format and a size — plus the id a send names and the
 * hash, which is what makes "the photo that arrived is the photo I picked"
 * checkable without reading the file back.
 */
@Serializable
data class ChatAttachment(
    val id: String,
    val filename: String,
    val kind: String,
    val bytes: Long,
    @SerialName("sha256") val sha256: String,
    @SerialName("created_at") val createdAt: Long = 0,
    /** The server no longer has it, so it has to be picked again. Only this device writes it. */
    val gone: Boolean = false,
)

@Serializable
private data class GoneAttachments(@SerialName("attachment_ids") val ids: List<String> = emptyList())

private val goneJson = Json { ignoreUnknownKeys = true }

/** The files a refused request named that the server no longer has. Nothing of that request was taken. */
internal fun goneAttachments(e: Exception): Set<String> {
    if (e !is ApiException.BadStatus || !e.hasCode("attachments_gone")) return emptySet()
    return runCatching { goneJson.decodeFromString(GoneAttachments.serializer(), e.body).ids.toSet() }.getOrDefault(emptySet())
}

internal fun List<ChatAttachment>.marking(gone: Set<String>): List<ChatAttachment> =
    map { if (it.id in gone) it.copy(gone = true) else it }

@Serializable
internal data class ChatAttachmentResponse(val attachment: ChatAttachment)

/** Why one photo could not be attached, in the words the composer shows. */
enum class ChatAttachmentError(val message: String) {
    UNSUPPORTED("보낼 수 없는 형식이에요. 사진(JPEG·PNG)과 문서(PDF·텍스트)만 보낼 수 있어요."),
    TOO_LARGE("파일이 너무 커요. 10 MiB 이하만 보낼 수 있어요."),
    TOO_MANY("한 메시지에 넣을 수 있는 첨부 수를 넘었어요."),
    TOO_LARGE_TOGETHER("첨부 용량 합계가 너무 커요. 20 MiB 이하로 줄여 주세요."),
    UNREADABLE("파일을 읽지 못했어요."),
    CAMERA_DENIED("카메라 권한이 없어 촬영할 수 없어요. 설정에서 허용하면 촬영할 수 있어요."),
    NETWORK("첨부를 보내지 못했어요. 잠시 뒤 다시 시도해 주세요."),
    ;

    companion object {
        fun from(e: Exception): ChatAttachmentError = when ((e as? ApiException.BadStatus)?.status) {
            415 -> UNSUPPORTED
            413 -> TOO_LARGE
            422 -> TOO_LARGE_TOGETHER
            else -> NETWORK
        }
    }
}

/** Per-file and per-message ceilings, matching the backend and the platform. */
const val CHAT_MAX_ATTACHMENT_BYTES = 10L * 1024 * 1024
const val CHAT_MAX_MESSAGE_ATTACHMENT_BYTES = 20L * 1024 * 1024
const val CHAT_MAX_ATTACHMENTS_PER_MESSAGE = 20

/** Uploads one photo for the next message and returns what the server stored. */
suspend fun ApiClient.uploadChatAttachment(filename: String, bytes: ByteArray): ChatAttachment =
    postBytes(
        "/api/chat/attachments?filename=" + java.net.URLEncoder.encode(filename, "UTF-8"),
        bytes,
        ChatAttachmentResponse.serializer(),
    ).attachment

/** Removes a photo the person took off the message before sending it. */
suspend fun ApiClient.deleteChatAttachment(id: String) {
    delete("/api/chat/attachments/$id")
}
