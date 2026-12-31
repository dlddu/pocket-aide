package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
)

// Asking the owner for the human approval one of a task's pull requests is
// waiting on, from the task's own screen (PRD-AI채팅 AC10, 수동 승인 요청).
//
// A task in review is often in review because its pull request's base branch
// requires a status nothing automatic will ever write — this repository's
// `review/manual-approval` is exactly that (docs/review-policy.md). The person
// reading the task is the person who can approve it, and until now they had to
// leave the app, find the commit and write the status by hand.
//
// What the two routes here add is the *request*, and only the request; deciding
// one is chat_manual_approval_decision.go. Filing stores the same row
// an agent's `github_commit_status_request` files (PRD-12 AC18), so it lands in
// the same approval inbox, is decided by the same person through the same
// permission, and is written to GitHub by the same App when and only when they
// approve it. Nothing here approves, merges, or goes around a branch rule — and
// a request this route files carries no more force than one an agent filed.
//
// Four things are read from GitHub before a request is offered or filed: the
// pull request's current head, its base branch, the statuses the rules require
// on that branch, and the states already on that head. A context nobody
// requires is not offered; one the head already has is reported as approved
// rather than asked for again; and the head is read again at the moment of the
// request, because a push between opening the screen and pressing the button
// moves the commit the approval would be about.

const (
	// manualApprovalMaxTargets bounds how many of a task's pull requests are
	// read from GitHub for one screen, and with it how many are read at once.
	// Each costs a handful of API calls, and a task that produced more than
	// this has a reviewer problem this screen cannot solve. Reaching it is
	// answered as a partial list rather than a whole one.
	manualApprovalMaxTargets = 5
	// manualApprovalState is the only state a human approval writes. A request
	// that could carry `failure` would be a rejection written as an approval,
	// and rejecting is what the inbox's reject already is.
	manualApprovalState = "success"
	// manualApprovalDescription is what lands on the commit, in the shape
	// docs/review-policy.md uses for a human approval.
	manualApprovalDescription = "수동 승인 — PocketAide 앱 승인함"
)

// ManualApprovalPrefixes are the context namespaces this route will ask about.
// The homelab caller is limited the same way (`GITHUB_COMMIT_STATUS_CONTEXT_PREFIXES`
// = `review/`), and the limit is the point: a required check outside it is a
// machine's to write, and asking a person to sign one would put a judgment they
// did not make under their name.
var ManualApprovalPrefixes = []string{"review/"}

type chatManualApprovalView struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	Status    string `json:"status"`
	InReview  bool   `json:"in_review"`
	// Targets is one entry per pull request the task's records name, newest
	// sighting first.
	Targets []chatManualApprovalTarget `json:"targets"`
	// Truncated says either the task's turns or its pull requests were read only
	// in part, so this is a prefix.
	Truncated bool `json:"truncated"`
	// Readable is whether GitHub could be asked at all. False with a reason is
	// deliberately not an empty list: "nothing needs approving" and "this
	// deployment cannot tell" are different answers.
	Readable bool   `json:"readable"`
	Error    string `json:"error,omitempty"`
}

type chatManualApprovalTarget struct {
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Merged  bool   `json:"merged"`
	HeadSHA string `json:"head_sha"`
	BaseRef string `json:"base_ref"`
	TurnID  int64  `json:"turn_id"`
	// Contexts are the human-approval statuses the base branch requires on this
	// head. Empty means the rules require none, which is the ordinary case for a
	// repository that gates nothing on a person.
	Contexts []chatManualApprovalContext `json:"contexts"`
	// Error is why this one pull request could not be read. The others are
	// still answered: one unreadable repository must not blank a screen that
	// has something to say about the rest.
	Error string `json:"error,omitempty"`
	// ErrorCode tells a repository the App may not read from one that could not
	// be read this time: only the second is worth trying again.
	ErrorCode string `json:"error_code,omitempty"`
}

