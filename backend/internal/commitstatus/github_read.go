package commitstatus

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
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
//
// The token is revoked when the read is done, as the write path does: an
// installation token lives an hour otherwise, and nothing here needs it again.
func (a *App) ReadPullRequest(ctx context.Context, owner, repo string, number int) (PullRequestReview, error) {
	out := PullRequestReview{Owner: owner, Repo: repo, Number: number, Statuses: map[string]string{}}
	appToken, err := a.appJWT()
	if err != nil {
		return out, err
	}
	repoPath := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)

	var installation struct {
		ID          int64             `json:"id"`
		Permissions map[string]string `json:"permissions"`
	}
	if err := a.do(ctx, http.MethodGet, repoPath+"/installation", appToken, nil, &installation); err != nil {
		return out, fmt.Errorf("find the app installation on %s/%s: %w", owner, repo, err)
	}

	var minted struct {
		Token string `json:"token"`
	}
	if err := a.do(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", installation.ID), appToken, map[string]any{
		"repositories": []string{repo},
		"permissions":  grantedReadPermissions(installation.Permissions),
	}, &minted); err != nil {
		return out, fmt.Errorf("mint a read token: %w", err)
	}
	defer func() {
		_ = a.do(context.WithoutCancel(ctx), http.MethodDelete, "/installation/token", minted.Token, nil, nil)
	}()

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
	if err := a.do(ctx, http.MethodGet, fmt.Sprintf("%s/pulls/%d", repoPath, number), minted.Token, nil, &pull); err != nil {
		return out, fmt.Errorf("read %s/%s#%d: %w", owner, repo, number, err)
	}
	out.Title, out.State, out.Merged = strings.TrimSpace(pull.Title), pull.State, pull.Merged
	out.HeadSHA, out.BaseRef = strings.ToLower(strings.TrimSpace(pull.Head.SHA)), pull.Base.Ref

	// The rules that apply to the base branch, which is where a required status
	// check is decided. Classic branch protection is deliberately not read: it
	// needs administration access, and this repository's gate is a ruleset
	// (docs/review-policy.md). A deployment protected the other way reads as
	// "nothing required", which is why the answer carries the contexts it found
	// rather than a verdict of its own.
	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			RequiredStatusChecks []RequiredContext `json:"required_status_checks"`
		} `json:"parameters"`
	}
	if out.BaseRef != "" {
		if err := a.do(ctx, http.MethodGet, repoPath+"/rules/branches/"+url.PathEscape(out.BaseRef), minted.Token, nil, &rules); err != nil {
			return out, fmt.Errorf("read the rules on %s: %w", out.BaseRef, err)
		}
	}
	for _, rule := range rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		for _, required := range rule.Parameters.RequiredStatusChecks {
			if required.Context = strings.TrimSpace(required.Context); required.Context != "" {
				out.Required = append(out.Required, required)
			}
		}
	}

	if out.HeadSHA != "" {
		var combined struct {
			Statuses []struct {
				Context string `json:"context"`
				State   string `json:"state"`
			} `json:"statuses"`
		}
		if err := a.do(ctx, http.MethodGet, repoPath+"/commits/"+url.PathEscape(out.HeadSHA)+"/status", minted.Token, nil, &combined); err != nil {
			return out, fmt.Errorf("read the statuses on %s: %w", out.HeadSHA, err)
		}
		for _, s := range combined.Statuses {
			out.Statuses[strings.TrimSpace(s.Context)] = s.State
		}
	}
	return out, nil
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
