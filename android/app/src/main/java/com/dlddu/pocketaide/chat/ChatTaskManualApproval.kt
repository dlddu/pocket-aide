package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import com.dlddu.pocketaide.approvals.ApprovalDecision
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// How much of a commit sha a one-line label carries. The full forty is what a
// request is filed against and what the card prints in its own field; this is
// only for a sentence that has to fit beside other words.
private const val SHORT_SHA = 7
private const val SHORT_ID = 8

/**
 * What one task's pull requests are waiting on from a person, and the one thing
 * the screen can do about it (PRD-AI채팅 AC10, 수동 승인 요청).
 *
 * A task sits in review because somebody has to decide something. Often that
 * decision is already made and what is left is mechanical: the pull request's
 * base branch requires a status no machine will ever write — in this repository
 * `review/manual-approval` (docs/review-policy.md) — and the person reading the
 * task is the person who can approve it. Until now that meant leaving the app,
 * finding the commit and writing the status by hand.
 *
 * The request button files a *request*, and only a request. It goes to the same
 * approval inbox an agent's `github_commit_status_request` goes to (PRD-12
 * AC18). A request waiting there can be decided here too, through the inbox's
 * own decision (AC20). Nothing here merges or steps around a branch rule.
 *
 * Everything the screen states about GitHub is read from GitHub: the current
 * head, what the base branch requires on it, and what is already on it. The app
 * infers none of it — which is why [readable] is a field rather than an empty
 * list, and why a context nobody requires simply is not here.
 */
@Serializable
data class ChatTaskManualApproval(
    @SerialName("task_id") val taskId: String = "",
    // The platform session this was read for. An answer naming another session
    // belongs to a conversation that has since moved.
    @SerialName("session_id") val sessionId: String = "",
    // The task's status as the backend read it, so the screen cannot read
    // "review" out of a value the panel would call unknown.
    val status: String = "",
    @SerialName("in_review") val inReview: Boolean = false,
    // One entry per pull request the task's records name, newest sighting
    // first. Several is the ordinary case for a task that produced a backend
    // change and an app change, and each carries its own commit.
    val targets: List<ChatManualApprovalTarget> = emptyList(),
    // The task's turns or its pull requests were read only in part, so this is
    // a prefix rather than all of them.
    val truncated: Boolean = false,
    // Whether GitHub could be asked at all. False with [error] is deliberately
    // not an empty [targets]: "nothing needs approving" and "this deployment
    // cannot tell" are different answers, and the second must not be drawn as
    // the first.
    val readable: Boolean = false,
    val error: String = "",
) {
    /** Whether the screen has anything to say about this task at all. */
    val hasAny: Boolean get() = targets.any { it.contexts.isNotEmpty() || it.error.isNotEmpty() }
}

/**
 * One pull request the task produced, as GitHub has it right now.
 *
 * [headSha] is the full forty characters. A screen that asked somebody to
 * approve `abc1234` would be asking them to approve whatever that prefix
 * resolves to later, and the approval is written to one commit.
 *
 * [error] is why this one pull request could not be read. The rest of the
 * screen still answers: one unreadable repository must not blank a task that
 * has something to say about its other pull requests.
 */
@Serializable
data class ChatManualApprovalTarget(
    val repo: String = "",
    val number: Int = 0,
    val url: String = "",
    val title: String = "",
    // GitHub's own state, with [merged] separate from it: a merged pull request
    // is closed, and a closed one that was never merged is a different thing to
    // tell somebody about.
    val state: String = "",
    val merged: Boolean = false,
    @SerialName("head_sha") val headSha: String = "",
    @SerialName("base_ref") val baseRef: String = "",
    // The newest turn that named this pull request, so a reader can see which
    // exchange produced it.
    @SerialName("turn_id") val turnId: Long = 0,
    // The human-approval statuses the base branch requires on this head. Empty
    // means the rules require none, which is the ordinary case for a repository
    // that gates nothing on a person.
    val contexts: List<ChatManualApprovalContext> = emptyList(),
    val error: String = "",
    @SerialName("error_code") val errorCode: String = "",
) {
    /** `owner/name#number`, which is what names a pull request without ambiguity. */
    val label: String get() = if (repo.isNotBlank() && number > 0) "$repo#$number" else repo

    /** The first few of the head, for a line that has to stay short. */
    val shortHead: String get() = headSha.take(SHORT_SHA)
}

/**
 * One required human approval on one head, and whether it can be asked for.
 *
 * [pending] is an undecided request for *this* head. [stale] are undecided
 * requests for the same context on an *earlier* commit of this pull request:
 * they are shown as the earlier commit's, because a push moved the head and an
 * approval of the commit named there would not satisfy this one.
 */
