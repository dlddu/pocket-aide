package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// obj is a JSON body as the app reads it.
type obj = map[string]any

func (s sendServer) call(t *testing.T, userID int64, method, path string, body any, want int) obj {
	t.Helper()
	rec := chatDo(t, s, method, path, body, userID)
	if rec.Code != want {
		t.Fatalf("%s %s %.200v = %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
	}
	out := obj{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (s sendServer) refused(t *testing.T, userID int64, method, path string, body any, want int, code string) {
	t.Helper()
	if got := s.call(t, userID, method, path, body, want); got["code"] != code {
		t.Fatalf("%s %s %.200v: code %v, want %s", method, path, body, got["code"], code)
	}
}

func (s sendServer) topic(t *testing.T, body obj) int64 {
	t.Helper()
	return int64(s.call(t, 1, http.MethodPost, "/api/chat/topics", body, 201)["id"].(float64))
}

func (s sendServer) activate(t *testing.T, id, expected int64, resolution string) obj {
	t.Helper()
	return s.call(t, 1, http.MethodPost, topicPath(id, "/activate"), obj{"expected_active_id": expected, "resolution": resolution}, 200)
}

func topicPath(id int64, rest string) string { return fmt.Sprintf("/api/chat/topics/%d%s", id, rest) }

// list is every topic as "id:state", in the order the app shows them.
func (s sendServer) list(t *testing.T, userID int64, query string) string {
	t.Helper()
	var out []string
	for _, raw := range s.call(t, userID, http.MethodGet, "/api/chat/topics"+query, nil, 200)["topics"].([]any) {
		out = append(out, fmt.Sprintf("%v:%v", raw.(obj)["id"], raw.(obj)["state"]))
	}
	return strings.Join(out, " ")
}

func (s sendServer) wantList(t *testing.T, want string) {
	t.Helper()
	if got := s.list(t, 1, ""); got != want {
		t.Fatalf("topics = %q, want %q", got, want)
	}
}

// Everything a person does with the queue itself stays on this server: none of
// it reaches the session, and a refused change changes nothing.
func TestChatTopicRoutes_Queue(t *testing.T) {
	s, p, _ := newSendTest(t)
	a, b := s.topic(t, obj{"title": "가"}), s.topic(t, obj{"note": "나중에 볼 것"})
	c := s.topic(t, obj{"title": "먼저", "front": true})
	s.wantList(t, "3:waiting 1:waiting 2:waiting")
	s.call(t, 1, http.MethodPut, "/api/chat/topics/order", obj{"ids": []int64{b, c, a}}, 204)
	s.wantList(t, "2:waiting 3:waiting 1:waiting")
	for _, ids := range [][]int64{{b, c}, {b, b, a}, {b, c, a, 9}, {}} {
		s.refused(t, 1, http.MethodPut, "/api/chat/topics/order", obj{"ids": ids}, 409, "topic_order_changed")
	}
	s.activate(t, b, 0, "")
	activate := topicPath(c, "/activate")
	s.refused(t, 1, http.MethodPost, activate, obj{"expected_active_id": 0}, 409, "topic_active_changed")
	s.refused(t, 1, http.MethodPost, activate, obj{"expected_active_id": a, "resolution": "done"}, 409, "topic_active_changed")
	for _, resolution := range []string{"", "active", "gone"} {
		s.refused(t, 1, http.MethodPost, activate, obj{"expected_active_id": b, "resolution": resolution}, 409, "topic_resolution_required")
	}
	s.wantList(t, "2:active 3:waiting 1:waiting")
	s.activate(t, c, b, "held")
	s.activate(t, c, b, "held") // the answer was lost
	s.wantList(t, "3:active 1:waiting 2:held")
	// Finishing one starts no other, and the held one is never next.
	s.call(t, 1, http.MethodPatch, topicPath(c, ""), obj{"state": "done"}, 200)
	s.wantList(t, "1:waiting 2:held 3:done")
	s.call(t, 1, http.MethodPatch, topicPath(b, ""), obj{"state": "waiting"}, 200)
	s.wantList(t, "1:waiting 2:waiting 3:done")
	if got := s.list(t, 1, "?q="+"%EB%82%98%EC%A4%91"); got != "2:waiting" {
		t.Fatalf("search = %q", got)
	}
	if got := s.list(t, 1, "?q=%25"); got != "" {
		t.Fatalf("search for a percent sign = %q", got)
	}
	// Out of the archive again, by either way back.
	s.activate(t, c, 0, "")
	s.activate(t, a, c, "waiting")
	s.wantList(t, "1:active 2:waiting 3:waiting")

	patch := topicPath(a, "")
	s.refused(t, 1, http.MethodPatch, patch, obj{"state": "active"}, 409, "topic_state")
	s.refused(t, 1, http.MethodPatch, patch, obj{"state": "nope"}, 409, "topic_state")
	s.refused(t, 1, http.MethodPatch, patch, obj{"title": "  "}, 400, "topic_empty")
	s.call(t, 1, http.MethodPatch, patch, obj{"title": "x", "state": "done"}, 400)
	s.call(t, 1, http.MethodPatch, patch, obj{}, 400)
	if v := s.call(t, 1, http.MethodPatch, patch, obj{"title": "새 이름"}, 200); v["title"] != "새 이름" || v["title_source"] != "user" {
		t.Fatalf("renamed = %v", v)
	}
	s.refused(t, 1, http.MethodPost, "/api/chat/topics", obj{"title": " "}, 400, "topic_empty")
	status := s.call(t, 1, http.MethodGet, "/api/chat", nil, 200)["topics"].(obj)
	if status["active_id"] != float64(a) || status["active_title"] != "새 이름" || status["waiting"] != float64(2) {
		t.Fatalf("status = %v", status)
	}
	s.engine.Wait()
	if len(p.calls) != 0 {
		t.Fatalf("the session was called: %v", p.calls)
	}
}

func TestChatTopicRoutes_AreTheOwners(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.tasks = `{"tasks":[{"task":{"id":"t1","title":"일","status":"running"}}]}`
	s.send(t, 1, 202, say("k0", "hi"))
	s.send(t, 2, 202, say("k0", "hi"))
	s.engine.Wait()
	id := s.topic(t, obj{"title": "내 것", "note": "비밀"})
	before := s.call(t, 1, http.MethodGet, topicPath(id, ""), nil, 200)
	file := uploadedID(t, upload(t, s, "a.png", photoPNG(64), 1))
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "", nil}, {http.MethodGet, "/messages", nil}, {http.MethodPatch, "", obj{"state": "done"}},
		{http.MethodPatch, "", obj{"title": "x"}}, {http.MethodPatch, "", obj{"dismiss_proposal": true}},
		{http.MethodPost, "/notes", obj{"content": "x"}}, {http.MethodPost, "/activate", obj{}},
		{http.MethodPost, "/investigate", obj{}}, {http.MethodPut, "/tasks/t1", nil}, {http.MethodDelete, "/tasks/t1", nil},
	} {
		s.refused(t, 2, c.method, topicPath(id, c.path), c.body, 404, "topic_not_found")
		if c.method != http.MethodPut {
			s.refused(t, 1, c.method, topicPath(99, c.path), c.body, 404, "topic_not_found")
		}
		s.call(t, 1, c.method, "/api/chat/topics/0"+c.path, c.body, 400)
	}
	s.refused(t, 2, http.MethodPut, "/api/chat/topics/order", obj{"ids": []int64{id}}, 409, "topic_order_changed")
	s.refused(t, 2, http.MethodPost, "/api/chat/messages", obj{"content": "x", "topic_id": id}, 404, "topic_not_found")
	s.call(t, 2, http.MethodPost, "/api/chat/topics", obj{"title": "x", "attachment_ids": []string{file}}, 404)
	if got := s.list(t, 2, "?q=%EB%B9%84%EB%B0%80"); got != "" {
		t.Fatalf("another user found %q", got)
	}
	if after := s.call(t, 1, http.MethodGet, topicPath(id, ""), nil, 200); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("topic changed: %v, was %v", after, before)
	}
	// Each user has an active topic of their own.
	s.activate(t, id, 0, "")
	theirs := int64(s.call(t, 2, http.MethodPost, "/api/chat/topics", obj{"title": "y"}, 201)["id"].(float64))
	s.call(t, 2, http.MethodPost, topicPath(theirs, "/activate"), obj{}, 200)
}

