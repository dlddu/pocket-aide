package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// The picker and the outcome as the app decodes them. Declared here rather than
// reused from the chat package so a field quietly leaving the response is a
// failing test rather than a shared struct change — and so the receipt's
// absence from both is asserted by a type that has no field for it.
type stopRequestsBody struct {
	Requests []struct {
		MessageID int64  `json:"message_id"`
		Content   string `json:"content"`
		State     string `json:"state"`
		Seq       int    `json:"seq"`
		EndStatus string `json:"end_status"`
		Stoppable bool   `json:"stoppable"`
	} `json:"requests"`
	Running   int    `json:"running"`
	Queued    int    `json:"queued"`
	Examined  int    `json:"examined"`
	Bound     int    `json:"bound"`
	Truncated bool   `json:"truncated"`
	Code      string `json:"code"`
}

type stopOutcomeBody struct {
	MessageID int64  `json:"message_id"`
	Delivery  string `json:"delivery"`
	Reason    string `json:"reason"`
	Ended     bool   `json:"ended"`
	EndStatus string `json:"end_status"`
	Target    *struct {
		MessageID int64  `json:"message_id"`
		State     string `json:"state"`
		EndStatus string `json:"end_status"`
		Stoppable bool   `json:"stoppable"`
	} `json:"target"`
	Message *struct {
		ID      int64  `json:"id"`
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Code string `json:"code"`
}

func getStopRequests(t *testing.T, router http.Handler, userID int64) (int, stopRequestsBody) {
	t.Helper()
	rec := chatDo(t, router, http.MethodGet, "/api/chat/requests", nil, userID)
	var out stopRequestsBody
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Body.String(), "{") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func postStop(
	t *testing.T, router http.Handler, userID, messageID int64, intentID, text string,
) (int, stopOutcomeBody) {
	t.Helper()
	rec := chatDo(t, router, http.MethodPost,
		fmt.Sprintf("/api/chat/requests/%d/stop", messageID),
		map[string]string{"id": intentID, "text": text}, userID)
	var out stopOutcomeBody
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Body.String(), "{") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// sendChat posts one message, waits for that turn to be over, and answers the
// id of the row it became. The wait is what makes the next send a turn of its
// own rather than a message that joined this one — and it is also what puts the
// reply in the history, which one test below names.
func sendChat(t *testing.T, router http.Handler, engine *chat.Engine, userID int64, content string) int64 {
	t.Helper()
	rec := chatDo(t, router, http.MethodPost, "/api/chat/messages",
		map[string]string{"content": content}, userID)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("send %q: %d %s", content, rec.Code, rec.Body.String())
	}
	var out struct {
		Message *struct{ ID int64 } `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Message == nil {
		t.Fatalf("send answered no message: %s", rec.Body.String())
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if engine.Pending(userID) == nil {
			return out.Message.ID
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the turn for %q never ended", content)
	return 0
}

// chatMessageIDs is every row of the conversation, so a test can name a reply —
// a row that is in the history and can never be a request.
func chatMessageIDs(t *testing.T, router http.Handler, userID int64) []struct {
	ID   int64  `json:"id"`
	Role string `json:"role"`
} {
	t.Helper()
	rec := chatDo(t, router, http.MethodGet, "/api/chat", nil, userID)
	var out struct {
		Messages []struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out.Messages
}

// The picker answers the person's own requests with the state the session
// reports, and never the receipt behind them.
func TestGetChatRequestsAnswersTheOwnersRequests(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	first := sendChat(t, router, engine, 1, "첫 요청")
	second := sendChat(t, router, engine, 1, "둘째 요청")
	platform.setRunning("r-2")

	code, body := getStopRequests(t, router, 1)
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}
	if len(body.Requests) != 2 {
		t.Fatalf("want both requests, got %+v", body.Requests)
	}
	byID := map[int64]string{}
	stoppable := map[int64]bool{}
	for _, r := range body.Requests {
		byID[r.MessageID], stoppable[r.MessageID] = r.State, r.Stoppable
	}
	if byID[first] != "done" || stoppable[first] {
		t.Fatalf("the finished request should be done and not stoppable, got %q/%v", byID[first], stoppable[first])
	}
	if byID[second] != "running" || !stoppable[second] {
		t.Fatalf("the running request should be stoppable, got %q/%v", byID[second], stoppable[second])
	}
	if body.Running != 1 || body.Examined != 2 || body.Bound == 0 {
		t.Fatalf("the counts and the bound are stated, got %+v", body)
	}
	for _, leak := range []string{"ticket", "epoch", "r-1", "r-2"} {
		if strings.Contains(strings.ToLower(rawOf(t, router, 1)), leak) {
			t.Fatalf("the picker leaked %q", leak)
		}
	}
}

func rawOf(t *testing.T, router http.Handler, userID int64) string {
	t.Helper()
	return chatDo(t, router, http.MethodGet, "/api/chat/requests", nil, userID).Body.String()
}

// One person's picker never shows another's requests.
func TestGetChatRequestsIsScopedToTheOwner(t *testing.T) {
	router, _, engine := newChatRouter(t)
	mine := sendChat(t, router, engine, 1, "내 요청")
	sendChat(t, router, engine, 2, "남의 요청")

	_, body := getStopRequests(t, router, 1)
	if len(body.Requests) != 1 || body.Requests[0].MessageID != mine {
		t.Fatalf("user 1 should see only their own, got %+v", body.Requests)
	}
}

// Before there is a conversation there is no session, so nothing of this
// person's is running — 409, never an empty list.
func TestGetChatRequestsSaysNothingIsRunningRatherThanAnEmptyList(t *testing.T) {
	router, _, _ := newChatRouter(t)
	code, body := getStopRequests(t, router, 1)
	if code != http.StatusConflict || body.Code != "stop_unavailable" {
		t.Fatalf("want 409 stop_unavailable, got %d %+v", code, body)
	}
}

// 200 is the running turn having been handed the words, and nothing more: the
// body reports no ending, and the intent is stored as a message that went out.
func TestPostChatStopDeliversToTheNamedRequest(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "오래 걸리는 요청")
	platform.setRunning("r-1")

	code, out := postStop(t, router, 1, msg, "intent-1", "이건 그만해 주세요")
	if code != http.StatusOK || out.Delivery != "delivered" {
		t.Fatalf("want 200 delivered, got %d %+v", code, out)
	}
	if out.MessageID != msg {
		t.Fatalf("the outcome names the request, got %d", out.MessageID)
	}
	if out.Ended || out.EndStatus != "" {
		t.Fatalf("a delivery is not an ending, got %+v", out)
	}
	if out.Target == nil || out.Target.State != "running" {
		t.Fatalf("the target should be the running turn, got %+v", out.Target)
	}
	if out.Message == nil || out.Message.Content != "이건 그만해 주세요" || out.Message.Role != "user" {
		t.Fatalf("a delivered intent reads as the person's message, got %+v", out.Message)
	}
	if got := platform.steered(); len(got) != 1 || got[0] != "r-1" {
		t.Fatalf("the intent should have named r-1 only, got %+v", got)
	}
}

// A refusal is 409 **with the whole outcome**: the reason and the request's own
// state are what a person acts on, and nothing reached a turn.
func TestPostChatStopRefusesWithTheRequestsOwnState(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "이미 끝난 요청")

	code, out := postStop(t, router, 1, msg, "intent-1", "그만")
	if code != http.StatusConflict || out.Delivery != "refused" {
		t.Fatalf("want 409 refused, got %d %+v", code, out)
	}
	if out.Reason == "" {
		t.Fatalf("the platform's reason is relayed, got %+v", out)
	}
	if out.Target == nil || out.Target.State != "done" || out.Target.EndStatus != "ok" {
		t.Fatalf("the refusal carries where the request stands, got %+v", out.Target)
	}
	if !out.Ended {
		t.Fatalf("the target says the turn is over, so the outcome should: %+v", out)
	}
	if out.Message != nil {
		t.Fatalf("a refused intent is not a message that went out, got %+v", out.Message)
	}
	if got := platform.steered(); len(got) != 0 {
		t.Fatalf("nothing should have reached a turn, got %+v", got)
	}
	// And it is not queued behind the next turn: the history is unchanged.
	for _, m := range chatMessageIDs(t, router, 1) {
		if m.ID > msg && m.Role == "user" {
			t.Fatalf("a refused intent must not be stored, found %+v", m)
		}
	}
}

// A row that can never be a request — this conversation's own reply — is 422,
// which is neither "not yours" nor "it has finished".
func TestPostChatStopSeparatesUnidentifiableFromNotFound(t *testing.T) {
	router, _, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "요청")
	var reply int64
	for _, m := range chatMessageIDs(t, router, 1) {
		if m.Role == "assistant" {
			reply = m.ID
		}
	}
	if reply == 0 {
		t.Fatal("the send should have left a reply in the history")
	}

	code, out := postStop(t, router, 1, reply, "intent-1", "그만")
	if code != http.StatusUnprocessableEntity || out.Code != "request_unidentified" {
		t.Fatalf("want 422 request_unidentified, got %d %+v", code, out)
	}
	if code, out := postStop(t, router, 1, msg+10_000, "intent-2", "그만"); code != http.StatusNotFound ||
		out.Code != "request_not_found" {
		t.Fatalf("want 404 request_not_found, got %d %+v", code, out)
	}
}

// Another person's message id is 404 and reaches no turn: the lookup is scoped
// to the signed-in user's own conversation.
func TestPostChatStopCannotNameAnotherPersonsRequest(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	theirs := sendChat(t, router, engine, 2, "남의 요청")
	platform.setRunning("r-1")
	sendChat(t, router, engine, 1, "내 요청")

	code, out := postStop(t, router, 1, theirs, "intent-1", "그만")
	if code != http.StatusNotFound || out.Code != "request_not_found" {
		t.Fatalf("want 404 request_not_found, got %d %+v", code, out)
	}
	if got := platform.steered(); len(got) != 0 {
		t.Fatalf("nothing should have reached any turn, got %+v", got)
	}
}

// A retry of the same words under the same id is answered from the first
// delivery; different words under a used id is a conflict, not a second intent.
func TestPostChatStopIsIdempotentPerIntentID(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "요청")
	platform.setRunning("r-1")

	if code, _ := postStop(t, router, 1, msg, "intent-1", "그만"); code != http.StatusOK {
		t.Fatalf("first stop: %d", code)
	}
	code, out := postStop(t, router, 1, msg, "intent-1", "그만")
	if code != http.StatusOK || out.Delivery != "replayed" {
		t.Fatalf("want 200 replayed, got %d %+v", code, out)
	}
	if got := platform.steered(); len(got) != 1 {
		t.Fatalf("the turn must not be told twice, got %+v", got)
	}
	if code, out := postStop(t, router, 1, msg, "intent-1", "다른 말"); code != http.StatusConflict ||
		out.Code != "stop_conflict" {
		t.Fatalf("want 409 stop_conflict, got %d %+v", code, out)
	}
}

// Unusable input is 400 before anything is sent, and a message id that is not a
// number is the same answer.
func TestPostChatStopRefusesUnusableInput(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "요청")
	platform.setRunning("r-1")

	cases := []struct {
		name, intentID, text string
	}{
		{"empty words", "intent-1", "   "},
		{"unusable intent id", "intent 1!", "그만"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := postStop(t, router, 1, msg, c.intentID, c.text)
			if code != http.StatusBadRequest || out.Code != "stop_invalid" {
				t.Fatalf("want 400 stop_invalid, got %d %+v", code, out)
			}
		})
	}
	rec := chatDo(t, router, http.MethodPost, "/api/chat/requests/abc/stop",
		map[string]string{"id": "intent-1", "text": "그만"}, 1)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a message id that is not a number is 400, got %d", rec.Code)
	}
	if got := platform.steered(); len(got) != 0 {
		t.Fatalf("nothing should have been sent, got %+v", got)
	}
}

// A platform with no mid-turn path for this session is 501 — not the person's
// mistake and not a refusal of their intent.
func TestPostChatStopReportsAnUnsupportedPlatform(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	msg := sendChat(t, router, engine, 1, "요청")
	platform.setRunning("r-1")
	platform.mu.Lock()
	platform.steerStatus = http.StatusUnprocessableEntity
	platform.mu.Unlock()

	code, out := postStop(t, router, 1, msg, "intent-1", "그만")
	if code != http.StatusNotImplemented || out.Code != "stop_unsupported" {
		t.Fatalf("want 501 stop_unsupported, got %d %+v", code, out)
	}
}

// pairedMonitor is a session whose separate conversation is running one
// handed-over turn, in the platform's own wire shape (workMonitorView): the
// receipt is `ticket`, and a turn is over when it has an `ended_at`.
func pairedMonitor(run, receipt, taskID string, seq int) string {
	return fmt.Sprintf(`{"paired":true,
	  "lane":{"observed":true,"epoch":%q,"working":true},
	  "queue":{"handovers":[{"turn_id":%d,"task_id":%q,"source_id":"req-1",
	    "state":"running","outcome":"running","seq":%d,"attempts":1,
	    "recorded_at":"2026-12-07T08:59:00Z"}],"total":1},
	  "activity":{"scope":"this_run","observed":true,"kept":1,
	    "turns":[{"ticket":%q,"state":"running","seq":%d,"status":""}]}}`,
		run, seq, taskID, seq, receipt, seq)
}

// The key crosses HTTP as the server named it.
//
// A monitor key is `monitor:<digest>`, and the route has always taken one path
// segment. The two sides can disagree about that segment without either side's
// own tests noticing: the engine is handed a key by its caller, and the app's
// tests assert on an outcome rather than on a URL. So this drives the real
// router with the real key the real list produced, and shows both halves:
//
//   - the key the list hands out names its own request over HTTP, and the
//     intent reaches the **monitor's** receipt — not the parent's running turn;
//   - a key that arrives escaped names nothing. It must be refused, because the
//     one thing worse than not reaching the handed-over turn is reaching the
//     parent's instead.
func TestAMonitorKeyCrossesHTTPAsItWasNamed(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	sendChat(t, router, engine, 1, "부모 대화가 지금 하는 일")
	// The parent's own turn, which this intent must leave alone.
	platform.setRunning("r-1")
	platform.monitor = pairedMonitor("run-9", "m-1", "T-7", 4)
	platform.setRunning("m-1")

	// The key comes from the server's own list — nothing here constructs it.
	rec := chatDo(t, router, http.MethodGet, "/api/chat/requests", nil, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("requests: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Requests []struct {
			Key       string `json:"key"`
			Lane      string `json:"lane"`
			TaskID    string `json:"task_id"`
			Stoppable bool   `json:"stoppable"`
		} `json:"requests"`
		HandedOver int `json:"handed_over"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode the list: %v", err)
	}
	var key string
	for _, row := range list.Requests {
		if row.Lane == "monitor" {
			key = row.Key
			if !row.Stoppable {
				t.Fatalf("the handed-over turn is running, so it is stoppable: %+v", row)
			}
			// A handed-over turn has no message of this chat, so the work record
			// is the only thing that names it on screen.
			if row.TaskID != "T-7" {
				t.Fatalf("the row should carry its work record, got %q", row.TaskID)
			}
		}
	}
	if key == "" {
		t.Fatalf("the list should offer the handed-over turn: %s", rec.Body.String())
	}
	if !strings.HasPrefix(key, "monitor:") {
		t.Fatalf("a monitor key names its lane, got %q", key)
	}
	if list.HandedOver != 1 {
		t.Fatalf("one row is the monitor's, got %d", list.HandedOver)
	}

	// Sent as the list named it, the intent reaches that turn and no other.
	stop := chatDo(t, router, http.MethodPost, "/api/chat/requests/"+key+"/stop",
		map[string]string{"id": "intent-m", "text": "이건 그만해 주세요"}, 1)
	if stop.Code != http.StatusOK {
		t.Fatalf("the named handed-over turn should be told: %d %s", stop.Code, stop.Body.String())
	}
	if got := platform.steered(); len(got) != 1 || got[0] != "m-1" {
		t.Fatalf("only the monitor's receipt should have been steered, got %v", got)
	}

	// Escaped, the same key names nothing — and still nothing was sent.
	escaped := chatDo(t, router, http.MethodPost,
		"/api/chat/requests/"+strings.Replace(key, ":", "%3A", 1)+"/stop",
		map[string]string{"id": "intent-escaped", "text": "이건 그만해 주세요"}, 1)
	if escaped.Code == http.StatusOK {
		t.Fatalf("an escaped key names no request, got %d %s", escaped.Code, escaped.Body.String())
	}
	if got := platform.steered(); len(got) != 1 {
		t.Fatalf("a key that names nothing sends nothing, got %v", got)
	}
}
