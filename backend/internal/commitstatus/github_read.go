package commitstatus

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// PullRequestReview is what one pull request's head needs from a person right
// now, as GitHub states it: which commit is the head, which status contexts the
// base branch requires on it, and which of them the commit already carries.
//
// Everything here is read, never inferred. HeadSHA is the full forty characters
// because a status is written to one commit and a short sha names a prefix; a
// screen that asked somebody to approve "abc1234" would be asking them to
// approve whatever that prefix resolves to later.
type PullRequestReview struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	// State is GitHub's own, and Merged is separate from it: a merged pull
	// request is closed, and a closed one that was never merged is a different
	// thing to tell somebody about.
	State   string `json:"state"`
	Merged  bool   `json:"merged"`
	HeadSHA string `json:"head_sha"`
	BaseRef string `json:"base_ref"`
	// Required are the status contexts the base branch's rules require on this
	// head, as the repository's rulesets state them.
	Required []RequiredContext `json:"required"`
	// Statuses is the newest state per context already on the head commit.
	// GitHub's combined status answers one entry per context, which is what
	// makes "already approved" readable without walking every write.
	Statuses map[string]string `json:"statuses"`
	// InstallationID is the App's installation the read went through, so a write that follows can skip the same lookup.
	InstallationID int64 `json:"-"`
}

// RequiredContext is one status context a branch rule requires.
//
// IntegrationID is the app GitHub pins that context to, when the rule pins one.
// It decides whether anybody else may write the status at all: a context pinned
// to another app cannot be satisfied by this one, so a request to write it would
// be a request that can never land.
type RequiredContext struct {
	Context       string `json:"context"`
	IntegrationID *int64 `json:"integration_id,omitempty"`
}

// StatusOf is the state already recorded for one context, or the empty string
// when the head carries none.
func (p PullRequestReview) StatusOf(context string) string { return p.Statuses[context] }

// RequiredContextOf is the rule for one context, when the base branch requires it.
func (p PullRequestReview) RequiredContextOf(context string) (RequiredContext, bool) {
	for _, r := range p.Required {
		if r.Context == context {
			return r, true
		}
	}
	return RequiredContext{}, false
}

// Reviewer reads one pull request's head and the checks its base branch
// requires. It is an interface so a caller depends on "something that can say
// what this pull request needs" rather than on the GitHub App, and so a
// deployment without App credentials can answer that it cannot tell instead of
// guessing that nothing is needed.
type Reviewer interface {
	ReadPullRequest(ctx context.Context, owner, repo string, number int) (PullRequestReview, error)
	// ReadPullRequests answers the same for several pull requests of one
	// repository, one entry per distinct number. One that cannot be read
	// carries its own error and leaves the others standing.
	ReadPullRequests(ctx context.Context, owner, repo string, numbers []int) map[int]PullRequestRead
}

// PullRequestRead is one pull request's answer within a repository read.
type PullRequestRead struct {
	Review PullRequestReview
	Err    error
}

// readPermissions are the levels a read of one pull request needs. They are
// intersected with what the installation actually holds before a token is
// minted: asking for a permission the App was never granted is refused
// outright, which would turn a repository the App can read into one it reports
// as unreadable.
var readPermissions = map[string]string{
	"metadata":      "read",
	"pull_requests": "read",
	"statuses":      "read",
}

// ReadPullRequest answers what the pull request's head needs, with a token
// scoped to that one repository and to read access only.
func (a *App) ReadPullRequest(ctx context.Context, owner, repo string, number int) (PullRequestReview, error) {
	read := a.ReadPullRequests(ctx, owner, repo, []int{number})[number]
	return read.Review, read.Err
}

// ReadPullRequests reads several pull requests of one repository at once under
// one token.
//
// The caller bounds how many it names: each is read at the same time as the
// others and holds at most two GitHub calls open.
//
// The token is revoked when every read is done, as the write path does: an
// installation token lives an hour otherwise, and nothing here needs it again.
func (a *App) ReadPullRequests(ctx context.Context, owner, repo string, numbers []int) map[int]PullRequestRead {
	out := make(map[int]PullRequestRead, len(numbers))
	if len(numbers) == 0 {
		return out
	}
	repoPath := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	token, installationID, mintErr := a.mintReadToken(ctx, owner, repo, repoPath)
	if mintErr == nil {
		defer func() {
			_ = a.do(context.WithoutCancel(ctx), http.MethodDelete, "/installation/token", token, nil, nil)
		}()
	}

	reader := &repositoryReader{app: a, path: repoPath, token: token, rules: map[string]func() ([]RequiredContext, error){}}
	reads := make([]PullRequestRead, len(numbers))
	asked := map[int]bool{}
	var wg sync.WaitGroup
	for i, number := range numbers {
		if asked[number] {
			continue
		}
		asked[number] = true
		read := &reads[i]
		read.Review = PullRequestReview{Owner: owner, Repo: repo, Number: number, Statuses: map[string]string{}, InstallationID: installationID}
		if mintErr != nil {
			read.Err = mintErr
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			read.Err = reader.fill(ctx, &read.Review)
		}()
	}
	wg.Wait()
	for i, number := range numbers {
		if _, seen := out[number]; !seen {
			out[number] = reads[i]
		}
	}
	return out
}