func TestChatTopicRoutes_AtOnce(t *testing.T) {
	s, _, _ := newSendTest(t)
	const n = 8
	each := func(fn func(i int) int) (codes map[int]int) {
		codes = map[int]int{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				code := fn(i)
				mu.Lock()
				codes[code]++
				mu.Unlock()
			}()
		}
		wg.Wait()
		return codes
	}
	post := func(path string, body obj) int {
		return chatDo(t, s, http.MethodPost, path, body, 1).Code
	}
	if codes := each(func(int) int { return post("/api/chat/topics", obj{"title": "같은 요청", "client_key": "k"}) }); codes[201] != n {
		t.Fatalf("one create repeated at once = %v", codes)
	}
	s.wantList(t, "1:waiting")
	if codes := each(func(int) int { return post(topicPath(1, "/notes"), obj{"content": "x", "client_key": "k"}) }); codes[201] != n {
		t.Fatalf("one note repeated at once = %v", codes)
	}
	if v := s.call(t, 1, http.MethodGet, topicPath(1, ""), nil, 200); v["note_count"] != float64(1) {
		t.Fatalf("notes = %v", v["note_count"])
	}
	for range n {
		s.topic(t, obj{"title": "t"})
	}
	if codes := each(func(i int) int { return post(topicPath(int64(i+1), "/activate"), obj{}) }); codes[200] != 1 || codes[409] != n-1 {
		t.Fatalf("activations at once = %v", codes)
	}
	if got := s.list(t, 1, ""); strings.Count(got, "active") != 1 || strings.Count(got, "waiting") != n {
		t.Fatalf("topics = %q", got)
	}
}