type chatManualApprovalContext struct {
	Context string `json:"context"`
	// State is what the head already carries for this context, empty when
	// nothing has been written to it.
	State     string `json:"state"`
	Satisfied bool   `json:"satisfied"`
	// Requestable is whether pressing the button would file something. Reason
	// says why it would not, so the screen says which of the reasons it is
	// rather than showing a disabled button with no account of itself.
	Requestable bool   `json:"requestable"`
	Reason      string `json:"reason,omitempty"`
	// Pending is the undecided request for *this* head, when there is one.
	Pending *commitstatus.Request `json:"pending,omitempty"`
	// Stale are undecided requests for the same context on an earlier commit of
	// this pull request. They are shown as the earlier commit's: a push moved
	// the head, and an approval of the commit named there would not satisfy this
	// one.
	Stale []commitstatus.Request `json:"stale,omitempty"`
	// Requests are the undecided requests for this head, each with whether it
	// can be decided here, and the latest decided one. An empty list is "none in
	// your inbox"; a list that could not be read is the target's Error instead.
	Requests []chatManualApprovalRequest `json:"requests"`

	pinned bool
}

// Reasons a context cannot be asked about. They are codes rather than sentences
// because the app says them in its own words, and a sentence crossing the wire
// would be two places to change one message.
const (
	manualApprovalReasonSatisfied = "satisfied"
	manualApprovalReasonPending   = "pending"
	manualApprovalReasonNotReview = "not_in_review"
	manualApprovalReasonClosed    = "closed"
	manualApprovalReasonPinned    = "pinned_integration"
	// Approved here, and GitHub's own answer does not show it yet.
	manualApprovalReasonReflecting = "reflecting"
)

// AppCallers hands out the caller row a request the person filed in the app is
// recorded under. It is an interface so this route depends on "something that
// can name the app as a caller" rather than on the approvals store.
type AppCallers interface {
	AppCaller(ctx context.Context, userID int64) (approvals.Caller, error)
}

// ManualApprovalStore is the part of the commit status store this route uses:
// filing a request without filing a second one for the same commit, and reading
// what is already waiting.
type ManualApprovalStore interface {
	CreateForTarget(ctx context.Context, caller approvals.Caller, in commitstatus.NewRequest) (commitstatus.Request, bool, error)
	PendingForRepository(ctx context.Context, userID int64, owner, repo string) ([]commitstatus.Request, error)
	ForTarget(ctx context.Context, userID int64, owner, repo, sha, context string) ([]commitstatus.Request, error)
}

// GetChatTaskManualApproval handles GET
// /api/chat/tasks/{taskID}/manual-approval: what the task's pull requests are
// waiting on from a person, and which of them can be asked for.
func GetChatTaskManualApproval(
	engine *chat.Engine, reviewer commitstatus.Reviewer, store ManualApprovalStore,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no user in context")
			return
		}
		target, err := engine.TaskReviewTarget(r.Context(), u.ID, chi.URLParam(r, "taskID"))
		if err != nil {
			writeChatTaskError(w, err)
			return
		}
		out := chatManualApprovalView{
			TaskID:    target.TaskID,
			SessionID: target.SessionID,
			Status:    target.Status,
			InReview:  target.InReview(),
			Targets:   []chatManualApprovalTarget{},
			Truncated: target.Truncated,
			Readable:  reviewer != nil,
		}
		if reviewer == nil {
			// The deployment has no GitHub App credentials, so nothing here can
			// say what a pull request needs. Saying so is the whole answer: a
			// screen that showed no contexts would read as "nothing to approve".
			out.Error = "이 서버는 GitHub 앱 자격이 없어 필수 승인을 확인할 수 없어요."
			writeJSON(w, http.StatusOK, out)
			return
		}
		pulls := target.PullRequests
		if len(pulls) > manualApprovalMaxTargets {
			pulls, out.Truncated = pulls[:manualApprovalMaxTargets], true
		}
		repos := readManualApprovalRepos(r.Context(), u.ID, reviewer, store, pulls)
		for _, pull := range pulls {
			out.Targets = append(out.Targets, manualApprovalTargetOf(repos[pull.Repo], target, pull))
		}
		attachManualApprovalRequests(r.Context(), u.ID, store, out.Targets)
		writeJSON(w, http.StatusOK, out)
	}
}

// manualApprovalRepo is what one repository answered about the task's pull
// requests in it, and the requests already waiting there.
type manualApprovalRepo struct {
	reads      map[int]commitstatus.PullRequestRead
	waiting    []commitstatus.Request
	waitingErr error
}