@Serializable
data class ChatManualApprovalContext(
    val context: String = "",
    // What the head already carries for this context, empty when nothing has
    // been written to it.
    val state: String = "",
    val satisfied: Boolean = false,
    // Whether pressing would file anything, with [reason] saying why it would
    // not — so a disabled button gives an account of itself rather than just
    // being grey.
    val requestable: Boolean = false,
    val reason: String = "",
    val pending: ChatManualApprovalPending? = null,
    val stale: List<ChatManualApprovalPending> = emptyList(),
    // Null when the backend did not say, which is not "none asked".
    val requests: List<ChatManualApprovalRequest>? = null,
)

/** One request in the owner's approval inbox about this head. */
@Serializable
data class ChatManualApprovalRequest(
    val id: String = "",
    val status: String = "",
    val sha: String = "",
    val state: String = "",
    val context: String = "",
    val requester: String = "",
    val reason: String = "",
    @SerialName("last_error") val lastError: String = "",
    @SerialName("created_at") val createdAt: Long = 0,
    @SerialName("processed_at") val processedAt: Long? = null,
    val decidable: Boolean = false,
    val blocked: String = "",
) {
    val shortId: String get() = id.take(SHORT_ID)
}

/** One request waiting on the owner, and the commit it is about. */
@Serializable
data class ChatManualApprovalPending(
    val id: String = "",
    val sha: String = "",
    val status: String = "",
    @SerialName("created_at") val createdAt: Long = 0,
) {
    val shortSha: String get() = sha.take(SHORT_SHA)
}

/** What the backend filed, as the request route answers it. */
@Serializable
data class ChatManualApprovalFiled(
    val request: ChatManualApprovalPending = ChatManualApprovalPending(),
    // A request that was already waiting for this very commit and context: a
    // second tap, a retry of one whose answer never arrived, or the same screen
    // reopened. It is a success — nothing was filed twice.
    val duplicate: Boolean = false,
    // The head the request was filed against, read again by the backend at that
    // moment rather than taken from the screen.
    @SerialName("head_sha") val headSha: String = "",
)

/**
 * Why a request could not be filed.
 *
 * [retryable] is the part a person acts on: a read that failed is worth pressing
 * again, and a commit that is already approved is not. Collapsing the two would
 * leave somebody retrying a refusal that will never change, or giving up on one
 * that would have worked.
 *
 * [headMoved] is its own case because the answer carries the new commit: the
 * screen re-reads and offers the button for *that* head, and the earlier
 * commit's request stays with the earlier commit.
 */
enum class ChatManualApprovalError(val message: String, val retryable: Boolean) {
    HEAD_MOVED("이 PR 의 head 가 바뀌었어요. 새 커밋을 확인한 뒤 다시 요청해요.", false),
    ALREADY_APPROVED("이 커밋에는 이미 승인이 붙어 있어요.", false),
    NOT_REQUIRED("이 PR 의 기준 브랜치가 요구하지 않는 승인이에요.", false),
    PINNED("이 저장소는 정해진 앱만 이 승인을 쓸 수 있어요.", false),
    CLOSED("이미 닫힌 PR 이에요.", false),
    NOT_IN_REVIEW("검토 중인 작업에서만 수동 승인을 요청할 수 있어요.", false),
    NOT_LINKED("이 작업 기록에 적힌 PR 이 아니에요.", false),
    TASK_GONE("이 작업이 목록에서 사라졌어요.", false),
    CONTEXT_NOT_ALLOWED("사람이 승인하는 context 가 아니에요.", false),
    UNAVAILABLE("이 서버는 GitHub 앱 자격이 없어 필수 승인을 확인할 수 없어요.", false),
    REFLECTING("이미 승인했고 GitHub 반영을 확인하고 있어요.", false),
    UNREADABLE("PR 의 현재 head 를 읽지 못했어요. 다시 시도해요.", true),
    UNREACHABLE("승인 요청을 접수하지 못했어요. 다시 시도해요.", true),
    ;

    companion object {
        fun from(e: Exception): ChatManualApprovalError = when (e) {
            is ApiException.BadStatus -> fromBody(e.status, e.body)
            else -> UNREACHABLE
        }

        /**
         * The backend answers a code rather than a sentence, so the words are
         * the app's own and there is one place to change them. An unknown code
         * at a known status is read as the retryable case: a refusal this
         * version does not know is not evidence that pressing again is futile.
         */
        private fun fromBody(status: Int, body: String): ChatManualApprovalError = when {
            body.contains("manual_approval_head_moved") -> HEAD_MOVED
            body.contains("manual_approval_already_approved") -> ALREADY_APPROVED
            body.contains("manual_approval_not_required") -> NOT_REQUIRED
            body.contains("manual_approval_pinned_integration") -> PINNED
            body.contains("manual_approval_closed") -> CLOSED
            body.contains("manual_approval_not_in_review") -> NOT_IN_REVIEW
            body.contains("manual_approval_pr_not_linked") -> NOT_LINKED
            body.contains("manual_approval_context_not_allowed") -> CONTEXT_NOT_ALLOWED
            body.contains("manual_approval_unavailable") -> UNAVAILABLE
            body.contains("manual_approval_reflecting") -> REFLECTING
            body.contains("manual_approval_unreadable") -> UNREADABLE
            body.contains("task_not_found") -> TASK_GONE
            status == 404 -> TASK_GONE
            else -> UNREACHABLE
        }
    }
}