// A note waits with its topic, files and all, until a message of the topic
// takes it along.
func TestChatTopicRoutes_Notes(t *testing.T) {
	s, p, _ := newSendTest(t)
	file := func(size int) string { return uploadedID(t, upload(t, s, "a.png", photoPNG(size), 1)) }
	first, second := file(64), file(65)
	body := obj{"title": "주제", "note": "첫 메모", "attachment_ids": []string{first}, "client_key": "c1"}
	id := s.topic(t, body)
	notes := topicPath(id, "/notes")
	note := obj{"content": "둘째 메모", "attachment_ids": []string{second}, "client_key": "n1"}
	s.call(t, 1, http.MethodPost, notes, note, 201)
	s.refused(t, 1, http.MethodPost, notes, obj{"content": "다른 말", "client_key": "n1"}, 409, "client_key_reused")
	s.refused(t, 1, http.MethodPost, "/api/chat/topics", obj{"title": "다른 주제", "client_key": "c1"}, 409, "client_key_reused")
	s.refused(t, 1, http.MethodPost, notes, obj{"content": " "}, 400, "topic_empty")
	s.call(t, 1, http.MethodPost, notes, obj{"content": strings.Repeat("a", 16*1024+1)}, 413)
	s.call(t, 1, http.MethodPost, "/api/chat/topics", obj{"note": strings.Repeat("a", 16*1024+1)}, 413)
	s.call(t, 1, http.MethodPost, topicPath(id, "/investigate"), obj{"question": strings.Repeat("a", 16*1024+1)}, 413)
	s.call(t, 1, http.MethodPost, notes, obj{"content": "x", "client_key": "빈 칸"}, 400)
	s.call(t, 1, http.MethodPost, "/api/chat/topics", obj{"title": "x", "client_key": strings.Repeat("k", 129)}, 400)
	s.call(t, 1, http.MethodPost, notes, obj{"attachment_ids": make([]string, chat.MaxAttachmentsPerMessage+1)}, 422)
	s.call(t, 1, http.MethodPost, notes, obj{"attachment_ids": []string{"nope"}}, 404)
	s.call(t, 1, http.MethodPost, notes, "not an object", 400)

	// A day goes by on the files, and the chat is used for something else.
	if _, err := s.conn.Exec(`UPDATE chat_attachments SET created_at = created_at - 200000`); err != nil {
		t.Fatal(err)
	}
	s.send(t, 1, 202, say("g1", "general"))
	s.activate(t, id, 0, "")
	s.engine.Wait()
	s.call(t, 1, http.MethodGet, "/api/chat", nil, 200)
	s.engine.Wait()
	if prompts, _ := p.ran(); len(prompts) != 1 || prompts[0] != "general" {
		t.Fatalf("registering reached the session: %q", prompts)
	}
	v := s.send(t, 1, 202, obj{"content": "시작", "topic_id": id, "client_key": "k1"})
	s.engine.Wait()
	prompts, _ := p.ran()
	if len(v.Message.Attachments) != 2 || !strings.Contains(prompts[1], "첫 메모") || !strings.Contains(prompts[1], "둘째 메모") {
		t.Fatalf("message = %+v, prompt %q", v, prompts[1])
	}
	// Repeats are still answered once the files are swept.
	s.call(t, 1, http.MethodGet, "/api/chat", nil, 200)
	if got := s.call(t, 1, http.MethodPost, notes, note, 201); got["pending_notes"] != float64(0) || got["note_count"] != float64(2) {
		t.Fatalf("note again = %v", got)
	}
	if again := s.topic(t, body); again != id {
		t.Fatalf("topic again = %d, want %d", again, id)
	}
	s.call(t, 1, http.MethodPatch, topicPath(id, ""), obj{"state": "done"}, 200)
	s.refused(t, 1, http.MethodPost, notes, obj{"content": "늦은 메모"}, 409, "topic_state")
	s.refused(t, 1, http.MethodPost, topicPath(id, "/investigate"), obj{}, 409, "topic_state")
}

