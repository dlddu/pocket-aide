package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// readsPlatform answers the picker's reads and records which were open at once.
// answer decides a receipt's status and body; a nil answer says it is done.
type readsPlatform struct {
	mu      sync.Mutex
	open    int
	most    int
	paths   []string
	answer  func(ctx context.Context, ticket string) (int, string, error)
	monitor func(ctx context.Context) (int, string, error)
}

func (p *readsPlatform) Upload(context.Context, string, io.Reader) (int, []byte, error) {
	return http.StatusNotImplemented, nil, nil
}

func (p *readsPlatform) Do(ctx context.Context, _, path string, body []byte) (int, []byte, error) {
	p.mu.Lock()
	p.paths = append(p.paths, path)
	p.mu.Unlock()
	switch {
	case strings.HasSuffix(path, "/read"):
		var in struct {
			Ticket string `json:"ticket"`
		}
		_ = json.Unmarshal(body, &in)
		p.mu.Lock()
		p.open++
		p.most = max(p.most, p.open)
		p.mu.Unlock()
		defer func() {
			p.mu.Lock()
			p.open--
			p.mu.Unlock()
		}()
		if p.answer == nil {
			return http.StatusOK, []byte(`{"turn":{"state":"done"}}`), nil
		}
		status, raw, err := p.answer(ctx, in.Ticket)
		return status, []byte(raw), err
	case strings.HasSuffix(path, "/work/monitor"):
		if p.monitor != nil {
			status, raw, err := p.monitor(ctx)
			return status, []byte(raw), err
		}
		return http.StatusOK, []byte(`{"paired":true,"lane":{"observed":true,"epoch":"run"},"activity":{"observed":true,"turns":[
			{"ticket":"h1","state":"done","seq":1,"status":"ok","ended_at":"2026-12-23T11:00:00Z"},
			{"ticket":"h2","state":"running","seq":2}]}}`), nil
	default:
		return http.StatusOK, []byte(`{"id":"s1","state":"active"}`), nil
	}
}

func (p *readsPlatform) asked(suffix string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, path := range p.paths {
		if strings.HasSuffix(path, suffix) {
			n++
		}
	}
	return n
}

// newReadsEngine stores six requests whose receipts are t1..t6, t6 the newest.
func newReadsEngine(t *testing.T, platform *readsPlatform) *chat.Engine {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1')`); err != nil {
		t.Fatal(err)
	}
	store := chat.New(conn)
	conv, err := store.Conversation(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPlatform(t.Context(), 1, conv.ID, "s1", 0); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 6; i++ {
		if _, err := store.AppendRequest(t.Context(), 1, conv.ID, fmt.Sprintf("요청 %d", i), fmt.Sprintf("t%d", i), i); err != nil {
			t.Fatal(err)
		}
	}
	engine := chat.NewEngine(store, platform, nil)
	t.Cleanup(engine.Wait)
	return engine
}

