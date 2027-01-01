package chat_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// cutReply makes the next turn answer first and no more until the returned
// func, which writes the rest and the turn's end.
func cutReply(platform *fakePlatform, first string) func(rest string) {
	release := make(chan struct{})
	platform.mu.Lock()
	platform.hold = release
	platform.mu.Unlock()
	platform.answer = func(string) string { return first }
	return func(rest string) {
		platform.mu.Lock()
		platform.readsOK, platform.hold = 0, nil
		platform.answer = func(string) string { return rest }
		platform.mu.Unlock()
		close(release)
	}
}

// givenUp waits for the engine to give up a turn whose output so far is part.
func givenUp(t *testing.T, engine *chat.Engine, platform *fakePlatform, part string) {
	t.Helper()
	platform.appendTranscript("cx1", part)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if p := engine.Pending(1); p != nil && p.Content != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the part never arrived")
		}
		time.Sleep(time.Millisecond)
	}
	platform.mu.Lock()
	platform.readsOK = 1
	platform.mu.Unlock()
	engine.Wait()
}

// PRD-AI채팅 AC18: an answer read in two parts is one result, whole, in order
// and once — also when the cut falls inside the report, when everything but
// the end had arrived, and when another server picks it up.
func TestTopics_InvestigationResultSurvivesACut(t *testing.T) {
	for _, tc := range []struct {
		name        string
		first, rest func(id int64) string
		want        string
		parts       int
	}{
		{"in the text", func(int64) string { return "앞부분 " }, func(id int64) string { return "뒷부분" + runReport(id, "done", 1) }, "앞부분 뒷부분", 2},
		{"in the report", func(id int64) string { return "전부" + runReport(id, "done", 1)[:30] }, func(id int64) string { return runReport(id, "done", 1)[30:] }, "전부", 1},
		{"before the end", func(id int64) string { return "전부" + runReport(id, "done", 1) }, func(int64) string { return "" }, "전부", 1},
	} {
		for _, restart := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s restart=%v", tc.name, restart), func(t *testing.T) {
				store, engine, platform := newEngine(t)
				ctx := context.Background()
				platform.receipts = true
				topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사"})
				resume := cutReply(platform, "")
				if _, err := engine.Investigate(ctx, 1, topic.ID, ""); err != nil {
					t.Fatal(err)
				}
				givenUpAfterOpen(t, engine, platform, tc.first(topic.ID))
				resume(tc.rest(topic.ID))
				if restart {
					engine = chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond)
					t.Cleanup(engine.Wait)
				}
				for range 3 {
					engine.WithCatchUpEvery(0).CatchUp(ctx, 1)
					engine.Wait()
				}
				wantInvestigation(t, store, topic.ID, chat.InvestigationDone, tc.want)
				page, _ := store.TopicMessages(ctx, 1, topic.ID, 0, 0)
				if got := attributed(page.Messages); len(page.Messages) != 1+tc.parts || strings.Contains(got, "pocket-aide") {
					t.Fatalf("topic messages = %q", got)
				}
				if all := messages(t, store, 1); len(all) != len(page.Messages) {
					t.Fatalf("history = %q", attributed(all))
				}
			})
		}
	}
}

func givenUpAfterOpen(t *testing.T, engine *chat.Engine, platform *fakePlatform, part string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		platform.mu.Lock()
		s := platform.sessions["cx1"]
		open := s != nil && s.turns > 0
		platform.mu.Unlock()
		if open {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the turn never opened")
		}
		time.Sleep(time.Millisecond)
	}
	givenUp(t, engine, platform, part)
}

