package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
)

// Deciding, from a task's own screen, a request that is already waiting in the
// owner's approval inbox (PRD-AI채팅 AC10, PRD-12 AC20). The decision itself is
// the inbox's: the same Decider, the same lock, the same row.

// chatManualApprovalRequest is one request on the current head.
type chatManualApprovalRequest struct {
	commitstatus.Request
	Decidable bool   `json:"decidable"`
	Blocked   string `json:"blocked,omitempty"`
}

const (
	manualApprovalReasonDecided    = "decided"
	manualApprovalReasonOtherState = "other_state"

	manualApprovalReadForbidden  = "forbidden"
	manualApprovalReadUnreadable = "unreadable"
)

// manualApprovalReadFailure names why a pull request could not be read. GitHub
// answers 404 rather than 403 for a repository the App is not installed on.
func manualApprovalReadFailure(err error) (code, message string) {
	var api *commitstatus.APIError
	if errors.As(err, &api) {
		switch api.Status {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
			return manualApprovalReadForbidden, "PocketAide GitHub 앱이 이 PR 을 읽을 권한이 없거나 PR 이 없어요."
		}
	}
	return manualApprovalReadUnreadable, "이 PR 의 현재 head 와 필수 승인을 읽지 못했어요."
}

// attachManualApprovalRequests fills in what the inbox holds for each head. It
// runs after GitHub was read, so a decision landing in between shows as approved
// and not yet reflected rather than as nothing asked.
func attachManualApprovalRequests(
	ctx context.Context, userID int64, store ManualApprovalStore, targets []chatManualApprovalTarget,
) {
	for i := range targets {
		target := &targets[i]
		owner, repo, ok := splitRepo(target.Repo)
		if !ok || target.Error != "" {
			continue
		}
		for j := range target.Contexts {
			entry := &target.Contexts[j]
			rows, err := store.ForTarget(ctx, userID, owner, repo, target.HeadSHA, entry.Context)
			if err != nil {
				target.Error = "이 커밋의 승인 요청을 읽지 못했어요."
				target.ErrorCode = manualApprovalReadUnreadable
				target.Contexts = []chatManualApprovalContext{}
				break
			}
			entry.Requests = manualApprovalRequestsOf(*target, *entry, rows)
			if entry.Requestable && manualApprovalReflecting(rows, entry.State) {
				entry.Requestable, entry.Reason = false, manualApprovalReasonReflecting
			}
		}
	}
}

func manualApprovalRequestsOf(
	target chatManualApprovalTarget, entry chatManualApprovalContext, rows []commitstatus.Request,
) []chatManualApprovalRequest {
	out := []chatManualApprovalRequest{}
	for _, row := range rows {
		if row.Status != commitstatus.StatusPending {
			continue
		}
		blocked := manualApprovalUndecidable(row, entry.State, entry.pinned, target.State == "open" && !target.Merged)
		out = append(out, chatManualApprovalRequest{Request: row, Decidable: blocked == "", Blocked: blocked})
	}
	if last, ok := latestDecided(rows); ok {
		out = append(out, chatManualApprovalRequest{Request: last, Blocked: manualApprovalReasonDecided})
	}
	return out
}

// manualApprovalUndecidable is why a pending request on the current head cannot
// be decided from the task, or empty. The screen and the decision both ask it,
// so a button is offered exactly when pressing it would be accepted.
func manualApprovalUndecidable(r commitstatus.Request, headState string, pinned, open bool) string {
	switch {
	case r.State != manualApprovalState:
		return manualApprovalReasonOtherState
	case headState == manualApprovalState:
		// A write whose answer was lost leaves the row pending on a commit that
		// already carries the status. Approving again would write it twice, and
		// rejecting would record a refusal of something already in force.
		return manualApprovalReasonSatisfied
	case !open:
		return manualApprovalReasonClosed
	case pinned:
		return manualApprovalReasonPinned
	}
	return ""
}

