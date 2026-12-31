package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
)

type manualDecisionView struct {
	Targets []struct {
		Number    int    `json:"number"`
		Error     string `json:"error"`
		ErrorCode string `json:"error_code"`
		Contexts  []struct {
			State       string `json:"state"`
			Requestable bool   `json:"requestable"`
			Reason      string `json:"reason"`
			Requests    []struct {
				ID        string `json:"id"`
				Status    string `json:"status"`
				LastError string `json:"last_error"`
				Decidable bool   `json:"decidable"`
				Blocked   string `json:"blocked"`
			} `json:"requests"`
		} `json:"contexts"`
	} `json:"targets"`
}

func readManualDecisions(t *testing.T, env *manualApprovalEnv, userID int64) manualDecisionView {
	t.Helper()
	rec := chatDo(t, env.router, http.MethodGet, "/api/chat/tasks/t1/manual-approval", nil, userID)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d, body %s", rec.Code, rec.Body.String())
	}
	var view manualDecisionView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return view
}

func decideManualApproval(
	t *testing.T, env *manualApprovalEnv, verb, id string, body map[string]any, userID int64,
) (int, manualApprovalPosted) {
	t.Helper()
	rec := chatDo(t, env.router, http.MethodPost,
		"/api/chat/tasks/t1/manual-approval-requests/"+id+"/"+verb, body, userID)
	var out manualApprovalPosted
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return rec.Code, out
}

// fileManualApproval sets #411 at the current head and files a request on it.
func fileManualApproval(t *testing.T, env *manualApprovalEnv) string {
	t.Helper()
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.set(reviewOf(412, manualOtherPR))
	code, filed := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusCreated {
		t.Fatalf("file = %d %s", code, filed.Code)
	}
	return filed.Request.ID
}

func requestStatus(t *testing.T, env *manualApprovalEnv, id string) string {
	t.Helper()
	got, err := env.requests.Get(context.Background(), 1, id)
	if err != nil {
		t.Fatalf("get request: %v", err)
	}
	return string(got.Status)
}

func TestManualApprovalDecisionApprovesFromTheTaskThroughTheInbox(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)

	view := readManualDecisions(t, env, 1)
	for _, target := range view.Targets {
		requests := target.Contexts[0].Requests
		if target.Number == 412 {
			if requests == nil || len(requests) != 0 {
				t.Errorf("#412 requests = %+v, want an empty list rather than none", requests)
			}
			continue
		}
		if len(requests) != 1 || requests[0].ID != id || !requests[0].Decidable {
			t.Fatalf("#411 requests = %+v, want the filed one, decidable", requests)
		}
	}

	code, out := decideManualApproval(t, env, "approve", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusOK || out.Request.Status != "APPROVED" {
		t.Fatalf("approve = %d %+v", code, out)
	}
	written := env.writes.all()
	if len(written) != 1 || written[0].SHA != manualHeadSHA || written[0].Context != manualContext || written[0].State != "success" {
		t.Fatalf("writes = %+v, want the one confirmed status", written)
	}

	// GitHub's read is still behind the write: approved, and nothing to ask again.
	entry := readManualDecisions(t, env, 1).Targets
	for _, target := range entry {
		if target.Number != 411 {
			continue
		}
		got := target.Contexts[0]
		if got.Requestable || got.Reason != "reflecting" || len(got.Requests) != 1 || got.Requests[0].Status != "APPROVED" {
			t.Errorf("after approval = %+v, want approved and reflecting", got)
		}
	}
	if code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA)); code != http.StatusConflict || out.Code != "manual_approval_reflecting" {
		t.Errorf("asking again = %d %s, want it refused while reflecting", code, out.Code)
	}
}

func TestManualApprovalDecisionRejectsWithoutWriting(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)

	code, out := decideManualApproval(t, env, "reject", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusOK || out.Request.Status != "REJECTED" {
		t.Fatalf("reject = %d %+v", code, out)
	}
	if got := env.writes.all(); len(got) != 0 {
		t.Fatalf("writes = %+v, want none", got)
	}
	for _, target := range readManualDecisions(t, env, 1).Targets {
		if target.Number != 411 {
			continue
		}
		got := target.Contexts[0]
		if !got.Requestable || len(got.Requests) != 1 || got.Requests[0].Status != "REJECTED" || got.Requests[0].Decidable {
			t.Errorf("after rejection = %+v, want rejected and requestable again", got)
		}
	}
}

