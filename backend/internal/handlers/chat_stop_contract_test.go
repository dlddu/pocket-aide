package handlers_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// -update rewrites the recorded contract instead of comparing against it.
var updateContract = flag.Bool("update", false, "rewrite the recorded wire contract")

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// The wire contract between this server and the apps, for the one path where a
// field going missing is silent on both sides (AC12).
//
// The backend tests decode the responses with app-shaped structs and the app's
// tests decode fixtures the app's own authors wrote. Both pass while the two
// drift: a renamed field leaves the Go test green, because its struct was
// renamed with it, and leaves the Kotlin test green, because its fixture was
// never the server's output.
//
// So this test records the **real** bodies the real router produces and the
// app's unit test decodes those exact bytes
// (android/app/src/test/.../ChatStopContractTest.kt). One file, written by the
// side that owns the format, read by the side that has to understand it. A
// rename now fails in the app's own CI job.
//
// -update rewrites the file; CI runs without it, so an unreviewed change to the
// contract is a failing test rather than a quietly updated fixture.
const chatStopContractPath = "testdata/chat_stop_contract.json"

func TestChatStopWireContract(t *testing.T) {
	router, platform, engine := newChatRouter(t)
	recorded := map[string]json.RawMessage{}

	// The picker with one finished request and one running one — every field of
	// both shapes is populated, because a field that is never set is a field
	// whose name nothing checks.
	first := sendChat(t, router, engine, 1, "먼저 보낸 요청")
	running := sendChat(t, router, engine, 1, "지금 돌고 있는 요청")
	platform.setRunning("r-2")
	rec := chatDo(t, router, http.MethodGet, "/api/chat/requests", nil, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("requests: %d %s", rec.Code, rec.Body.String())
	}
	recorded["requests"] = json.RawMessage(rec.Body.Bytes())

	// A refusal: 409 carrying the whole outcome, which is the shape the app has
	// to read out of an error status. Recorded from one call — a second with the
	// same id would replay the first and record a different delivery.
	refusedRec := chatDo(t, router, http.MethodPost, "/api/chat/requests/"+itoa(first)+"/stop",
		map[string]string{"id": "intent-refused", "text": "먼저 것만 그만"}, 1)
	if refusedRec.Code != http.StatusConflict {
		t.Fatalf("want a refusal, got %d %s", refusedRec.Code, refusedRec.Body.String())
	}
	recorded["refused"] = json.RawMessage(refusedRec.Body.Bytes())

	// A delivery, with the message it became.
	deliveredRec := chatDo(t, router, http.MethodPost,
		"/api/chat/requests/"+itoa(running)+"/stop",
		map[string]string{"id": "intent-delivered", "text": "이건 그만해 주세요"}, 1)
	if deliveredRec.Code != http.StatusOK {
		t.Fatalf("want a delivery, got %d %s", deliveredRec.Code, deliveredRec.Body.String())
	}
	recorded["delivered"] = json.RawMessage(deliveredRec.Body.Bytes())

	// The three refusals that are not about one request, each with its code.
	unidentified := chatDo(t, router, http.MethodPost,
		"/api/chat/requests/"+itoa(replyOf(t, router, 1))+"/stop",
		map[string]string{"id": "intent-x", "text": "그만"}, 1)
	if unidentified.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d %s", unidentified.Code, unidentified.Body.String())
	}
	recorded["unidentified"] = json.RawMessage(unidentified.Body.Bytes())
	notFound := chatDo(t, router, http.MethodPost, "/api/chat/requests/999999/stop",
		map[string]string{"id": "intent-y", "text": "그만"}, 1)
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", notFound.Code)
	}
	recorded["not_found"] = json.RawMessage(notFound.Body.Bytes())
	unavailable := chatDo(t, router, http.MethodGet, "/api/chat/requests", nil, 2)
	if unavailable.Code != http.StatusConflict {
		t.Fatalf("want 409 for a user with no conversation, got %d", unavailable.Code)
	}
	recorded["unavailable"] = json.RawMessage(unavailable.Body.Bytes())

	want, err := json.MarshalIndent(recorded, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *updateContract {
		if err := os.MkdirAll(filepath.Dir(chatStopContractPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(chatStopContractPath, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(chatStopContractPath)
	if err != nil {
		t.Fatalf("read the recorded contract: %v — rerun with -update to write it", err)
	}
	if !bytes.Equal(normalise(t, got), normalise(t, want)) {
		t.Fatalf("the wire contract changed.\n--- recorded ---\n%s\n--- now ---\n%s\n"+
			"If this is intended, rerun with -update and change the app's "+
			"ChatStopContractTest with it — the apps decode these exact bytes.", got, want)
	}
}

// normalise compares the two as JSON rather than as bytes, so indentation and
// key order cannot fail a contract that did not change. Message ids and
// timestamps are dropped for the same reason: they are per-run and are not part
// of the format.
func normalise(t *testing.T, raw []byte) []byte {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("the contract file is not json: %v", err)
	}
	stripVolatile(decoded)
	out, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stripVolatile blanks the values that change per run. The **keys** stay, which
// is the whole point: a renamed `message_id` still fails.
func stripVolatile(node any) {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			switch key {
			case "message_id", "created_at", "id", "seq", "examined":
				v[key] = nil
			default:
				stripVolatile(child)
			}
		}
	case []any:
		for _, child := range v {
			stripVolatile(child)
		}
	}
}

// replyOf is the id of this conversation's own reply — a row that is in the
// history and can never be a request, which is what the 422 shape needs.
func replyOf(t *testing.T, router http.Handler, userID int64) int64 {
	t.Helper()
	for _, m := range chatMessageIDs(t, router, userID) {
		if m.Role == "assistant" {
			return m.ID
		}
	}
	t.Fatal("the conversation should hold a reply")
	return 0
}
