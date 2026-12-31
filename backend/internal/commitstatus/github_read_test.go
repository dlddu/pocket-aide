package commitstatus

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const readRepoPath = "/repos/dlddu/pocket-aide"

func readSHA(number int) string { return fmt.Sprintf("%040x", number) }

// readGitHub answers for open pull requests on main; override answers first.
func readGitHub(override func(w http.ResponseWriter, call githubCall) bool) func(http.ResponseWriter, githubCall) {
	return func(w http.ResponseWriter, call githubCall) {
		if override != nil && override(w, call) {
			return
		}
		var number int
		switch {
		case call.path == readRepoPath+"/installation":
			_, _ = w.Write([]byte(`{"id": 77, "permissions": {"metadata": "read", "pull_requests": "read", "statuses": "write"}}`))
		case strings.HasPrefix(call.path, readRepoPath+"/pulls/"):
			_, _ = fmt.Sscanf(call.path, readRepoPath+"/pulls/%d", &number)
			_, _ = fmt.Fprintf(w, `{"number": %d, "title": " PR %d ", "state": "open", "head": {"sha": %q}, "base": {"ref": "main"}}`,
				number, number, readSHA(number))
		case strings.HasPrefix(call.path, readRepoPath+"/rules/branches/"):
			_, _ = w.Write([]byte(`[{"type": "pull_request"}, {"type": "required_status_checks", "parameters": {"required_status_checks": [
				{"context": "ci-success", "integration_id": 15368}, {"context": "review/manual-approval"}]}}]`))
		case strings.HasSuffix(call.path, "/status"):
			_, _ = fmt.Fprintf(w, `{"statuses": [{"context": "seen-on", "state": %q}]}`, strings.Split(call.path, "/")[5])
		default:
			happyGitHub(w, call)
		}
	}
}

func countCalls(calls []githubCall, method, part string) int {
	n := 0
	for _, c := range calls {
		if c.method == method && strings.Contains(c.path, part) {
			n++
		}
	}
	return n
}

func TestReadPullRequestsSharesOneTokenAndOneRuleRead(t *testing.T) {
	app, _, calls := newTestApp(t, readGitHub(nil))
	reads := app.ReadPullRequests(t.Context(), "dlddu", "pocket-aide", []int{3, 1, 2, 3})
	if len(reads) != 3 {
		t.Fatalf("reads = %+v, want one per distinct pull request", reads)
	}
	for number := 1; number <= 3; number++ {
		got := reads[number]
		if got.Err != nil {
			t.Fatalf("#%d: %v", number, got.Err)
		}
		r := got.Review
		if r.Number != number || r.Title != fmt.Sprintf("PR %d", number) || r.State != "open" || r.BaseRef != "main" ||
			r.HeadSHA != readSHA(number) || r.StatusOf("seen-on") != readSHA(number) {
			t.Errorf("#%d answered with another pull request's facts: %+v", number, r)
		}
		if len(r.Required) != 2 || r.Required[0].IntegrationID == nil || r.Required[1].Context != "review/manual-approval" {
			t.Errorf("#%d required = %+v", number, r.Required)
		}
	}
	got := calls()
	for _, want := range []struct {
		method, part string
		n            int
	}{
		{"GET", "/installation", 1}, {"POST", "/access_tokens", 1}, {"DELETE", "/installation/token", 1},
		{"GET", "/rules/branches/main", 1}, {"GET", "/pulls/", 3}, {"GET", "/commits/", 3},
	} {
		if n := countCalls(got, want.method, want.part); n != want.n {
			t.Errorf("%s %s called %d times, want %d", want.method, want.part, n, want.n)
		}
	}
	if got[len(got)-1].method != http.MethodDelete {
		t.Errorf("the token must be revoked after every read, last call was %+v", got[len(got)-1])
	}
	if fmt.Sprint(got[1].body) != "map[permissions:map[metadata:read pull_requests:read statuses:read] repositories:[pocket-aide]]" {
		t.Errorf("mint body = %v, want this repository and read access only", got[1].body)
	}
}