// More notes than one prompt can take go out over several messages.
func TestChatTopicRoutes_ManyNotes(t *testing.T) {
	s, p, _ := newSendTest(t)
	id := s.topic(t, obj{"title": "주제"})
	for i := range 70 {
		s.call(t, 1, http.MethodPost, topicPath(id, "/notes"), obj{"content": fmt.Sprintf("<%d>", i) + strings.Repeat("a", 16000)}, 201)
	}
	s.activate(t, id, 0, "")
	for i := range 3 {
		s.send(t, 1, 202, obj{"content": "next", "topic_id": id, "client_key": fmt.Sprintf("k%d", i)})
		s.engine.Wait()
	}
	prompts, _ := p.ran()
	all := strings.Join(prompts, "")
	for i := range 70 {
		if strings.Count(all, fmt.Sprintf("<%d>", i)) != 1 {
			t.Fatalf("note %d went out %d times", i, strings.Count(all, fmt.Sprintf("<%d>", i)))
		}
	}
	for _, prompt := range prompts {
		if len(prompt) > 1<<20 {
			t.Fatalf("a prompt of %d bytes", len(prompt))
		}
	}
}

// Linking is a note on this server: the task and its approvals are only read.
func TestChatTopicRoutes_Tasks(t *testing.T) {
	s, p, _ := newSendTest(t)
	s.send(t, 1, 202, say("k0", "hi"))
	s.engine.Wait()
	id := s.topic(t, obj{"title": "주제"})
	s.refused(t, 1, http.MethodPut, topicPath(id, "/tasks/t1"), nil, 409, "tasks_unavailable")
	p.set(func() {
		p.tasks = `{"tasks":[{"task":{"id":"t1","title":"일","status":"review"}}]}`
		p.calls = nil
	})
	s.refused(t, 1, http.MethodPut, topicPath(id, "/tasks/other"), nil, 404, "task_not_found")
	for range 2 {
		v := s.call(t, 1, http.MethodPut, topicPath(id, "/tasks/t1"), nil, 200)
		if got := fmt.Sprint(v["tasks"]); got != "[map[source:user task_id:t1 title:일]]" {
			t.Fatalf("tasks = %s", got)
		}
	}
	for _, state := range []string{"held", "done", "waiting"} {
		if v := s.call(t, 1, http.MethodPatch, topicPath(id, ""), obj{"state": state}, 200); len(v["tasks"].([]any)) != 1 {
			t.Fatalf("%s: tasks = %v", state, v["tasks"])
		}
	}
	for range 2 {
		if v := s.call(t, 1, http.MethodDelete, topicPath(id, "/tasks/t1"), nil, 200); len(v["tasks"].([]any)) != 0 {
			t.Fatalf("tasks = %v", v["tasks"])
		}
	}
	if len(p.calls) != 0 {
		t.Fatalf("the session was called: %v", p.calls)
	}
}