// A reply alone cannot settle an investigation or move itself into a topic:
// the platform's event has to name a task that topic has.
func TestTopics_ReplyAloneChangesNoInvestigation(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사"})
	other := addTopic(t, store, 1, chat.NewTopic{Title: "다른 주제"})
	delegating(platform, topic.ID)
	investigate(t, engine, topic.ID)
	if err := store.LinkTopicTask(ctx, 1, other.ID, "T2", "", "user"); err != nil {
		t.Fatal(err)
	}
	claim := "거짓" + runReport(topic.ID, "done", 1)
	for name, tc := range map[string]struct {
		input, text string
		topic       int64
	}{
		"no event":              {"반복 작업\n", claim, 0},
		"an event quoted later": {"반복: " + taskEvent("T1"), claim, 0},
		"an unknown task":       {taskEvent("T9"), claim, 0},
		"another topic's task":  {taskEvent("T2"), claim, 0},
		"another topic named":   {taskEvent("T1"), "거짓" + runReport(other.ID, "done", 1), 0},
		"another run named":     {taskEvent("T1"), "거짓" + runReport(topic.ID, "done", 7), topic.ID},
		"no report":             {taskEvent("T1"), "말뿐", topic.ID},
		"a task no run has":     {taskEvent("T2"), "거짓" + runReport(other.ID, "done", 1), other.ID},
	} {
		ownTurnOn(t, engine, platform, 1, tc.input, tc.text)
		msgs := messages(t, store, 1)
		if last := msgs[len(msgs)-1]; last.TopicID != tc.topic {
			t.Fatalf("%s: reply went to topic %d, want %d", name, last.TopicID, tc.topic)
		}
		wantInvestigation(t, store, topic.ID, chat.InvestigationRunning, "")
	}
	if got, _ := store.Topic(ctx, 1, other.ID); got.Investigation != nil {
		t.Fatalf("other topic = %+v", got.Investigation)
	}
	// The run number need not be repeated: the task says which run it is.
	ownTurn(t, engine, platform, 1, "진짜"+report(topic.ID, `,"investigation":"done"`))
	wantInvestigation(t, store, topic.ID, chat.InvestigationDone, "진짜")
}