func latestDecided(rows []commitstatus.Request) (commitstatus.Request, bool) {
	var (
		last  commitstatus.Request
		found bool
	)
	for _, row := range rows {
		if row.Status == commitstatus.StatusPending || row.ProcessedAt == nil {
			continue
		}
		if !found || *row.ProcessedAt > *last.ProcessedAt {
			last, found = row, true
		}
	}
	return last, found
}

// manualApprovalReflecting is an approval GitHub does not show yet. A commit
// status cannot be deleted, so an approved request beside an empty state is a
// read that is behind the write, not a commit that needs asking about again.
func manualApprovalReflecting(rows []commitstatus.Request, headState string) bool {
	last, ok := latestDecided(rows)
	return ok && last.Status == commitstatus.StatusApproved && headState == ""
}

type manualApprovalRefusal struct {
	status  int
	code    string
	message string
	headSHA string
}

func (e *manualApprovalRefusal) Error() string { return e.message }

type conditionalDecide func(ctx context.Context, userID int64, id string, check commitstatus.Check) (commitstatus.Request, error)

// ApproveChatTaskManualApprovalRequest handles POST
// /api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/approve.
func ApproveChatTaskManualApprovalRequest(
	engine *chat.Engine, reviewer commitstatus.Reviewer, d *commitstatus.Decider,
) http.HandlerFunc {
	return decideChatTaskManualApproval(engine, reviewer, d.ApproveIf)
}

// RejectChatTaskManualApprovalRequest handles POST
// /api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/reject.
func RejectChatTaskManualApprovalRequest(
	engine *chat.Engine, reviewer commitstatus.Reviewer, d *commitstatus.Decider,
) http.HandlerFunc {
	return decideChatTaskManualApproval(engine, reviewer, d.RejectIf)
}

// decideChatTaskManualApproval decides one request the person confirmed, and
// only if it is still exactly what they confirmed: this task's pull request, its
// current head, the same context and the same pending request.
//
// The task's own status is not a condition. The request waits on the owner
// whatever the review of the work is doing, as it does in the inbox, and
// deciding it changes nothing about the task.
func decideChatTaskManualApproval(
	engine *chat.Engine, reviewer commitstatus.Reviewer, decide conditionalDecide,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no user in context")
			return
		}
		var body chatManualApprovalRequestBody
		if err := decodeApprovalBody(w, r, &body); err != nil {
			writeManualApprovalError(w, http.StatusBadRequest, "manual_approval_invalid", err.Error())
			return
		}
		repoName := strings.TrimSpace(derefOr(body.Repo))
		sha := strings.ToLower(strings.TrimSpace(derefOr(body.SHA)))
		wanted := strings.TrimSpace(derefOr(body.Context))
		number := 0
		if body.Number != nil {
			number = *body.Number
		}
		owner, repo, ok := splitRepo(repoName)
		if !ok || number <= 0 || len(sha) != 40 || wanted == "" {
			writeManualApprovalError(w, http.StatusBadRequest, "manual_approval_invalid",
				"repo(owner/name) · number · 40자 sha · context 가 모두 필요해요.")
			return
		}
		if !manualApprovalContextAllowed(wanted) {
			writeManualApprovalError(w, http.StatusBadRequest, "manual_approval_context_not_allowed",
				"사람이 승인하는 context 가 아니에요.")
			return
		}
		if reviewer == nil {
			writeManualApprovalError(w, http.StatusServiceUnavailable, "manual_approval_unavailable",
				"이 서버는 GitHub 앱 자격이 없어 필수 승인을 확인할 수 없어요.")
			return
		}
		target, err := engine.TaskReviewTarget(r.Context(), u.ID, chi.URLParam(r, "taskID"))
		if err != nil {
			writeChatTaskError(w, err)
			return
		}
		if _, ok := target.PullRequest(repoName, number); !ok {
			writeManualApprovalError(w, http.StatusNotFound, "manual_approval_pr_not_linked",
				"이 작업 기록에 적힌 PR 이 아니에요.")
			return
		}
		check := func(ctx context.Context, held commitstatus.Request) (int64, error) {
			if held.Owner != owner || held.Repo != repo || held.SHA != sha || held.Context != wanted {
				return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_request_mismatch",
					message: "확인한 PR·커밋의 요청이 아니에요."}
			}
			return checkManualApprovalHead(ctx, reviewer, held, number)
		}
		got, err := decide(r.Context(), u.ID, chi.URLParam(r, "requestID"), check)
		writeManualApprovalDecision(w, got, err)
	}
}