func (a *App) mintReadToken(ctx context.Context, owner, repo, repoPath string) (token string, installationID int64, err error) {
	appToken, err := a.appJWT()
	if err != nil {
		return "", 0, err
	}
	var installation struct {
		ID          int64             `json:"id"`
		Permissions map[string]string `json:"permissions"`
	}
	if err := a.do(ctx, http.MethodGet, repoPath+"/installation", appToken, nil, &installation); err != nil {
		return "", 0, fmt.Errorf("find the app installation on %s/%s: %w", owner, repo, err)
	}
	var minted struct {
		Token string `json:"token"`
	}
	if err := a.do(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", installation.ID), appToken, map[string]any{
		"repositories": []string{repo},
		"permissions":  grantedReadPermissions(installation.Permissions),
	}, &minted); err != nil {
		return "", 0, fmt.Errorf("mint a read token: %w", err)
	}
	return minted.Token, installation.ID, nil
}

// repositoryReader is one repository read's token and the branch rules it has
// already asked for. It lives for one call, so no answer outlives the request
// it was read for.
type repositoryReader struct {
	app   *App
	path  string
	token string

	mu    sync.Mutex
	rules map[string]func() ([]RequiredContext, error)
}

func (r *repositoryReader) fill(ctx context.Context, out *PullRequestReview) error {
	var pull struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		State  string `json:"state"`
		Merged bool   `json:"merged"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := r.app.do(ctx, http.MethodGet, fmt.Sprintf("%s/pulls/%d", r.path, out.Number), r.token, nil, &pull); err != nil {
		return fmt.Errorf("read %s/%s#%d: %w", out.Owner, out.Repo, out.Number, err)
	}
	out.Title, out.State, out.Merged = strings.TrimSpace(pull.Title), pull.State, pull.Merged
	out.HeadSHA, out.BaseRef = strings.ToLower(strings.TrimSpace(pull.Head.SHA)), pull.Base.Ref

	var (
		wg        sync.WaitGroup
		statusErr error
	)
	if out.HeadSHA != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statusErr = r.readStatuses(ctx, out.HeadSHA, out.Statuses)
		}()
	}
	var rulesErr error
	if out.BaseRef != "" {
		var required []RequiredContext
		required, rulesErr = r.requiredOn(ctx, out.BaseRef)
		out.Required = append(out.Required, required...)
	}
	wg.Wait()
	if rulesErr != nil {
		return rulesErr
	}
	return statusErr
}

// requiredOn is the contexts the rules on one base branch require, read once
// however many of the pull requests share that branch.
//
// Classic branch protection is deliberately not read: it needs administration
// access, and this repository's gate is a ruleset (docs/review-policy.md). A
// deployment protected the other way reads as "nothing required", which is why
// the answer carries the contexts it found rather than a verdict of its own.
func (r *repositoryReader) requiredOn(ctx context.Context, baseRef string) ([]RequiredContext, error) {
	r.mu.Lock()
	read, ok := r.rules[baseRef]
	if !ok {
		read = sync.OnceValues(func() ([]RequiredContext, error) { return r.readRules(ctx, baseRef) })
		r.rules[baseRef] = read
	}
	r.mu.Unlock()
	return read()
}

func (r *repositoryReader) readRules(ctx context.Context, baseRef string) ([]RequiredContext, error) {
	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			RequiredStatusChecks []RequiredContext `json:"required_status_checks"`
		} `json:"parameters"`
	}
	if err := r.app.do(ctx, http.MethodGet, r.path+"/rules/branches/"+url.PathEscape(baseRef), r.token, nil, &rules); err != nil {
		return nil, fmt.Errorf("read the rules on %s: %w", baseRef, err)
	}
	var out []RequiredContext
	for _, rule := range rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		for _, required := range rule.Parameters.RequiredStatusChecks {
			if required.Context = strings.TrimSpace(required.Context); required.Context != "" {
				out = append(out, required)
			}
		}
	}
	return out, nil
}

func (r *repositoryReader) readStatuses(ctx context.Context, sha string, into map[string]string) error {
	var combined struct {
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		} `json:"statuses"`
	}
	if err := r.app.do(ctx, http.MethodGet, r.path+"/commits/"+url.PathEscape(sha)+"/status", r.token, nil, &combined); err != nil {
		return fmt.Errorf("read the statuses on %s: %w", sha, err)
	}
	for _, s := range combined.Statuses {
		into[strings.TrimSpace(s.Context)] = s.State
	}
	return nil
}

// grantedReadPermissions is the read set this installation actually holds. A
// level the App has at `write` covers the `read` asked for here; one it does not
// have at all is left out, so the token is minted and the endpoint that needed
// it answers for itself.
func grantedReadPermissions(held map[string]string) map[string]string {
	out := map[string]string{}
	for name, want := range readPermissions {
		switch held[name] {
		case "read", "write", "admin":
			out[name] = want
		}
	}
	return out
}