func TestManualApprovalDecisionRefusesWhatWasNotConfirmed(t *testing.T) {
	appID := int64(42)
	cases := []struct {
		name    string
		prepare func(env *manualApprovalEnv)
		body    map[string]any
		user    int64
		status  int
		code    string
	}{
		{"other user", nil, requestBody(411, manualHeadSHA), 2, http.StatusNotFound, ""},
		{"another pull request's commit", nil, requestBody(412, manualOtherPR), 1, http.StatusConflict, "manual_approval_request_mismatch"},
		{"another pull request, same commit", nil, requestBody(412, manualHeadSHA), 1, http.StatusConflict, "manual_approval_head_moved"},
		{"unlinked pull request", nil, requestBody(999, manualHeadSHA), 1, http.StatusNotFound, "manual_approval_pr_not_linked"},
		{"short sha", nil, requestBody(411, manualHeadSHA[:7]), 1, http.StatusBadRequest, "manual_approval_invalid"},
		{"head moved", func(env *manualApprovalEnv) {
			env.reviewer.set(reviewOf(411, manualOldSHA))
		}, requestBody(411, manualHeadSHA), 1, http.StatusConflict, "manual_approval_head_moved"},
		{"already carried", func(env *manualApprovalEnv) {
			review := reviewOf(411, manualHeadSHA)
			review.Statuses[manualContext] = "success"
			env.reviewer.set(review)
		}, requestBody(411, manualHeadSHA), 1, http.StatusConflict, "manual_approval_already_approved"},
		{"closed", func(env *manualApprovalEnv) {
			review := reviewOf(411, manualHeadSHA)
			review.State = "closed"
			env.reviewer.set(review)
		}, requestBody(411, manualHeadSHA), 1, http.StatusConflict, "manual_approval_closed"},
		{"no longer required", func(env *manualApprovalEnv) {
			review := reviewOf(411, manualHeadSHA)
			review.Required = nil
			env.reviewer.set(review)
		}, requestBody(411, manualHeadSHA), 1, http.StatusConflict, "manual_approval_not_required"},
		{"pinned to another app", func(env *manualApprovalEnv) {
			review := reviewOf(411, manualHeadSHA)
			review.Required[0].IntegrationID = &appID
			env.reviewer.set(review)
		}, requestBody(411, manualHeadSHA), 1, http.StatusConflict, "manual_approval_pinned_integration"},
		{"unreadable", func(env *manualApprovalEnv) {
			env.reviewer.fail("dlddu", "pocket-aide", 411, errors.New("timeout"))
		}, requestBody(411, manualHeadSHA), 1, http.StatusServiceUnavailable, "manual_approval_unreadable"},
		{"forbidden", func(env *manualApprovalEnv) {
			env.reviewer.fail("dlddu", "pocket-aide", 411, &commitstatus.APIError{Status: http.StatusForbidden})
		}, requestBody(411, manualHeadSHA), 1, http.StatusServiceUnavailable, "manual_approval_forbidden"},
	}
	for _, tc := range cases {
		for _, verb := range []string{"approve", "reject"} {
			t.Run(tc.name+"/"+verb, func(t *testing.T) {
				env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
				id := fileManualApproval(t, env)
				if tc.prepare != nil {
					tc.prepare(env)
				}
				code, out := decideManualApproval(t, env, verb, id, tc.body, tc.user)
				if code < 400 || (tc.user == 1 && (code != tc.status || out.Code != tc.code)) {
					t.Errorf("%s = %d %s, want %d %s", verb, code, out.Code, tc.status, tc.code)
				}
				if got := requestStatus(t, env, id); got != "PENDING" {
					t.Errorf("request = %s, want it left pending", got)
				}
				if got := env.writes.all(); len(got) != 0 {
					t.Errorf("writes = %+v, want none", got)
				}
			})
		}
	}
}

func TestManualApprovalDecisionLandsOnceAgainstTheInbox(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		codes = map[int]int{}
	)
	for i := 0; i < 6; i++ {
		path, body := "/api/chat/tasks/t1/manual-approval-requests/"+id+"/approve", requestBody(411, manualHeadSHA)
		if i%2 == 1 {
			path, body = "/api/commit-status-requests/"+id+"/approve", map[string]any{}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := chatDo(t, env.router, http.MethodPost, path, body, 1)
			mu.Lock()
			defer mu.Unlock()
			codes[rec.Code]++
		}()
	}
	wg.Wait()
	if codes[http.StatusOK] != 1 || codes[http.StatusConflict] != 5 {
		t.Errorf("codes = %v, want one decision and five conflicts", codes)
	}
	if got := env.writes.all(); len(got) != 1 {
		t.Errorf("writes = %d, want 1", len(got))
	}

	// A retry of a press whose answer was lost learns the outcome.
	code, out := decideManualApproval(t, env, "reject", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusConflict || out.Code != "manual_approval_already_decided" || out.Request.Status != "APPROVED" {
		t.Errorf("late reject = %d %s %s, want the approval that already stands", code, out.Code, out.Request.Status)
	}
}

func TestManualApprovalDecisionKeepsAFailedWritePending(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)
	env.writes.err = errors.New("GitHub answered 500")

	code, out := decideManualApproval(t, env, "approve", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusBadGateway || out.Code != "manual_approval_write_failed" || out.Request.Status != "PENDING" {
		t.Fatalf("failed write = %d %s %s", code, out.Code, out.Request.Status)
	}
	for _, target := range readManualDecisions(t, env, 1).Targets {
		if target.Number != 411 {
			continue
		}
		got := target.Contexts[0].Requests
		if len(got) != 1 || !got[0].Decidable || got[0].LastError == "" {
			t.Errorf("requests = %+v, want it decidable again with the failure", got)
		}
	}
	env.writes.err = nil
	if code, _ := decideManualApproval(t, env, "approve", id, requestBody(411, manualHeadSHA), 1); code != http.StatusOK {
		t.Errorf("retry = %d, want it approved", code)
	}
}

func TestManualApprovalTellsAForbiddenReadFromAFailedOne(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.fail("dlddu", "pocket-aide", 411, &commitstatus.APIError{Status: http.StatusNotFound})
	env.reviewer.fail("dlddu", "pocket-aide", 412, errors.New("timeout"))

	want := map[int]string{411: "forbidden", 412: "unreadable"}
	for _, target := range readManualDecisions(t, env, 1).Targets {
		if target.ErrorCode != want[target.Number] || target.Error == "" {
			t.Errorf("#%d = %q %q, want %q", target.Number, target.ErrorCode, target.Error, want[target.Number])
		}
	}
}