// checkManualApprovalHead reads the pull request again and refuses unless the
// held request is still a decision about its current head. It answers the
// installation it read through, for the write that follows.
func checkManualApprovalHead(
	ctx context.Context, reviewer commitstatus.Reviewer, held commitstatus.Request, number int,
) (int64, error) {
	review, err := reviewer.ReadPullRequest(ctx, held.Owner, held.Repo, number)
	if err != nil {
		code, message := manualApprovalReadFailure(err)
		if code == manualApprovalReadForbidden {
			return 0, &manualApprovalRefusal{status: http.StatusServiceUnavailable, code: "manual_approval_forbidden", message: message}
		}
		return 0, &manualApprovalRefusal{status: http.StatusServiceUnavailable, code: "manual_approval_unreadable", message: message}
	}
	if review.HeadSHA != held.SHA {
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_head_moved",
			message: "이 PR 의 head 가 바뀌었어요. 새 커밋을 확인해요.", headSHA: review.HeadSHA}
	}
	required, ok := review.RequiredContextOf(held.Context)
	if !ok {
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_not_required",
			message: "이 PR 의 기준 브랜치가 요구하지 않는 승인이에요."}
	}
	open := review.State == "open" && !review.Merged
	switch manualApprovalUndecidable(held, review.StatusOf(held.Context), required.IntegrationID != nil, open) {
	case manualApprovalReasonOtherState:
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_other_state",
			message: "승인(success)이 아닌 상태를 쓰는 요청이에요. 승인함에서 확인해요."}
	case manualApprovalReasonSatisfied:
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_already_approved",
			message: "이 커밋에는 이미 승인이 붙어 있어요."}
	case manualApprovalReasonClosed:
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_closed",
			message: "이미 닫힌 PR 이에요."}
	case manualApprovalReasonPinned:
		return 0, &manualApprovalRefusal{status: http.StatusConflict, code: "manual_approval_pinned_integration",
			message: "이 저장소는 정해진 앱만 이 승인을 쓸 수 있어요."}
	}
	return review.InstallationID, nil
}

func writeManualApprovalDecision(w http.ResponseWriter, got commitstatus.Request, err error) {
	var (
		refusal  *manualApprovalRefusal
		writeErr *commitstatus.WriteError
	)
	answer := func(status int, code, message string) {
		writeJSON(w, status, map[string]any{"error": message, "code": code, "request": got})
	}
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"request": got})
	case errors.As(err, &refusal):
		out := map[string]any{"error": refusal.message, "code": refusal.code, "request": got}
		if refusal.headSHA != "" {
			out["head_sha"] = refusal.headSHA
		}
		writeJSON(w, refusal.status, out)
	case errors.Is(err, commitstatus.ErrNotFound):
		// Somebody else's request answers the same as one that never was, as the
		// inbox does.
		writeManualApprovalError(w, http.StatusNotFound, "manual_approval_request_not_found",
			"내 승인함에 없는 요청이에요.")
	case errors.Is(err, commitstatus.ErrNotPending):
		answer(http.StatusConflict, "manual_approval_already_decided", "이미 처리된 요청이에요.")
	case errors.Is(err, commitstatus.ErrWriterUnavailable):
		answer(http.StatusServiceUnavailable, "manual_approval_unavailable", "이 서버는 GitHub 앱 자격이 없어 기록할 수 없어요.")
	case errors.As(err, &writeErr):
		got = writeErr.Request
		answer(http.StatusBadGateway, "manual_approval_write_failed", strings.TrimSpace(writeErr.Message))
	default:
		writeManualApprovalError(w, http.StatusInternalServerError, "manual_approval_decide_failed",
			"결정 결과를 확인하지 못했어요.")
	}
}
