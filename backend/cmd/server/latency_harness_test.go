//go:build latency

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/oidcmock"
)

const (
	latencyClientID    = "latency-client"
	latencyAudience    = "latency-audience"
	latencyRedirectURI = "pocketaide://latency"
	latencyFCMProject  = "latency-project"
)

type boundaryCall struct {
	Boundary string
	Method   string
	Path     string
	Status   int
	Latency  time.Duration
	Start    time.Time
	End      time.Time
}

type recorder struct {
	mu         sync.Mutex
	calls      []boundaryCall
	unexpected []string
}

func (r *recorder) add(c boundaryCall) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *recorder) reject(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unexpected = append(r.unexpected, fmt.Sprintf(format, args...))
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls, r.unexpected = nil, nil
}

func (r *recorder) snapshot() ([]boundaryCall, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]boundaryCall{}, r.calls...), append([]string{}, r.unexpected...)
}

func (r *recorder) serve(boundary string, latency func(*http.Request) time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		start, wait := time.Now(), latency(req)
		answer := httptest.NewRecorder()
		next.ServeHTTP(answer, req)
		time.Sleep(time.Until(start.Add(wait)))
		// Recorded before the first byte goes out: the server under test may answer
		// its own caller, and the measurement be read, as soon as it has this response.
		r.add(boundaryCall{
			Boundary: boundary, Method: req.Method, Path: req.URL.RequestURI(), Status: answer.Code,
			Latency: wait, Start: start, End: time.Now(),
		})
		for k, v := range answer.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(answer.Code)
		_, _ = w.Write(answer.Body.Bytes())
	})
}

type harness struct {
	base     string
	client   *http.Client
	conn     *sql.DB
	rec      *recorder
	oidc     *oidcmock.Server
	github   *githubFake
	platform *platformFake
	fcm      *fcmFake
	imap     *imapFake
	mailKey  string
	routes   chi.Routes
	worlds   int
}

func startBoundary(t *testing.T, rec *recorder, name string, latency func(*http.Request) time.Duration, h http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(rec.serve(name, latency, h))
	t.Cleanup(srv.Close)
	return srv.URL
}

func fixedLatency(d time.Duration) func(*http.Request) time.Duration {
	return func(*http.Request) time.Duration { return d }
}

func startHarness(t *testing.T) *harness {
	t.Helper()
	rec := &recorder{}
	h := &harness{rec: rec, github: newGitHubFake(rec), platform: newPlatformFake(rec), fcm: newFCMFake(rec)}

	oidc, err := oidcmock.New(oidcmock.Options{ClientID: latencyClientID, Audience: latencyAudience})
	if err != nil {
		t.Fatalf("oidc mock: %v", err)
	}
	h.oidc = oidc
	issuer := startBoundary(t, rec, "oidc", fixedLatency(oidcLatency), oidc.Handler())
	oidc.SetIssuer(issuer)
	githubURL := startBoundary(t, rec, "github", githubLatency, h.github)
	platformURL := startBoundary(t, rec, "session-platform", fixedLatency(platformLatency), h.platform)
	fcmURL := startBoundary(t, rec, "fcm", fixedLatency(fcmLatency), h.fcm)

	authority := testAuthority()
	h.imap = startIMAPFake(t, rec, authority.leaf)
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, authority.pem, 0o600); err != nil {
		t.Fatal(err)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	account, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": latencyFCMProject, "client_email": "latency@example.com",
		"private_key": keyPEM, "token_uri": fcmURL + "/token",
	})
	h.mailKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	dbPath := filepath.Join(t.TempDir(), "latency.db")
	port := freePort(t)

	for name, value := range map[string]string{
		"PORT": strconv.Itoa(port), "DATABASE_PATH": dbPath,
		"OIDC_ISSUER": issuer, "OIDC_AUDIENCE": latencyAudience,
		"OIDC_CLIENT_ID": latencyClientID, "OIDC_REDIRECT_URI": latencyRedirectURI,
		"SESSION_PLATFORM_URL":     platformURL,
		"FCM_SERVICE_ACCOUNT_JSON": string(account), "FCM_HOST": fcmURL,
		"MAIL_ENCRYPTION_KEY": h.mailKey, "MAIL_ENCRYPTION_KEY_VERSION": "1",
		"GITHUB_APP_CLIENT_ID": "latency-app", "GITHUB_APP_PRIVATE_KEY": keyPEM, "GITHUB_API_URL": githubURL,
		"SSL_CERT_FILE": caPath,
		"SQS_QUEUE_URL": "", "K8S_CALLER_AUTH": "",
		"CHAT_SESSION_PLATFORM_SERVICE_ACCOUNT": "", "SESSIONS_SESSION_PLATFORM_SERVICE_ACCOUNT": "",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "",
		// Loopback bypasses the proxy, so only a call that escaped the fakes reaches
		// this closed port — and fails instead of leaving the machine.
		"HTTP_PROXY": "http://127.0.0.1:9", "HTTPS_PROXY": "http://127.0.0.1:9", "NO_PROXY": "",
	} {
		t.Setenv(name, value)
	}

	h.base = "http://127.0.0.1:" + strconv.Itoa(port)
	h.client = &http.Client{Timeout: 2 * time.Minute, Transport: &http.Transport{}}
	h.runServer(t)

	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open the server's database for seeding: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	h.conn = conn

	warm := h.newWorld(t)
	if got := h.send(t, warm.get("/api/me")); got.Status != http.StatusOK {
		t.Fatalf("warm-up GET /api/me = %d %s", got.Status, got.Body)
	}
	return h
}

