package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

// GitHubActionsIssuer signs the tokens GitHub Actions jobs present.
const GitHubActionsIssuer = "https://token.actions.githubusercontent.com"

// ReleasePublisherAudience is the audience a job asks for when it publishes an app release.
const ReleasePublisherAudience = "pocket-aide-app-release"

const (
	releaseRepository = "dlddu/pocket-aide"
	releaseRef        = "refs/heads/main"
	releaseWorkflow   = releaseRepository + "/.github/workflows/android-distribute.yml@" + releaseRef
)

// ReleaseBuild names the workflow run behind a verified publish request.
type ReleaseBuild struct {
	CommitSHA string
	RunID     string
}

type releaseClaims struct {
	Repository     string `json:"repository"`
	Ref            string `json:"ref"`
	JobWorkflowRef string `json:"job_workflow_ref"`
	SHA            string `json:"sha"`
	RunID          string `json:"run_id"`
}

func (c releaseClaims) check() error {
	switch {
	case c.Repository != releaseRepository:
		return errors.New("token is for another repository")
	case c.Ref != releaseRef:
		return errors.New("token is not for the main branch")
	case c.JobWorkflowRef != releaseWorkflow:
		return errors.New("token is for another workflow")
	case c.SHA == "" || c.RunID == "":
		return errors.New("token names no build")
	}
	return nil
}

// ReleasePublisher accepts only this repository's distribution workflow running on main.
type ReleasePublisher struct{ verifier *oidc.IDTokenVerifier }

// NewReleasePublisher verifies against keys; it makes no request until the first token arrives.
func NewReleasePublisher(keys oidc.KeySet) *ReleasePublisher {
	return &ReleasePublisher{verifier: oidc.NewVerifier(GitHubActionsIssuer, keys, &oidc.Config{ClientID: ReleasePublisherAudience})}
}

// GitHubActionsKeys fetches GitHub's signing keys on demand.
func GitHubActionsKeys(ctx context.Context) oidc.KeySet {
	return oidc.NewRemoteKeySet(ctx, GitHubActionsIssuer+"/.well-known/jwks")
}

// Authenticate returns the build that signed the request.
func (p *ReleasePublisher) Authenticate(r *http.Request) (ReleaseBuild, error) {
	raw, err := bearerToken(r)
	if err != nil {
		return ReleaseBuild{}, err
	}
	token, err := p.verifier.Verify(r.Context(), strings.TrimSpace(raw))
	if err != nil {
		return ReleaseBuild{}, fmt.Errorf("invalid token: %w", err)
	}
	var claims releaseClaims
	if err := token.Claims(&claims); err != nil {
		return ReleaseBuild{}, fmt.Errorf("unreadable claims: %w", err)
	}
	if err := claims.check(); err != nil {
		return ReleaseBuild{}, err
	}
	return ReleaseBuild{CommitSHA: claims.SHA, RunID: claims.RunID}, nil
}
