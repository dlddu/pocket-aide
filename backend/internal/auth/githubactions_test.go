package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

func TestReleasePublisherAcceptsOnlyTheDistributionWorkflowOnMain(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	publisher := NewReleasePublisher(&oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Public()}})
	good := func() jwt.MapClaims {
		return jwt.MapClaims{
			"iss": GitHubActionsIssuer, "aud": ReleasePublisherAudience, "exp": time.Now().Add(time.Minute).Unix(),
			"repository": "dlddu/pocket-aide", "ref": "refs/heads/main", "sha": "abc", "run_id": "7",
			"job_workflow_ref": "dlddu/pocket-aide/.github/workflows/android-distribute.yml@refs/heads/main",
		}
	}
	cases := []struct {
		name   string
		signer *rsa.PrivateKey
		change map[string]any
		want   bool
	}{
		{"main distribution", key, nil, true},
		{"another signer", other, nil, false},
		{"another repository", key, map[string]any{"repository": "dlddu/other"}, false},
		{"pull request ref", key, map[string]any{"ref": "refs/pull/9/merge"}, false},
		{"another workflow", key, map[string]any{"job_workflow_ref": "dlddu/pocket-aide/.github/workflows/ci.yml@refs/heads/main"}, false},
		{"another audience", key, map[string]any{"aud": "sts.amazonaws.com"}, false},
		{"another issuer", key, map[string]any{"iss": "https://example.com"}, false},
		{"expired", key, map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}, false},
		{"no build", key, map[string]any{"sha": ""}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims := good()
			for k, v := range tc.change {
				claims[k] = v
			}
			raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(tc.signer)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/", nil)
			r.Header.Set("Authorization", "Bearer "+raw)
			build, err := publisher.Authenticate(r)
			if (err == nil) != tc.want {
				t.Fatalf("err = %v, want accepted=%v", err, tc.want)
			}
			if tc.want && (build.CommitSHA != "abc" || build.RunID != "7") {
				t.Fatalf("build = %+v", build)
			}
		})
	}
	if _, err := publisher.Authenticate(httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/", nil)); err == nil {
		t.Fatal("a request without a token was accepted")
	}
}