/**
 * Why the screen could not read what a task's pull requests need. None of these
 * is "nothing needs approving" — that answer is an empty [ChatTaskManualApproval.targets]
 * on a readable answer, and the two must not be drawn the same way.
 */
enum class ChatManualApprovalReadError(val message: String) {
    NOT_FOUND("이 작업이 목록에서 사라졌어요."),
    UNAVAILABLE("채팅 세션이 깨어 있지 않아 필수 승인을 확인하지 못했어요."),
    UNSUPPORTED("이 대화의 세션은 작업 기록을 두지 않아요."),
    UNREACHABLE("필수 승인을 확인하지 못했어요. 다시 시도해요."),
    ;

    companion object {
        fun from(e: Exception): ChatManualApprovalReadError = when (e) {
            is ApiException.BadStatus -> when (e.status) {
                404 -> NOT_FOUND
                409 -> UNAVAILABLE
                501 -> UNSUPPORTED
                else -> UNREACHABLE
            }
            else -> UNREACHABLE
        }
    }
}

/**
 * What the screen says instead of the button, for each reason the backend gives.
 *
 * The codes cross the wire and the sentences live here, so one message has one
 * place to change. An unknown reason says the plain fact — that it cannot be
 * requested — rather than inventing an explanation this version does not have.
 */
fun chatManualApprovalReasonNote(reason: String): String = when (reason) {
    "satisfied" -> "이 커밋에는 이미 승인이 붙어 있어요."
    "pending" -> "이미 요청해 두었어요. 여기나 승인함에서 결정하면 반영돼요."
    "reflecting" -> "승인했고 GitHub 반영을 확인하고 있어요. 잠시 뒤 새로고침해요."
    "not_in_review" -> "검토 중인 작업에서만 요청할 수 있어요."
    "closed" -> "이미 닫힌 PR 이라 승인이 필요 없어요."
    "pinned_integration" -> "이 저장소는 정해진 앱만 이 승인을 쓸 수 있어요."
    else -> "지금은 요청할 수 없어요."
}

/**
 * What the screen says once a request is filed.
 *
 * It says *asked*, never *approved*: the row is waiting in the approval inbox
 * and only the owner's decision writes anything to GitHub. A second tap says so
 * too, so somebody who pressed twice learns that nothing was filed twice rather
 * than wondering whether it was.
 */
fun chatManualApprovalFiledNote(duplicate: Boolean): String =
    if (duplicate) {
        "이미 올려 둔 요청이에요 · 여기나 승인함에서 결정하면 반영돼요"
    } else {
        "승인 요청을 올렸어요 · 승인해야 이 커밋에 status 가 붙어요"
    }

/** What the button promises before it is pressed. */
fun chatManualApprovalHint(): String =
    "요청은 승인함에 올라가고, 승인·거절은 확인한 뒤에만 반영돼요. 머지와 작업 완료는 하지 않아요."

/** Where one request stands, telling an approval from its arrival on GitHub. */
fun chatManualApprovalRequestStatus(request: ChatManualApprovalRequest, headState: String): String =
    when (request.status) {
        "PENDING" -> "승인 대기 중"
        "REJECTED" -> "거절됨 · GitHub 에는 기록하지 않아요"
        "APPROVED" -> when (headState) {
            "success" -> "승인됨 · GitHub 에 반영됐어요"
            "" -> "승인됨 · GitHub 반영 확인 중"
            else -> "승인됨 · 지금 GitHub 상태는 $headState"
        }
        else -> "상태를 알 수 없어요"
    }

/** Why a waiting request has no buttons here. */
fun chatManualApprovalBlockedNote(blocked: String): String = when (blocked) {
    "satisfied" -> "이 커밋에는 이미 승인이 붙어 있어 결정할 것이 없어요."
    "closed" -> "이미 닫힌 PR 이라 여기서 결정할 수 없어요."
    "pinned_integration" -> "이 저장소는 정해진 앱만 이 승인을 쓸 수 있어요."
    "other_state" -> "승인(success)이 아닌 상태를 쓰는 요청이에요. 승인함에서 확인해요."
    else -> "여기서는 결정할 수 없어요. 승인함에서 확인해요."
}