// readManualApprovalRepos reads each repository the pull requests name once,
// all of them at the same time. A repository whose name cannot be read has no
// entry.
func readManualApprovalRepos(
	ctx context.Context, userID int64, reviewer commitstatus.Reviewer, store ManualApprovalStore,
	pulls []chat.TaskPullRequest,
) map[string]*manualApprovalRepo {
	numbers := map[string][]int{}
	for _, pull := range pulls {
		numbers[pull.Repo] = append(numbers[pull.Repo], pull.Number)
	}
	out := map[string]*manualApprovalRepo{}
	var wg sync.WaitGroup
	for full, asked := range numbers {
		owner, repo, ok := splitRepo(full)
		if !ok {
			continue
		}
		entry := &manualApprovalRepo{}
		out[full] = entry
		wg.Add(1)
		go func() {
			defer wg.Done()
			entry.reads = reviewer.ReadPullRequests(ctx, owner, repo, asked)
			for _, read := range entry.reads {
				if read.Err == nil {
					entry.waiting, entry.waitingErr = store.PendingForRepository(ctx, userID, owner, repo)
					return
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// manualApprovalTargetOf says what one pull request needs, from what its
// repository answered.
func manualApprovalTargetOf(
	from *manualApprovalRepo, task chat.TaskReviewTarget, pull chat.TaskPullRequest,
) chatManualApprovalTarget {
	out := chatManualApprovalTarget{
		Repo: pull.Repo, Number: pull.Number, URL: pull.URL, TurnID: pull.TurnID,
		Contexts: []chatManualApprovalContext{},
	}
	if from == nil {
		out.Error = "저장소 이름을 읽을 수 없어요."
		return out
	}
	read, ok := from.reads[pull.Number]
	if !ok || read.Err != nil {
		out.ErrorCode, out.Error = manualApprovalReadFailure(read.Err)
		return out
	}
	review := read.Review
	out.Title, out.State, out.Merged = review.Title, review.State, review.Merged
	out.HeadSHA, out.BaseRef = review.HeadSHA, review.BaseRef
	if from.waitingErr != nil {
		out.Error = "대기 중인 승인 요청을 읽지 못했어요."
		return out
	}
	for _, required := range review.Required {
		if !manualApprovalContextAllowed(required.Context) {
			continue
		}
		entry := chatManualApprovalContext{
			Context:   required.Context,
			State:     review.StatusOf(required.Context),
			Satisfied: review.StatusOf(required.Context) == "success",
		}
		for _, held := range from.waiting {
			if held.Context != required.Context {
				continue
			}
			if held.SHA == review.HeadSHA {
				row := held
				entry.Pending = &row
				continue
			}
			entry.Stale = append(entry.Stale, held)
		}
		entry.Requestable, entry.Reason = manualApprovalRequestable(task, review, required, entry)
		entry.pinned = required.IntegrationID != nil
		out.Contexts = append(out.Contexts, entry)
	}
	return out
}

// manualApprovalRequestable is whether pressing the button would file anything,
// and why not when it would not.
func manualApprovalRequestable(
	task chat.TaskReviewTarget, review commitstatus.PullRequestReview,
	required commitstatus.RequiredContext, entry chatManualApprovalContext,
) (bool, string) {
	switch {
	case entry.Satisfied:
		return false, manualApprovalReasonSatisfied
	case entry.Pending != nil:
		return false, manualApprovalReasonPending
	case !task.InReview():
		return false, manualApprovalReasonNotReview
	case review.State != "open" || review.Merged:
		// A merged or closed pull request needs no approval to merge, and
		// asking for one would ask somebody to sign off on something already
		// decided.
		return false, manualApprovalReasonClosed
	case required.IntegrationID != nil:
		// The rule pins this context to one app, so the approval this server
		// writes with would not count. Offering the button would promise
		// something that cannot land.
		return false, manualApprovalReasonPinned
	}
	return true, ""
}

type chatManualApprovalRequestBody struct {
	Repo    *string `json:"repo"`
	Number  *int    `json:"number"`
	SHA     *string `json:"sha"`
	Context *string `json:"context"`
}

type chatManualApprovalRequestResponse struct {
	Request commitstatus.Request `json:"request"`
	// Duplicate is a request that was already waiting for this very commit and
	// context: a second tap, a retry of one whose answer never arrived, or the
	// same screen reopened. It is a success and not an error — nothing was
	// filed twice.
	Duplicate bool `json:"duplicate"`
	// HeadSHA is the head the request was filed against, read again at this
	// moment rather than taken from the body.
	HeadSHA string `json:"head_sha"`
}

// PostChatTaskManualApprovalRequest handles POST
// /api/chat/tasks/{taskID}/manual-approval-requests: it asks the owner to write
// one required human-approval status on one pull request's current head.
//
// It writes nothing to GitHub. What it stores is a pending request in the same
// table an agent's goes to, which the owner approves or rejects in the approval
// inbox — and only their approval writes the status.
func PostChatTaskManualApprovalRequest(
	engine *chat.Engine, reviewer commitstatus.Reviewer, store ManualApprovalStore, callers AppCallers,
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
		askedSHA := strings.ToLower(strings.TrimSpace(derefOr(body.SHA)))
		askedContext := strings.TrimSpace(derefOr(body.Context))
		number := 0
		if body.Number != nil {
			number = *body.Number
		}
		owner, repo, ok := splitRepo(repoName)
		if !ok || number <= 0 || len(askedSHA) != 40 || askedContext == "" {
			writeManualApprovalError(w, http.StatusBadRequest, "manual_approval_invalid",
				"repo(owner/name) · number · 40자 sha · context 가 모두 필요해요.")
			return
		}
		if !manualApprovalContextAllowed(askedContext) {
			// Outside the namespace a person signs. Refused rather than filed,
			// so a client cannot turn this route into a general status writer.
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
		// Only work a person is being asked to decide, and only a pull request
		// this task's own records name. Both are checked here rather than
		// trusted from the screen: the screen can be stale, and the records are
		// what say this button belongs to this task at all.
		if !target.InReview() {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_not_in_review",
				"검토 중인 작업에서만 수동 승인을 요청할 수 있어요.")
			return
		}
		if _, ok := target.PullRequest(repoName, number); !ok {
			writeManualApprovalError(w, http.StatusNotFound, "manual_approval_pr_not_linked",
				"이 작업 기록에 적힌 PR 이 아니에요.")
			return
		}
		// The head and the rules are read again now. Everything the screen said
		// was true when it was drawn, and a push since then moved the commit the
		// approval would be about.
		review, err := reviewer.ReadPullRequest(r.Context(), owner, repo, number)
		if err != nil {
			writeManualApprovalError(w, http.StatusServiceUnavailable, "manual_approval_unreadable",
				"PR 의 현재 head 와 필수 승인을 읽지 못했어요. 다시 시도해요.")
			return
		}
		if review.HeadSHA == "" || review.HeadSHA != askedSHA {
			// The earlier commit's request and any approval on it stay with that
			// commit: GitHub's own status is per commit, and this one answers
			// with the new head so the screen asks about the right thing.
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":    "이 PR 의 head 가 바뀌었어요. 새 커밋으로 다시 요청해요.",
				"code":     "manual_approval_head_moved",
				"head_sha": review.HeadSHA,
			})
			return
		}
		if review.State != "open" || review.Merged {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_closed",
				"이미 닫힌 PR 이에요.")
			return
		}
		required, ok := review.RequiredContextOf(askedContext)
		if !ok {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_not_required",
				"이 PR 의 기준 브랜치가 요구하지 않는 승인이에요.")
			return
		}
		if required.IntegrationID != nil {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_pinned_integration",
				"이 저장소는 정해진 앱만 이 승인을 쓸 수 있어요.")
			return
		}
		if review.StatusOf(askedContext) == "success" {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_already_approved",
				"이 커밋에는 이미 승인이 붙어 있어요.")
			return
		}
		filed, err := store.ForTarget(r.Context(), u.ID, owner, repo, review.HeadSHA, askedContext)
		if err != nil {
			writeManualApprovalError(w, http.StatusInternalServerError, "manual_approval_store_failed",
				"승인 요청을 접수하지 못했어요. 다시 시도해요.")
			return
		}
		if manualApprovalReflecting(filed, review.StatusOf(askedContext)) {
			writeManualApprovalError(w, http.StatusConflict, "manual_approval_reflecting",
				"이미 승인했고 GitHub 반영을 확인하고 있어요.")
			return
		}
		caller, err := callers.AppCaller(r.Context(), u.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "caller lookup failed")
			return
		}
		filing := commitstatus.NewRequest{
			Owner:       owner,
			Repo:        repo,
			SHA:         review.HeadSHA,
			State:       manualApprovalState,
			Context:     askedContext,
			Description: manualApprovalDescription,
			TargetURL:   manualApprovalTargetURL(review, target),
			Requester:   manualApprovalRequester(target),
			Reason:      manualApprovalReason(target, review),
			SessionID:   target.SessionID,
		}
		// The same check the external caller's route makes. A request filed here
		// is decided and written by the same code an agent's is, so it has to be
		// writable on the same terms — and a row that GitHub would refuse is
		// worse than a refusal now, because the refusal would arrive after
		// somebody already approved it.
		if err := commitstatus.Validate(filing); err != nil {
			writeManualApprovalError(w, http.StatusBadRequest, "manual_approval_invalid", err.Error())
			return
		}
		created, duplicate, err := store.CreateForTarget(r.Context(), caller, filing)
		if err != nil {
			writeManualApprovalError(w, http.StatusInternalServerError, "manual_approval_store_failed",
				"승인 요청을 접수하지 못했어요. 다시 시도해요.")
			return
		}
		status := http.StatusCreated
		if duplicate {
			status = http.StatusOK
		}
		writeJSON(w, status, chatManualApprovalRequestResponse{
			Request: created, Duplicate: duplicate, HeadSHA: review.HeadSHA,
		})
	}
}