// runServer runs the real main. The router it builds is a local variable, so it
// is taken from the one place main lets a package variable in: chi's request
// logger, which runs inside the router and sees it as RouteContext.Routes.
func (h *harness) runServer(t *testing.T) {
	t.Helper()
	routes := make(chan chi.Routes, 1)
	original := middleware.DefaultLogger
	middleware.DefaultLogger = func(next http.Handler) http.Handler {
		logged := middleware.RequestLogger(&middleware.DefaultLogFormatter{Logger: log.New(io.Discard, "", 0)})(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case routes <- chi.RouteContext(r.Context()).Routes:
			default:
			}
			logged.ServeHTTP(w, r)
		})
	}
	// main stops on SIGTERM; holding the signal here too keeps it from killing the
	// test binary if it lands outside main's own handler.
	held := make(chan os.Signal, 1)
	signal.Notify(held, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		defer close(done)
		main()
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("the server did not stop on SIGTERM")
		}
		signal.Stop(held)
		middleware.DefaultLogger = original
	})

	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := h.client.Get(h.base + "/api/auth/config")
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server did not start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.routes = <-routes
}

type apiRequest struct {
	Method      string
	Path        string
	Bearer      string
	ContentType string
	Body        []byte
}

type apiResponse struct {
	Status int
	Body   []byte
	Start  time.Time
	End    time.Time
}

func (h *harness) send(t *testing.T, in apiRequest) apiResponse {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), in.Method, h.base+in.Path, bytes.NewReader(in.Body))
	if err != nil {
		t.Fatal(err)
	}
	if in.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+in.Bearer)
	}
	if in.ContentType != "" {
		req.Header.Set("Content-Type", in.ContentType)
	}
	start := time.Now()
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", in.Method, in.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: read the response: %v", in.Method, in.Path, err)
	}
	return apiResponse{Status: resp.StatusCode, Body: body, Start: start, End: time.Now()}
}

func registeredRoutes(t *testing.T, routes chi.Routes) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	if err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func routeOf(routes chi.Routes, in apiRequest) string {
	path, _, _ := strings.Cut(in.Path, "?")
	rctx := chi.NewRouteContext()
	if !routes.Match(rctx, in.Method, path) {
		return ""
	}
	return in.Method + " " + rctx.RoutePattern()
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

type authority struct {
	pem  []byte
	leaf tls.Certificate
}

// testAuthority is one per process because crypto/x509 reads SSL_CERT_FILE once:
// under -count=N a second authority would never be trusted.
var testAuthority = sync.OnceValue(func() authority {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "pocket-aide latency test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	return authority{
		pem:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		leaf: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
	}
})

func (r apiResponse) decode(v any) error { return json.Unmarshal(r.Body, v) }