fun chatManualApprovalConfirmTitle(decision: ApprovalDecision): String =
    if (decision == ApprovalDecision.APPROVE) "이 커밋을 승인할까요?" else "이 요청을 거절할까요?"

fun chatManualApprovalConfirmMessage(
    decision: ApprovalDecision,
    target: ChatManualApprovalTarget,
    request: ChatManualApprovalRequest,
): String {
    val about = "${target.label}\n커밋 ${target.headSha}\n${request.context} · 요청 ${request.shortId}\n\n"
    return about + if (decision == ApprovalDecision.APPROVE) {
        "GitHub 에 ${request.state} 로 기록해요. 확정하면 되돌릴 수 없어요. 머지는 하지 않아요."
    } else {
        "GitHub 에는 아무것도 기록하지 않아요."
    }
}

/** What came of one decision, in words. */
data class ChatManualApprovalDecisionResult(val message: String, val failed: Boolean, val target: String = "")

/** Reads a decision's answer. A lost answer never says it failed: it may have landed. */
fun chatManualApprovalDecisionResult(e: Exception): ChatManualApprovalDecisionResult {
    val refused = (e as? ApiException.BadStatus)
        ?: return ChatManualApprovalDecisionResult("결과를 받지 못했어요. 아래의 최신 상태를 확인해요.", true)
    val body = try {
        ApiClient.json.decodeFromString(ChatManualApprovalRefusal.serializer(), refused.body)
    } catch (_: IllegalArgumentException) {
        ChatManualApprovalRefusal()
    }
    val message = when (body.code) {
        "manual_approval_already_decided" -> when (body.request?.status) {
            "APPROVED" -> "이미 승인된 요청이에요."
            "REJECTED" -> "이미 거절된 요청이에요."
            else -> "이미 처리된 요청이에요."
        }
        "manual_approval_write_failed" -> "GitHub 에 기록하지 못했어요. 요청은 대기 중이라 다시 승인할 수 있어요."
        "manual_approval_head_moved" -> "이 PR 의 head 가 바뀌어 결정하지 않았어요. 새 커밋을 확인해요."
        "manual_approval_request_not_found" -> "내 승인함에 없는 요청이에요."
        "" -> "결정하지 못했어요. 아래의 최신 상태를 확인해요."
        else -> body.error.ifBlank { "결정하지 못했어요. 아래의 최신 상태를 확인해요." }
    }
    return ChatManualApprovalDecisionResult(message, true)
}

@Serializable
private data class ChatManualApprovalRefusal(
    val code: String = "",
    val error: String = "",
    val request: ChatManualApprovalRequest? = null,
)

@Serializable
private data class ChatManualApprovalDecided(val request: ChatManualApprovalRequest)

/** Decides one waiting request; the backend checks every field against it and the current head first. */
suspend fun ApiClient.decideChatTaskManualApproval(
    taskId: String,
    target: ChatManualApprovalTarget,
    request: ChatManualApprovalRequest,
    decision: ApprovalDecision,
): ChatManualApprovalRequest =
    post(
        "/api/chat/tasks/$taskId/manual-approval-requests/${request.id}/${decision.wire}",
        ChatManualApprovalPayload(target.repo, target.number, target.headSha, request.context),
        ChatManualApprovalPayload.serializer(),
        ChatManualApprovalDecided.serializer(),
    ).request

/** What this task's pull requests are waiting on. One read, for the one open task. */
suspend fun ApiClient.chatTaskManualApproval(taskId: String): ChatTaskManualApproval =
    get("/api/chat/tasks/$taskId/manual-approval", ChatTaskManualApproval.serializer())

/**
 * Asks the owner to write one required human approval on one pull request's
 * current head.
 *
 * [sha] is the head the screen was drawn with. The backend reads the head again
 * and refuses this call when the two differ, which is what keeps a request from
 * being about a commit that has since been pushed past — so the sha is sent
 * rather than left out.
 */
suspend fun ApiClient.requestChatTaskManualApproval(
    taskId: String,
    repo: String,
    number: Int,
    sha: String,
    context: String,
): ChatManualApprovalFiled =
    post(
        "/api/chat/tasks/$taskId/manual-approval-requests",
        ChatManualApprovalPayload(repo = repo, number = number, sha = sha, context = context),
        ChatManualApprovalPayload.serializer(),
        ChatManualApprovalFiled.serializer(),
    )

@Serializable
private data class ChatManualApprovalPayload(
    val repo: String,
    val number: Int,
    val sha: String,
    val context: String,
)