// manualApprovalContextAllowed is whether a context is one a person signs.
func manualApprovalContextAllowed(context string) bool {
	for _, prefix := range ManualApprovalPrefixes {
		if strings.HasPrefix(context, prefix) {
			return true
		}
	}
	return false
}

// manualApprovalRequester is who the approval screen says is asking. It names
// the app and the task, because what the person is about to sign depends on
// which work asked for it.
func manualApprovalRequester(target chat.TaskReviewTarget) string {
	requester := fmt.Sprintf("%s — 채팅 작업 상세 · 작업 %s", approvals.AppCallerName, target.TaskID)
	return truncateRunes(requester, 200)
}

// manualApprovalReason is the request's own account of itself, shown on the
// approval screen as the requester's unverified words.
func manualApprovalReason(target chat.TaskReviewTarget, review commitstatus.PullRequestReview) string {
	title := target.Title
	if title == "" {
		title = target.TaskID
	}
	return truncateRunes(fmt.Sprintf(
		"채팅 작업 상세에서 요청했어요 — 「%s」의 PR %s/%s#%d, head %s. 승인하면 PocketAide 가 이 커밋에 status 를 씁니다.",
		title, review.Owner, review.Repo, review.Number, review.HeadSHA), 2000)
}

// manualApprovalTargetURL is where the approval screen's link goes: the pull
// request itself, which is what somebody about to approve needs to read.
func manualApprovalTargetURL(review commitstatus.PullRequestReview, target chat.TaskReviewTarget) string {
	for _, pull := range target.PullRequests {
		if pull.Repo == review.Owner+"/"+review.Repo && pull.Number == review.Number && pull.URL != "" {
			return pull.URL
		}
	}
	return ""
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func derefOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func splitRepo(full string) (owner, repo string, ok bool) {
	owner, repo, ok = strings.Cut(strings.TrimSpace(full), "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", "", false
	}
	return owner, repo, true
}

func writeManualApprovalError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": message, "code": code})
}

// writeChatTaskError is how both of these routes answer a task read that
// failed. It is the same mapping the review materials use, so one task's
// refusals do not mean two different things on two screens.
func writeChatTaskError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chat.ErrTaskReviewAnswerInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(), "code": "task_request_invalid",
		})
	case errors.Is(err, chat.ErrTaskNotFound), errors.Is(err, chat.ErrNoConversation):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": chat.ErrTaskNotFound.Error(), "code": "task_not_found",
		})
	case errors.Is(err, chat.ErrTasksUnavailable), errors.Is(err, chat.ErrTaskReviewAnswerUnavailable):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(), "code": "task_request_unavailable",
		})
	case errors.Is(err, chat.ErrTasksUnsupported), errors.Is(err, chat.ErrTaskReviewAnswerUnsupported):
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": err.Error(), "code": "task_request_unsupported",
		})
	default:
		writeChatError(w, err)
	}
}