func TestRequestsOverlapWithinABoundAndKeepTheirOrder(t *testing.T) {
	var arrived sync.WaitGroup
	arrived.Add(4)
	platform := &readsPlatform{answer: func(_ context.Context, ticket string) (int, string, error) {
		if ticket > "t2" { // the first four asked about, newest first
			arrived.Done()
			all := make(chan struct{})
			go func() { arrived.Wait(); close(all) }()
			select {
			case <-all:
			case <-time.After(5 * time.Second):
				t.Error("the reads did not overlap")
			}
		}
		time.Sleep(time.Duration(ticket[1]-'0') * 5 * time.Millisecond) // the newest answers last
		switch ticket {
		case "t6":
			return http.StatusOK, `{"turn":{"state":"running","seq":60}}`, nil
		case "t5":
			return http.StatusBadGateway, `{}`, nil
		}
		return http.StatusOK, `{"turn":{"state":"done","endStatus":"ok"}}`, nil
	}}
	list, err := newReadsEngine(t, platform).Requests(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if platform.most != 4 {
		t.Errorf("%d reads were open at once, want 4", platform.most)
	}
	want := []struct {
		content, lane, state string
		seq                  int
	}{
		{"요청 6", "parent", "running", 60}, {"요청 5", "parent", chat.RequestUnknown, 5}, {"요청 4", "parent", "done", 4},
		{"요청 3", "parent", "done", 3}, {"요청 2", "parent", "done", 2}, {"요청 1", "parent", "done", 1},
		{"", "monitor", "running", 2}, {"", "monitor", "done", 1},
	}
	if len(list.Requests) != len(want) {
		t.Fatalf("requests = %+v, want %d", list.Requests, len(want))
	}
	for i, w := range want {
		if got := list.Requests[i]; got.Content != w.content || got.Lane != w.lane || got.State != w.state || got.Seq != w.seq {
			t.Errorf("requests[%d] = %+v, want %+v", i, got, w)
		}
	}
	if list.Running != 2 || list.HandedOver != 2 || !list.MonitorObserved || list.Examined != 8 {
		t.Errorf("counts = %+v", list)
	}
	if platform.asked("/read") != 6 || platform.asked("/work/monitor") != 1 || platform.asked("/work/monitor/round") != 0 {
		t.Errorf("calls = %v, want six receipts, one monitor view and no round", platform.paths)
	}
}

func TestRequestsKeepTheParentsRowsWhenTheMonitorFails(t *testing.T) {
	platform := &readsPlatform{monitor: func(context.Context) (int, string, error) {
		return http.StatusBadGateway, `{}`, nil
	}}
	list, err := newReadsEngine(t, platform).Requests(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Requests) != 6 || list.MonitorObserved || list.HandedOver != 0 {
		t.Errorf("list = %+v, want six parent rows and an unobserved monitor", list)
	}
}

// The newest row's refusal arrives after an older row's different one. Reading
// them in turn would have stopped at the newest, so its answer is the one given.
func TestRequestsAnswerTheFirstRefusalInRowOrder(t *testing.T) {
	older := make(chan struct{})
	platform := &readsPlatform{
		answer: func(_ context.Context, ticket string) (int, string, error) {
			switch ticket {
			case "t6":
				<-older
				time.Sleep(10 * time.Millisecond)
				return http.StatusConflict, `{}`, nil
			case "t5":
				defer close(older)
				return http.StatusNotImplemented, `{}`, nil
			}
			<-older
			time.Sleep(10 * time.Millisecond)
			return http.StatusOK, `{"turn":{"state":"done"}}`, nil
		},
		monitor: func(ctx context.Context) (int, string, error) {
			<-ctx.Done() // only being abandoned ends this read
			return 0, "", ctx.Err()
		},
	}
	engine := newReadsEngine(t, platform)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	list, err := engine.Requests(ctx, 1)
	if !errors.Is(err, chat.ErrStopUnavailable) || len(list.Requests) != 0 {
		t.Errorf("got %+v, %v; want no rows and ErrStopUnavailable", list, err)
	}
	if ctx.Err() != nil {
		t.Error("the monitor read was waited for instead of abandoned")
	}
	if n := platform.asked("/read"); n > 5 {
		t.Errorf("%d receipts were asked about after the session refused", n)
	}
}

func TestRequestsEndWithTheirCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	wait := func(ctx context.Context) (int, string, error) {
		cancel()
		<-ctx.Done()
		return 0, "", ctx.Err()
	}
	platform := &readsPlatform{
		answer:  func(ctx context.Context, _ string) (int, string, error) { return wait(ctx) },
		monitor: wait,
	}
	engine := newReadsEngine(t, platform)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = engine.Requests(ctx, 1) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the reads outlived their caller")
	}
	platform.mu.Lock()
	defer platform.mu.Unlock()
	if platform.open != 0 {
		t.Errorf("%d reads are still open", platform.open)
	}
}