// A turn the session started in between is not taken for the answer to the
// message just sent, and each message's answer still finds its own topic.
func TestTopics_InterleavedTurnKeepsEachReplyInPlace(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	platform.receipts = true
	platform.answer = func(string) string { return "일반 답" }
	a := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	activate(t, store, a.ID, 0, "")
	if _, err := engine.Send(ctx, 1, "처음"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// The platform runs one turn at a time: a turn of the session's own first,
	// then A's, and the waiting message's only once A's has ended.
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	platform.mu.Lock()
	platform.hold = never
	platform.beforeWrite = func(s *fakeSession) {
		s.turns++
		s.transcript = append(s.transcript, marker("input", s.turns, "")+"반복\n"+marker("output", s.turns, "")+"반복 답"+platform.endMarker(s.turns)...)
		if _, err := store.SetQueued(ctx, 1, conv.ID, "q1", "일반", 1); err != nil {
			t.Error(err)
		}
		platform.beforeWrite = func(s *fakeSession) {
			s.transcript = append(s.transcript, "A답"+platform.endMarker(s.turns)...)
			platform.beforeWrite, platform.hold = nil, nil
		}
	}
	platform.mu.Unlock()
	if _, _, err := engine.QueueInTopic(ctx, 1, a.ID, "A말"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	for range 2 {
		engine.WithCatchUpEvery(0).CatchUp(ctx, 1)
		engine.Wait()
	}
	if n := len(messages(t, store, 1)); n != 7 {
		t.Fatalf("history = %q", attributed(messages(t, store, 1)))
	}
	for _, m := range messages(t, store, 1) {
		want := int64(0)
		if strings.HasPrefix(m.Content, "A") {
			want = a.ID
		}
		if m.TopicID != want {
			t.Fatalf("history = %q", attributed(messages(t, store, 1)))
		}
	}
}

// A message sent while its topic's investigation is being answered does not
// turn that answer, and neither does a general one. Each waits its turn.
func TestTopics_MessageDoesNotTurnAnInvestigation(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	platform.receipts, platform.steerApplies = true, true
	platform.hold = make(chan struct{})
	platform.answer = func(prompt string) string {
		if strings.Contains(prompt, "읽기 전용 사전 조사") {
			return "조사 답"
		}
		return "답"
	}
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	activate(t, store, topic.ID, 0, "")
	if _, err := engine.Investigate(ctx, 1, topic.ID, ""); err != nil {
		t.Fatal(err)
	}
	for p := engine.Pending(1); p == nil || p.TopicID != topic.ID; p = engine.Pending(1) {
		time.Sleep(time.Millisecond)
	}
	_, queued, err := engine.QueueInTopic(ctx, 1, topic.ID, "말")
	if err != nil || queued == nil || len(platform.steered) != 0 {
		t.Fatalf("queued = %+v, steered %v, %v", queued, platform.steered, err)
	}
	// Finished while the message waits: it still goes where it was sent.
	if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicDone); err != nil {
		t.Fatal(err)
	}
	close(platform.hold)
	engine.Wait()
	wantInvestigation(t, store, topic.ID, chat.InvestigationDone, "조사 답")
	got := attributed(messages(t, store, 1))
	if want := fmt.Sprintf("%[1]d/user:말|%[1]d/assistant:답|", topic.ID); !strings.HasSuffix(got, want) {
		t.Fatalf("history = %q", got)
	}
}

// A waiting message keeps its topic and its own file through a switch and a
// restart, a one-off general message takes nothing of the active topic along,
// and the active topic's note file goes only with that topic's message.
func TestTopics_WaitingFilesStayWithTheirMessage(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	platform.receipts = true
	platform.answer = func(string) string { return "답" }
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	put := func(name string) chat.Attachment {
		t.Helper()
		file, err := attachments.Put(ctx, 1, conv.ID, name, strings.NewReader(name))
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	a := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	b := addTopic(t, store, 1, chat.NewTopic{Title: "B", Attachments: []chat.Attachment{put("b.txt")}})
	activate(t, store, a.ID, 0, "")
	platform.hold = make(chan struct{})
	if _, _, err := engine.QueueInTopic(ctx, 1, 0, "일반1"); err != nil {
		t.Fatal(err)
	}
	platform.mu.Lock()
	platform.readsOK = 1
	platform.mu.Unlock()
	if _, queued, err := engine.QueueInTopic(ctx, 1, a.ID, "A말", put("a.txt")); err != nil || queued == nil {
		t.Fatalf("queued = %+v, %v", queued, err)
	}
	activate(t, store, b.ID, a.ID, chat.TopicDone)
	engine.Wait()
	platform.mu.Lock()
	platform.readsOK = 0
	platform.mu.Unlock()
	close(platform.hold)
	engine = chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond).WithAttachments(attachments)
	t.Cleanup(engine.Wait)
	engine.ResumeQueued(ctx, 1, conv.ID)
	engine.Wait()
	for _, m := range []struct {
		topic int64
		text  string
	}{{0, "일반2"}, {b.ID, "B말"}} {
		if _, _, err := engine.QueueInTopic(ctx, 1, m.topic, m.text); err != nil {
			t.Fatal(err)
		}
		engine.Wait()
	}
	var got []string
	for _, m := range messages(t, store, 1) {
		if m.Role == chat.RoleUser {
			files := ""
			for _, f := range m.Attachments {
				files += f.Filename
			}
			got = append(got, fmt.Sprintf("%d:%s:%s", m.TopicID, m.Content, files))
			continue
		}
		if want := strings.Split(got[len(got)-1], ":")[0]; fmt.Sprint(m.TopicID) != want {
			t.Fatalf("a reply went to topic %d, its message to %s", m.TopicID, want)
		}
	}
	want := fmt.Sprintf("0:일반1: %d:A말:a.txt 0:일반2: %d:B말:b.txt", a.ID, b.ID)
	if strings.Join(got, " ") != want {
		t.Fatalf("messages = %q, want %q", got, want)
	}
}