func TestReadPullRequestsOverlapsThePullRequests(t *testing.T) {
	var arrived sync.WaitGroup
	arrived.Add(3)
	app, _, _ := newTestApp(t, readGitHub(func(w http.ResponseWriter, call githubCall) bool {
		if strings.Contains(call.path, "/pulls/") {
			arrived.Done()
			all := make(chan struct{})
			go func() { arrived.Wait(); close(all) }()
			select {
			case <-all:
			case <-time.After(5 * time.Second):
				w.WriteHeader(http.StatusGatewayTimeout)
				return true
			}
		}
		return false
	}))
	for number, read := range app.ReadPullRequests(t.Context(), "dlddu", "pocket-aide", []int{1, 2, 3}) {
		if read.Err != nil {
			t.Errorf("#%d waited for the others: %v", number, read.Err)
		}
	}
}

func TestReadPullRequestsKeepsAFailureToItsOwnPullRequest(t *testing.T) {
	for _, part := range []string{"/pulls/2", "/commits/" + readSHA(2)} {
		t.Run(part, func(t *testing.T) {
			app, _, calls := newTestApp(t, readGitHub(func(w http.ResponseWriter, call githubCall) bool {
				if !strings.Contains(call.path, part) {
					return false
				}
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"message": "Resource not accessible by integration"}`))
				return true
			}))
			reads := app.ReadPullRequests(t.Context(), "dlddu", "pocket-aide", []int{1, 2, 3})
			if err := reads[2].Err; err == nil || !strings.Contains(err.Error(), "403") {
				t.Errorf("#2 err = %v, want GitHub's 403", err)
			}
			if reads[1].Err != nil || reads[3].Err != nil {
				t.Errorf("the others must still be answered: %v, %v", reads[1].Err, reads[3].Err)
			}
			if n := countCalls(calls(), "DELETE", "/installation/token"); n != 1 {
				t.Errorf("revoked %d times, want 1", n)
			}
		})
	}
}

func TestReadPullRequestsReportsASharedFailureOnEach(t *testing.T) {
	for _, tc := range []struct {
		name, part, want string
		revoked          int
	}{
		{"the installation", "/installation", "find the app installation", 0},
		{"the token", "/access_tokens", "mint a read token", 0},
		{"the rules", "/rules/", "read the rules on main", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, calls := newTestApp(t, readGitHub(func(w http.ResponseWriter, call githubCall) bool {
				if call.method == http.MethodDelete || !strings.Contains(call.path, tc.part) {
					return false
				}
				w.WriteHeader(http.StatusInternalServerError)
				return true
			}))
			for _, number := range []int{1, 2} {
				read := app.ReadPullRequests(t.Context(), "dlddu", "pocket-aide", []int{1, 2})[number]
				if read.Err == nil || !strings.Contains(read.Err.Error(), tc.want) {
					t.Errorf("#%d err = %v, want %q", number, read.Err, tc.want)
				}
			}
			if n := countCalls(calls(), "DELETE", "/installation/token"); n != 2*tc.revoked {
				t.Errorf("revoked %d times over two reads, want %d", n, 2*tc.revoked)
			}
		})
	}
}

func TestReadPullRequestsStopsWithTheRequestAndStillRevokes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	app, _, calls := newTestApp(t, readGitHub(func(_ http.ResponseWriter, call githubCall) bool {
		if !strings.Contains(call.path, "/pulls/") {
			return false
		}
		cancel()
		<-release
		return true
	}))
	done := make(chan map[int]PullRequestRead, 1)
	go func() { done <- app.ReadPullRequests(ctx, "dlddu", "pocket-aide", []int{1, 2}) }()
	select {
	case reads := <-done:
		for number, read := range reads {
			if !errors.Is(read.Err, context.Canceled) {
				t.Errorf("#%d err = %v, want the cancellation", number, read.Err)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the reads outlived the request that asked for them")
	}
	if !slices.ContainsFunc(calls(), func(c githubCall) bool {
		return c.method == http.MethodDelete && c.auth == "Bearer ghs_scoped"
	}) {
		t.Error("the token was not revoked after the request was cancelled")
	}
}