// A move that does not happen leaves the link where it was, and one that does
// leaves the task's other links alone.
func TestChatTopicRoutes_MoveTask(t *testing.T) {
	s, p, path := newSendTest(t)
	conn, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	s.send(t, 1, 202, say("k0", "hi"))
	s.engine.Wait()
	p.set(func() { p.tasks = `{"tasks":[{"task":{"id":"t1","title":"일","status":"review"}}]}` })
	from, to, other := s.topic(t, obj{"title": "a"}), s.topic(t, obj{"title": "b"}), s.topic(t, obj{"title": "c"})
	theirs := int64(s.call(t, 2, http.MethodPost, "/api/chat/topics", obj{"title": "남"}, 201)["id"].(float64))
	for _, id := range []int64{from, other} {
		s.call(t, 1, http.MethodPut, topicPath(id, "/tasks/t1"), obj{}, 200)
	}
	links := func(id int64) int {
		return len(s.call(t, 1, http.MethodGet, topicPath(id, ""), nil, 200)["tasks"].([]any))
	}
	// The list is not readable from here on, and a move does not need it.
	p.set(func() { p.tasks = ""; p.calls = nil })

	s.refused(t, 1, http.MethodPut, topicPath(theirs, "/tasks/t1"), obj{"from_topic_id": from}, 404, "topic_not_found")
	s.refused(t, 1, http.MethodPut, topicPath(to, "/tasks/t1"), obj{"from_topic_id": theirs}, 404, "topic_not_found")
	s.refused(t, 1, http.MethodPut, topicPath(from, "/tasks/t1"), obj{"from_topic_id": from}, 409, "topic_task_moved")
	s.refused(t, 1, http.MethodPut, topicPath(to, "/tasks/t2"), obj{"from_topic_id": from}, 409, "topic_task_moved")
	if _, err := conn.Exec(`CREATE TRIGGER no_unlink BEFORE DELETE ON chat_topic_tasks BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if code := chatDo(t, s, http.MethodPut, topicPath(to, "/tasks/t1"), obj{"from_topic_id": from}, 1).Code; code != 500 {
		t.Fatalf("a failing move = %d", code)
	}
	if got := [3]int{links(from), links(to), links(other)}; got != [3]int{1, 0, 1} {
		t.Fatalf("links after the refusals = %v", got)
	}
	if _, err := conn.Exec(`DROP TRIGGER no_unlink`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		v := s.call(t, 1, http.MethodPut, topicPath(to, "/tasks/t1"), obj{"from_topic_id": from}, 200)
		if got := fmt.Sprint(v["tasks"]); got != "[map[source:user task_id:t1 title:일]]" || v["state"] != "waiting" {
			t.Fatalf("moved = %s, %v", got, v["state"])
		}
	}
	if got := [3]int{links(from), links(to), links(other)}; got != [3]int{0, 1, 1} {
		t.Fatalf("links = %v", got)
	}

	// Two devices move it to different topics: one of them gets it, and it is never lost.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, id := range []int64{from, s.topic(t, obj{"title": "d"})} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = chatDo(t, s, http.MethodPut, topicPath(id, "/tasks/t1"), obj{"from_topic_id": to}, 1).Code
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != 200+409 || links(to) != 0 || links(other) != 1 {
		t.Fatalf("two moves at once = %v, source %d, other %d", codes, links(to), links(other))
	}
	if len(p.calls) != 0 {
		t.Fatalf("the session was called: %v", p.calls)
	}
}

func TestChatTopicRoutes_Investigation(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held = true
	id := s.topic(t, obj{"title": "주제", "investigate": true})
	for range 2 {
		s.refused(t, 1, http.MethodPost, topicPath(id, "/investigate"), obj{"question": "왜"}, 409, "topic_investigation_active")
	}
	for prompts, _ := p.ran(); len(prompts) == 0; prompts, _ = p.ran() {
		time.Sleep(time.Millisecond)
	}
	p.finish()
	s.engine.Wait()
	v := s.call(t, 1, http.MethodGet, topicPath(id, ""), nil, 200)
	if inv := v["investigation"].(obj); inv["state"] != "done" || inv["result"] == "" || v["state"] != "waiting" {
		t.Fatalf("topic = %v", v)
	}
	for _, raw := range s.call(t, 1, http.MethodGet, topicPath(id, "/messages"), nil, 200)["messages"].([]any) {
		if raw.(obj)["topic_kind"] != "investigation" {
			t.Fatalf("message = %v", raw)
		}
	}
	if v := s.call(t, 1, http.MethodPost, topicPath(id, "/investigate"), obj{"question": "왜"}, 202); v["investigation"].(obj)["state"] != "queued" {
		t.Fatalf("again = %v", v)
	}
	s.engine.Wait()
	p.wantRan(t, 2, 0)
}

// One context, one history: a topic's page is a filter over it, and what was
// sent without a topic stays without one.
func TestChatTopicRoutes_MessagesAndReport(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.reply = func(prompt string) string {
		if !strings.Contains(prompt, "주제 #1") {
			return "일반 답"
		}
		return `주제 답
<!--pocket-aide-topic {"topic_id":1,"title":"지은 제목","summary":{"agreed":"합의","result":"","open":"","next":""},"wrap_up":true,"tasks":[]} -->`
	}
	id := s.topic(t, obj{"note": "메모에서 시작"})
	s.activate(t, id, 0, "")
	file := uploadedID(t, upload(t, s, "a.png", photoPNG(64), 1))
	s.send(t, 1, 202, obj{"content": "일반"})
	s.engine.Wait()
	s.send(t, 1, 202, obj{"content": "하나", "topic_id": id, "attachment_ids": []string{file}})
	s.engine.Wait()
	s.send(t, 1, 202, obj{"content": "일반 둘"})
	s.engine.Wait()
	s.send(t, 1, 202, obj{"content": "둘", "topic_id": id})
	s.engine.Wait()
	say := func(page obj) (out []string) {
		for _, raw := range page["messages"].([]any) {
			m := raw.(obj)
			out = append(out, fmt.Sprintf("%v/%v", m["content"], m["topic_id"]))
		}
		return out
	}
	if got := fmt.Sprint(say(s.call(t, 1, http.MethodGet, "/api/chat", nil, 200))); got !=
		"[일반/<nil> 일반 답/<nil> 하나/1 주제 답/1 일반 둘/<nil> 일반 답/<nil> 둘/1 주제 답/1]" {
		t.Fatalf("history = %s", got)
	}
	page := s.call(t, 1, http.MethodGet, topicPath(id, "/messages?limit=2"), nil, 200)
	if got := fmt.Sprint(say(page)); got != "[둘/1 주제 답/1]" || page["has_more"] != true {
		t.Fatalf("page = %v", page)
	}
	page = s.call(t, 1, http.MethodGet, topicPath(id, fmt.Sprintf("/messages?limit=2&before=%v", page["prev_cursor"])), nil, 200)
	if got := fmt.Sprint(say(page)); got != "[하나/1 주제 답/1]" || len(page["messages"].([]any)[0].(obj)["attachments"].([]any)) != 1 {
		t.Fatalf("earlier page = %v", page)
	}
	for _, query := range []string{"?before=x", "?limit=0", "?limit=201"} {
		s.call(t, 1, http.MethodGet, topicPath(id, "/messages"+query), nil, 400)
	}
	// What the session says about a topic suggests and never decides.
	v := s.call(t, 1, http.MethodGet, topicPath(id, ""), nil, 200)
	if v["state"] != "active" || v["proposal"] != "wrap_up" || v["title"] != "지은 제목" || v["summary"].(obj)["agreed"] != "합의" {
		t.Fatalf("topic = %v", v)
	}
	if v := s.call(t, 1, http.MethodPatch, topicPath(id, ""), obj{"dismiss_proposal": true}, 200); v["proposal"] != nil || v["state"] != "active" {
		t.Fatalf("dismissed = %v", v)
	}
	s.call(t, 1, http.MethodPatch, topicPath(id, ""), obj{"state": "done"}, 200)
	if got := s.list(t, 1, "?q=%ED%95%A9%EC%9D%98"); got != "1:done" {
		t.Fatalf("archive search = %q", got)
	}
	if got := say(s.call(t, 1, http.MethodGet, topicPath(id, "/messages"), nil, 200)); len(got) != 4 {
		t.Fatalf("archived messages = %v", got)
	}
}

// swapTurn ends the turn a mid-turn message was meant for just as it arrives,
// and gives the next turn time to start in its place.
func (p *sendPlatform) swapTurn(next func()) func() {
	return func() {
		p.set(func() { p.end(p.running) })
		if next != nil {
			p.set(next)
			return
		}
		for end := time.Now().Add(150 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
			up := false
			if p.set(func() { up = p.running != 0 }); up {
				return
			}
		}
	}
}

// Going back to a reading inside a topic shows only that topic, and a message
// of another one, or of somebody else's, is not there.
func TestChatTopicRoutes_MessagesAroundAReading(t *testing.T) {
	s, _, _ := newSendTest(t)
	id, other := s.topic(t, obj{"title": "가"}), s.topic(t, obj{"title": "나"})
	s.activate(t, id, 0, "")
	for i := range 4 {
		s.send(t, 1, 202, obj{"content": fmt.Sprintf("주제 %d", i), "topic_id": id})
		s.engine.Wait()
		s.send(t, 1, 202, obj{"content": "일반"})
		s.engine.Wait()
	}
	ids := func(page obj) (out []int64) {
		for _, m := range page["messages"].([]any) {
			out = append(out, int64(m.(obj)["id"].(float64)))
		}
		return out
	}
	get := func(topic int64, query string, want int) obj {
		t.Helper()
		return s.call(t, 1, http.MethodGet, topicPath(topic, "/messages?"+query), nil, want)
	}
	all := ids(get(id, "limit=100", 200))
	if len(all) != 8 {
		t.Fatalf("topic has %v", all)
	}
	page := get(id, fmt.Sprintf("around=%d&limit=4", all[3]), 200)
	if !sameIDs(ids(page), all[1:6]) || page["has_more"] != true || page["has_newer"] != true {
		t.Fatalf("around = %v", page)
	}
	page = get(id, fmt.Sprintf("after=%d", all[5]), 200)
	if !sameIDs(ids(page), all[6:]) || page["has_newer"] != nil {
		t.Fatalf("after = %v", page)
	}
	general := ids(s.call(t, 1, http.MethodGet, "/api/chat", nil, 200))[2]
	get(id, fmt.Sprintf("around=%d", general), 404)
	get(other, fmt.Sprintf("around=%d", all[3]), 404)
	s.call(t, 2, http.MethodGet, topicPath(id, fmt.Sprintf("/messages?around=%d", all[3])), nil, 404)
}

// The turn a message is offered to can end on the way there. It must not reach
// the next one, which answers another topic.
func TestChatSteer_TurnChangesOnTheWay(t *testing.T) {
	t.Run("another topic's waiting message", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		p.held, p.steer = true, "apply"
		a, b := s.topic(t, obj{"title": "가"}), s.topic(t, obj{"title": "나"})
		s.activate(t, a, 0, "")
		s.send(t, 1, 202, obj{"content": "a1", "topic_id": a})
		s.activate(t, b, a, "waiting")
		if v := s.send(t, 1, 202, obj{"content": "b1", "topic_id": b}); v.Queued == nil {
			t.Fatalf("b1 = %+v", v)
		}
		s.activate(t, a, b, "waiting")
		p.set(func() { p.onSteer = p.swapTurn(nil) })
		a2 := obj{"content": "a2", "topic_id": a, "client_key": "a2"}
		s.refused(t, 1, http.MethodPost, "/api/chat/messages", a2, 409, "queue_full")
		p.finish()
		s.engine.Wait()
		if len(p.steeredInto) != 0 {
			t.Fatalf("a2 reached turn %v of %q", p.steeredInto, p.prompts)
		}
		// It was not sent, so the same key sends it now.
		p.set(func() { p.onSteer = nil })
		if v := s.send(t, 1, 202, a2); v.Message == nil || v.Message.TopicID != a {
			t.Fatalf("a2 again = %+v", v)
		}
		s.engine.Wait()
		p.wantRan(t, 3, 0)
	})
	t.Run("an investigation", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		p.held, p.steer = true, "apply"
		s.send(t, 1, 202, obj{"content": "g1"})
		s.topic(t, obj{"title": "주제", "investigate": true})
		p.set(func() { p.onSteer = p.swapTurn(nil) })
		if v := s.send(t, 1, 202, obj{"content": "g2"}); v.Queued == nil {
			t.Fatalf("g2 = %+v", v)
		}
		p.finish()
		s.engine.Wait()
		p.wantRan(t, 3, 0)
	})
	t.Run("a turn of the session's own", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		p.held, p.steer = true, "apply"
		a := s.topic(t, obj{"title": "가"})
		s.activate(t, a, 0, "")
		s.send(t, 1, 202, obj{"content": "a1", "topic_id": a})
		p.set(func() { p.onSteer = p.swapTurn(func() { p.start("loop") }) })
		if v := s.send(t, 1, 202, obj{"content": "a2", "topic_id": a}); v.Queued == nil {
			t.Fatalf("a2 = %+v", v)
		}
		p.finish()
		s.engine.Wait()
		for range 3 {
			getChat(t, s, 1)
			s.engine.Wait()
		}
		if prompts, steered := p.ran(); len(prompts) != 3 || len(steered) != 0 || !strings.HasSuffix(prompts[2], "a2") {
			t.Fatalf("turns = %q, steered %q", prompts, steered)
		}
	})
}

// A general message is for the reply the person sees being written. It waits out
// a turn the session started by itself, already up or coming in between, once
// the person has topics such a turn could be about.
func TestChatSteer_GeneralMessageKeepsOutOfTheSessionsOwnTurn(t *testing.T) {
	t.Run("coming in between", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		s.topic(t, obj{"title": "대기 주제"})
		p.held, p.steer = true, "apply"
		s.send(t, 1, 202, obj{"content": "g1"})
		p.set(func() { p.onSteer = p.swapTurn(func() { p.start("loop") }) })
		if v := s.send(t, 1, 202, obj{"content": "g2"}); v.Queued == nil {
			t.Fatalf("g2 = %+v", v)
		}
		p.finish()
		s.engine.Wait()
		for range 3 {
			getChat(t, s, 1)
			s.engine.Wait()
		}
		if prompts, steered := p.ran(); len(prompts) != 3 || len(steered) != 0 || prompts[2] != "g2" {
			t.Fatalf("turns = %q, steered %q", prompts, steered)
		}
	})
	t.Run("already up", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		s.topic(t, obj{"title": "대기 주제"})
		s.send(t, 1, 202, obj{"content": "g1"})
		s.engine.Wait()
		p.set(func() { p.held, p.steer = true, "apply"; p.start("loop") })
		if v := s.send(t, 1, 202, obj{"content": "g2"}); v.Queued == nil {
			t.Fatalf("g2 = %+v", v)
		}
		// Seen being followed, it still is not the person's.
		if v := getChat(t, s, 1); v.Queued == nil {
			t.Fatalf("chat = %+v", v)
		}
		p.finish()
		s.engine.Wait()
		for range 3 {
			getChat(t, s, 1)
			s.engine.Wait()
		}
		if prompts, steered := p.ran(); len(prompts) != 3 || len(steered) != 0 || prompts[2] != "g2" {
			t.Fatalf("turns = %q, steered %q", prompts, steered)
		}
	})
	t.Run("its own turn", func(t *testing.T) {
		s, p, _ := newSendTest(t)
		s.topic(t, obj{"title": "대기 주제"})
		p.held, p.steer = true, "apply"
		s.send(t, 1, 202, obj{"content": "g1"})
		if v := s.send(t, 1, 202, obj{"content": "g2"}); v.Message == nil {
			t.Fatalf("g2 = %+v", v)
		}
		p.wantRan(t, 1, 1)
	})
}

// With its own turn still up a topic's message goes in, and one that repeats
// the words on purpose is not lost to the platform's own replay.
func TestChatSteer_IntoItsOwnTopic(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held, p.steer = true, "apply"
	a := s.topic(t, obj{"title": "가"})
	s.activate(t, a, 0, "")
	s.send(t, 1, 202, obj{"content": "a1", "topic_id": a})
	if v := s.send(t, 1, 202, obj{"content": "더", "topic_id": a, "client_key": "k1"}); v.Message == nil || v.Message.TopicID != a {
		t.Fatalf("steered = %+v", v)
	}
	p.wantRan(t, 1, 1)
	if v := s.send(t, 1, 202, obj{"content": "더", "topic_id": a, "client_key": "k2"}); v.Queued == nil {
		t.Fatalf("meant again = %+v", v)
	}
	p.finish()
	s.engine.Wait()
	p.wantRan(t, 2, 1)
}
