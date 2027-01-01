package chat_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

func addTopic(t *testing.T, store *chat.Store, userID int64, in chat.NewTopic) chat.Topic {
	t.Helper()
	conv, err := store.Conversation(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	topic, err := store.CreateTopic(context.Background(), userID, conv.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	return topic
}

func topicIDs(t *testing.T, store *chat.Store, userID int64, query string) string {
	t.Helper()
	topics, err := store.Topics(context.Background(), userID, query)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, topic := range topics {
		out = append(out, fmt.Sprintf("%s:%s", topic.State, topic.Title))
	}
	return strings.Join(out, " ")
}

func activate(t *testing.T, store *chat.Store, topic, expected int64, resolution string) {
	t.Helper()
	if _, err := store.ActivateTopic(context.Background(), 1, topic, expected, resolution); err != nil {
		t.Fatal(err)
	}
}

func attributed(msgs []chat.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&b, "%d/%s:%s|", m.TopicID, m.Role, strings.ReplaceAll(m.Content, "\n", " "))
	}
	return b.String()
}

func report(topicID int64, rest string) string {
	return fmt.Sprintf("\n<!--pocket-aide-topic {\"topic_id\":%d%s} -->", topicID, rest)
}

// PRD-AI채팅 AC17: registering is explicit, allows a repeated title, keeps the
// waiting order and is idempotent per client key.
func TestTopics_RegisterAndOrder(t *testing.T) {
	store, _, platform := newEngine(t)
	ctx := context.Background()
	a := addTopic(t, store, 1, chat.NewTopic{Title: "같은 이름", ClientKey: "k1"})
	b := addTopic(t, store, 1, chat.NewTopic{Title: "같은 이름"})
	c := addTopic(t, store, 1, chat.NewTopic{Note: "먼저 볼 것", Front: true})
	if again := addTopic(t, store, 1, chat.NewTopic{Title: "같은 이름", ClientKey: "k1"}); again.ID != a.ID {
		t.Fatalf("a repeated key made topic %d, want %d", again.ID, a.ID)
	}
	if a.ID == b.ID {
		t.Fatal("the same title has to make a second topic")
	}
	if c.TitleSource != "auto" || c.PendingNotes != 1 {
		t.Fatalf("topic from a note = %+v", c)
	}
	if got := topicIDs(t, store, 1, ""); got != "waiting:먼저 볼 것 waiting:같은 이름 waiting:같은 이름" {
		t.Fatalf("order = %q", got)
	}
	if err := store.ReorderTopics(ctx, 1, []int64{b.ID, c.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReorderTopics(ctx, 1, []int64{b.ID, a.ID}); !errors.Is(err, chat.ErrTopicOrderChanged) {
		t.Fatalf("a stale order = %v", err)
	}
	if err := store.ReorderTopics(ctx, 1, []int64{b.ID, b.ID, a.ID}); !errors.Is(err, chat.ErrTopicOrderChanged) {
		t.Fatalf("a doubled id = %v", err)
	}
	topics, _ := store.Topics(ctx, 1, "")
	if topics[0].ID != b.ID || topics[1].ID != c.ID || topics[2].ID != a.ID {
		t.Fatalf("reordered = %+v", topics)
	}
	if _, err := store.CreateTopic(ctx, 1, 1, chat.NewTopic{Title: "  "}); !errors.Is(err, chat.ErrTopicEmpty) {
		t.Fatalf("an empty topic = %v", err)
	}
	if platform.created != 0 {
		t.Fatal("registering a topic reached the platform")
	}
}

// PRD-AI채팅 AC19: one active topic, and replacing it needs the person's choice
// made on the topic they were looking at. A refusal changes nothing.
func TestTopics_SwitchNeedsAResolution(t *testing.T) {
	store, _, _ := newEngine(t)
	ctx := context.Background()
	a := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	b := addTopic(t, store, 1, chat.NewTopic{Title: "B"})
	c := addTopic(t, store, 1, chat.NewTopic{Title: "C"})
	activate(t, store, a.ID, 0, "")
	for _, tc := range []struct {
		expected   int64
		resolution string
		want       error
	}{
		{a.ID, "", chat.ErrTopicResolution},
		{a.ID, "active", chat.ErrTopicResolution},
		{0, "done", chat.ErrTopicActiveChanged},
		{c.ID, "done", chat.ErrTopicActiveChanged},
	} {
		if _, err := store.ActivateTopic(ctx, 1, b.ID, tc.expected, tc.resolution); !errors.Is(err, tc.want) {
			t.Fatalf("activate(%d, %q) = %v, want %v", tc.expected, tc.resolution, err, tc.want)
		}
	}
	if got := topicIDs(t, store, 1, ""); got != "active:A waiting:B waiting:C" {
		t.Fatalf("after refusals = %q", got)
	}
	activate(t, store, b.ID, a.ID, chat.TopicHeld)
	activate(t, store, c.ID, b.ID, chat.TopicWaiting)
	if got := topicIDs(t, store, 1, ""); got != "active:C waiting:B held:A" {
		t.Fatalf("after switches = %q", got)
	}
	activate(t, store, a.ID, c.ID, chat.TopicDone)
	if got := topicIDs(t, store, 1, ""); got != "active:A waiting:B done:C" {
		t.Fatalf("after resuming = %q", got)
	}
	status, err := store.TopicStatus(ctx, 1)
	if err != nil || status.ActiveID != a.ID || status.Waiting != 1 || status.Held != 0 {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

// Another person's topic is not found by any route into it.
func TestTopics_AreTheOwners(t *testing.T) {
	store, engine, _ := newEngine(t)
	ctx := context.Background()
	mine := addTopic(t, store, 1, chat.NewTopic{Title: "내 주제", Note: "메모"})
	checks := map[string]error{}
	_, checks["read"] = store.Topic(ctx, 2, mine.ID)
	_, checks["rename"] = store.RenameTopic(ctx, 2, mine.ID, "x")
	_, checks["state"] = store.SetTopicState(ctx, 2, mine.ID, chat.TopicDone)
	_, checks["activate"] = store.ActivateTopic(ctx, 2, mine.ID, 0, "")
	_, checks["note"] = store.AddTopicNote(ctx, 2, mine.ID, chat.NewNote{Content: "x"})
	_, checks["messages"] = store.TopicMessages(ctx, 2, mine.ID, 0, 0)
	_, checks["investigate"] = engine.Investigate(ctx, 2, mine.ID, "")
	_, _, checks["send"] = engine.QueueInTopic(ctx, 2, mine.ID, "x")
	checks["link"] = store.LinkTopicTask(ctx, 2, mine.ID, "T1", "", "user")
	for name, err := range checks {
		if !errors.Is(err, chat.ErrTopicNotFound) {
			t.Errorf("%s = %v, want ErrTopicNotFound", name, err)
		}
	}
	if got := topicIDs(t, store, 2, ""); got != "" {
		t.Fatalf("user 2 lists %q", got)
	}
}

// PRD-AI채팅 AC18·AC20: a topic's notes go with its first message and only
// then, the reply is kept under the topic, and its report becomes the summary,
// the title and a suggestion — never a move.
func TestTopics_MessageCarriesNotesAndReplyIsAttributed(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.receipts = true
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Note: "등록할 때 적은 메모"})
	platform.answer = func(prompt string) string {
		if !strings.Contains(prompt, "주제 #") {
			return "일반 답"
		}
		return "주제 답" + report(topic.ID, `,"title":"정한 제목","wrap_up":true,"summary":{"agreed":"합의함","open":"남음"}`)
	}
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "x"); !errors.Is(err, chat.ErrTopicNotActive) {
		t.Fatalf("send to a waiting topic = %v", err)
	}
	if _, err := engine.Send(ctx, 1, "일반"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	activate(t, store, topic.ID, 0, "")
	for _, text := range []string{"첫 말", "둘째 말"} {
		if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, text); err != nil {
			t.Fatal(err)
		}
		engine.Wait()
	}
	prompts := platform.session("cx1").prompts
	if prompts[0] != "일반" {
		t.Fatalf("a general message was changed: %q", prompts[0])
	}
	if !strings.Contains(prompts[1], "등록할 때 적은 메모") || !strings.HasSuffix(prompts[1], "첫 말") {
		t.Fatalf("first topic prompt = %q", prompts[1])
	}
	if strings.Contains(prompts[2], "등록할 때 적은 메모") {
		t.Fatalf("the note went twice: %q", prompts[2])
	}
	want := fmt.Sprintf("0/user:일반|0/assistant:일반 답|%[1]d/user:첫 말|%[1]d/assistant:주제 답|%[1]d/user:둘째 말|%[1]d/assistant:주제 답|", topic.ID)
	if got := attributed(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	page, err := store.TopicMessages(ctx, 1, topic.ID, 0, 3)
	if err != nil || len(page.Messages) != 3 || !page.HasMore {
		t.Fatalf("topic page = %+v, %v", page, err)
	}
	got, err := store.Topic(ctx, 1, topic.ID)
	if err != nil || got.State != chat.TopicActive || got.Proposal != "wrap_up" || got.Title != "정한 제목" ||
		got.Summary == nil || got.Summary.Agreed != "합의함" || got.Summary.Stale || got.PendingNotes != 0 {
		t.Fatalf("topic = %+v summary %+v, %v", got, got.Summary, err)
	}
	if topicIDs(t, store, 1, "합의함") == "" || topicIDs(t, store, 1, "없는 말") != "" {
		t.Fatal("the archive search does not follow the summary")
	}
	// Resuming puts the summary in front of the session again.
	if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicDone); err != nil {
		t.Fatal(err)
	}
	activate(t, store, topic.ID, 0, "")
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "다시"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if last := platform.session("cx1").prompts[3]; !strings.Contains(last, "- 합의: 합의함") {
		t.Fatalf("resumed prompt = %q", last)
	}
}

// The session that had the topic's talk is gone: the next message of the topic
// tells the new one what it came to, once, whichever message opened it. Nothing
// of a topic that has not started goes along.
func TestTopics_NewSessionIsToldTheActiveTopic(t *testing.T) {
	for name, first := range map[string]string{"opened by the topic": "", "opened by a general message": "일반"} {
		t.Run(name, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			platform.receipts = true
			ctx := context.Background()
			topic := addTopic(t, store, 1, chat.NewTopic{Title: "주제", Note: "시작한 주제의 메모"})
			held := addTopic(t, store, 1, chat.NewTopic{Title: "보류", Note: "보류 메모"})
			addTopic(t, store, 1, chat.NewTopic{Title: "대기", Note: "대기 메모"})
			if _, err := store.SetTopicState(ctx, 1, held.ID, chat.TopicHeld); err != nil {
				t.Fatal(err)
			}
			platform.answer = func(prompt string) string {
				return "답" + report(topic.ID, `,"summary":{"agreed":"합의함","open":"남음"}`)
			}
			say := func(topicID int64, text string) {
				t.Helper()
				if _, _, err := engine.QueueInTopic(ctx, 1, topicID, text); err != nil {
					t.Fatal(err)
				}
				engine.Wait()
			}
			activate(t, store, topic.ID, 0, "")
			say(topic.ID, "하나")
			say(topic.ID, "둘")
			if got := platform.session("cx1").prompts[1]; strings.Contains(got, "합의함") {
				t.Fatalf("the same session was told again: %q", got)
			}

			platform.mu.Lock()
			delete(platform.sessions, "cx1")
			platform.mu.Unlock()
			if first != "" {
				say(0, first)
			}
			say(topic.ID, "셋")
			say(topic.ID, "넷")
			prompts := platform.session("cx2").prompts
			if first != "" {
				if prompts[0] != first {
					t.Fatalf("a general message was changed: %q", prompts[0])
				}
				prompts = prompts[1:]
			}
			if len(prompts) != 2 || strings.Count(prompts[0], "- 합의: 합의함") != 1 || !strings.HasSuffix(prompts[0], "셋") {
				t.Fatalf("prompts = %q, want the summary with the first", prompts)
			}
			if strings.Contains(prompts[1], "합의함") {
				t.Fatalf("the summary went twice: %q", prompts[1])
			}
			for _, p := range prompts {
				if strings.Contains(p, "메모: ") {
					t.Fatalf("a note went along: %q", p)
				}
			}
			for _, id := range []int64{held.ID, held.ID + 1} {
				if other, err := store.Topic(ctx, 1, id); err != nil || other.PendingNotes != 1 {
					t.Fatalf("topic %d has %d notes waiting, %v", id, other.PendingNotes, err)
				}
			}
		})
	}
}

// The write to the new session is lost: written again under its key it is the
// same prompt, summary and all.
func TestTopics_NewSessionIsToldOnceWhenTheWriteIsLost(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.receipts = true
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "주제"})
	platform.answer = func(string) string { return "답" + report(topic.ID, `,"summary":{"agreed":"합의함"}`) }
	activate(t, store, topic.ID, 0, "")
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "하나"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	platform.mu.Lock()
	delete(platform.sessions, "cx1")
	platform.dropWrites = 1
	platform.mu.Unlock()
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "둘"); err == nil {
		t.Fatal("the lost write was answered")
	}
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "둘"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if prompts := platform.session("cx2").prompts; len(prompts) != 1 || strings.Count(prompts[0], "- 합의: 합의함") != 1 {
		t.Fatalf("prompts = %q", prompts)
	}
	platform.mu.Lock()
	defer platform.mu.Unlock()
	if len(platform.keys) != 2 {
		t.Fatalf("%d turn keys, want the repeat under its first", len(platform.keys))
	}
}

// PRD-AI채팅 AC20: switching topics while a reply is being written, and a
// message that waited behind it, both keep the topic they were sent in. This
// holds with and without the platform's turn numbers.
func TestTopics_AttributionSurvivesASwitch(t *testing.T) {
	for _, receipts := range []bool{true, false} {
		t.Run(fmt.Sprintf("receipts=%v", receipts), func(t *testing.T) {
			store, engine, platform := newEngine(t)
			platform.receipts = receipts
			platform.steerApplies = true
			platform.hold = make(chan struct{})
			platform.answer = func(string) string { return "답" }
			ctx := context.Background()
			a := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
			b := addTopic(t, store, 1, chat.NewTopic{Title: "B"})
			activate(t, store, a.ID, 0, "")
			if _, _, err := engine.QueueInTopic(ctx, 1, a.ID, "A말"); err != nil {
				t.Fatal(err)
			}
			if p := engine.Pending(1); p == nil || p.TopicID != a.ID {
				t.Fatalf("pending = %+v", p)
			}
			activate(t, store, b.ID, a.ID, chat.TopicHeld)
			_, queued, err := engine.QueueInTopic(ctx, 1, b.ID, "B말")
			if err != nil || queued == nil || queued.TopicID != b.ID {
				t.Fatalf("queued = %+v, %v", queued, err)
			}
			if len(platform.steered) != 0 {
				t.Fatalf("a message of another topic turned the reply: %v", platform.steered)
			}
			if _, err := store.SetTopicState(ctx, 1, b.ID, chat.TopicWaiting); err != nil {
				t.Fatal(err)
			}
			close(platform.hold)
			engine.Wait()
			want := fmt.Sprintf("%[1]d/user:A말|%[1]d/assistant:답|%[2]d/user:B말|%[2]d/assistant:답|", a.ID, b.ID)
			if got := attributed(messages(t, store, 1)); got != want {
				t.Fatalf("history = %q, want %q", got, want)
			}
		})
	}
}

// A server that restarts mid-reply finds the topic again from the turn number.
func TestTopics_AttributionSurvivesARestart(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.receipts = true
	platform.readsOK = 1
	platform.hold = make(chan struct{})
	platform.answer = func(string) string { return "늦은 답" }
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	activate(t, store, topic.ID, 0, "")
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "말"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	platform.mu.Lock()
	platform.readsOK = 0
	platform.mu.Unlock()
	close(platform.hold)
	restarted := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond)
	restarted.CatchUp(ctx, 1)
	restarted.Wait()
	msgs := messages(t, store, 1)
	last := msgs[len(msgs)-1]
	if last.TopicID != topic.ID || last.Content != "늦은 답" {
		t.Fatalf("history = %q", attributed(msgs))
	}
}

// PRD-AI채팅 AC18: an investigation waits for the session to be free, keeps the
// topic waiting, and a worker's later result lands on the topic it names.
func TestTopics_Investigation(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.receipts = true
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사할 것", Note: "참고"})
	platform.answer = func(prompt string) string {
		if strings.Contains(prompt, "읽기 전용 사전 조사") {
			return "맡겼습니다" + report(topic.ID, `,"investigation":"running","tasks":["T1"]`)
		}
		return "답"
	}
	platform.tasks = []string{"T1"}
	platform.hold = make(chan struct{})
	if _, err := engine.Send(ctx, 1, "일반"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Investigate(ctx, 1, topic.ID, "가격은?"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Investigate(ctx, 1, topic.ID, ""); !errors.Is(err, chat.ErrInvestigationActive) {
		t.Fatalf("a second request = %v", err)
	}
	close(platform.hold)
	engine.Wait()
	got, _ := store.Topic(ctx, 1, topic.ID)
	if got.State != chat.TopicWaiting || got.Investigation.State != chat.InvestigationRunning || got.PendingNotes != 1 {
		t.Fatalf("topic = %+v %+v", got, got.Investigation)
	}
	platform.mu.Lock()
	s := platform.sessions["cx1"]
	s.turns++
	s.transcript = append(s.transcript, marker("input", s.turns, "")+taskEvent("T1")+marker("output", s.turns, "")+
		"만 원입니다"+report(topic.ID, `,"investigation":"done"`)+platform.endMarker(s.turns)...)
	platform.mu.Unlock()
	engine.WithCatchUpEvery(0).CatchUp(ctx, 1)
	engine.Wait()
	got, _ = store.Topic(ctx, 1, topic.ID)
	if got.Investigation.State != chat.InvestigationDone || got.Investigation.Result != "만 원입니다" {
		t.Fatalf("investigation = %+v", got.Investigation)
	}
	page, _ := store.TopicMessages(ctx, 1, topic.ID, 0, 0)
	if len(page.Messages) != 3 || page.Messages[2].TopicKind != "investigation" {
		t.Fatalf("topic messages = %q", attributed(page.Messages))
	}
}

// A send the platform refuses fails the investigation where the person can see
// it, and asking again works.
func TestTopics_InvestigationFailureIsShownAndRetried(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사"})
	platform.writeStatus = 503
	if _, err := engine.Investigate(ctx, 1, topic.ID, ""); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got, _ := store.Topic(ctx, 1, topic.ID)
	if got.Investigation.State != chat.InvestigationFailed || got.Investigation.Result == "" {
		t.Fatalf("investigation = %+v", got.Investigation)
	}
	platform.mu.Lock()
	platform.writeStatus = 0
	platform.mu.Unlock()
	if _, err := engine.Investigate(ctx, 1, topic.ID, ""); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if got, _ = store.Topic(ctx, 1, topic.ID); got.Investigation.State != chat.InvestigationDone {
		t.Fatalf("retried investigation = %+v", got.Investigation)
	}
}

// A report naming somebody else's topic attributes nothing.
func TestTopics_ReportCannotReachAnotherUsersTopic(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	theirs := addTopic(t, store, 2, chat.NewTopic{Title: "남의 것"})
	platform.answer = func(string) string { return "답" + report(theirs.ID, `,"title":"바꿈","wrap_up":true`) }
	if _, err := engine.Send(ctx, 1, "일반"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if got := attributed(messages(t, store, 1)); got != "0/user:일반|0/assistant:답|" {
		t.Fatalf("history = %q", got)
	}
	if got, _ := store.Topic(ctx, 2, theirs.ID); got.Title != "남의 것" || got.LastMessageID != 0 {
		t.Fatalf("their topic = %+v", got)
	}
}

// PRD-AI채팅 AC18: a note's file outlives the transfer ceiling while the note
// waits, goes with the topic's first message, and is swept after that.
func TestTopics_NoteFilesWaitWithTheNote(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	file, err := attachments.Put(ctx, 1, conv.ID, "메모.txt", strings.NewReader("파일 내용"))
	if err != nil {
		t.Fatal(err)
	}
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "A", Attachments: []chat.Attachment{file}})
	attachments.WithClock(func() time.Time { return time.Now().Add(72 * time.Hour) })
	if err := attachments.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	activate(t, store, topic.ID, 0, "")
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "시작"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if len(platform.uploaded) != 1 {
		t.Fatalf("uploaded %d files, want the note's one", len(platform.uploaded))
	}
	if err := attachments.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(attachments.Dir()); len(left) != 0 {
		t.Fatalf("%d files left after the note was delivered", len(left))
	}
	got, _ := store.Topic(ctx, 1, topic.ID)
	if len(got.Notes) != 1 || len(got.Notes[0].Attachments) != 1 || !got.Notes[0].Delivered {
		t.Fatalf("notes = %+v", got.Notes)
	}
}

// A topic that never got a summary still goes on in another session: the last
// of its own talk goes along once, and nobody else's does.
func TestTopics_NewSessionIsToldTheTalkWithoutASummary(t *testing.T) {
	for name, held := range map[string]bool{"still active": false, "resumed after being held": true} {
		t.Run(name, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			platform.receipts = true
			ctx := context.Background()
			topic := addTopic(t, store, 1, chat.NewTopic{Title: "주제"})
			other := addTopic(t, store, 1, chat.NewTopic{Title: "다른 주제", Note: "안 보낸 메모"})
			theirs := addTopic(t, store, 2, chat.NewTopic{Title: "남의 주제"})
			platform.answer = func(prompt string) string {
				i := strings.LastIndex(prompt, "\n")
				return "답:" + prompt[i+1:]
			}
			say := func(user, topicID int64, text string) {
				t.Helper()
				if _, _, err := engine.QueueInTopic(ctx, user, topicID, text); err != nil {
					t.Fatal(err)
				}
				engine.Wait()
			}
			activate(t, store, other.ID, 0, "")
			say(1, other.ID, "다른쟁점")
			activate(t, store, topic.ID, other.ID, chat.TopicHeld)
			say(1, topic.ID, "첫쟁점")
			say(1, 0, "일반이야기")
			say(1, topic.ID, "둘째쟁점")
			if _, err := store.ActivateTopic(ctx, 2, theirs.ID, 0, ""); err != nil {
				t.Fatal(err)
			}
			say(2, theirs.ID, "남의쟁점")
			conv, err := store.Conversation(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if held {
				if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicHeld); err != nil {
					t.Fatal(err)
				}
				activate(t, store, topic.ID, 0, "")
				say(1, topic.ID, "돌아와서")
				prompts := platform.session(conv.PlatformSessionID).prompts
				if got := prompts[len(prompts)-1]; strings.Contains(got, "첫쟁점") {
					t.Fatalf("the session that was there was told again: %q", got)
				}
				if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicHeld); err != nil {
					t.Fatal(err)
				}
			}
			platform.mu.Lock()
			delete(platform.sessions, conv.PlatformSessionID)
			platform.mu.Unlock()
			say(1, 0, "새 세션")
			if held {
				activate(t, store, topic.ID, 0, "")
			}
			say(1, topic.ID, "셋째")
			say(1, topic.ID, "넷째")
			if conv, err = store.Conversation(ctx, 1); err != nil {
				t.Fatal(err)
			}
			prompts := platform.session(conv.PlatformSessionID).prompts
			if len(prompts) != 3 || prompts[0] != "새 세션" {
				t.Fatalf("prompts = %q", prompts)
			}
			for _, want := range []string{"사용자: 첫쟁점", "AI: 답:첫쟁점", "사용자: 둘째쟁점"} {
				if strings.Count(prompts[1], want) != 1 {
					t.Errorf("%q is not told once: %q", want, prompts[1])
				}
			}
			for _, never := range []string{"다른쟁점", "일반이야기", "남의쟁점", "안 보낸 메모", "새 세션"} {
				if strings.Contains(prompts[1], never) {
					t.Errorf("%q went along: %q", never, prompts[1])
				}
			}
			if strings.Contains(prompts[2], "첫쟁점") {
				t.Errorf("the talk went twice: %q", prompts[2])
			}
		})
	}
}

func TestTopics_TalkToldToANewSessionIsBounded(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.receipts = true
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "주제"})
	platform.answer = func(string) string { return strings.Repeat("긴답", 3000) }
	activate(t, store, topic.ID, 0, "")
	for i := range 8 {
		if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, fmt.Sprintf("질문%d.", i)); err != nil {
			t.Fatal(err)
		}
		engine.Wait()
	}
	platform.mu.Lock()
	delete(platform.sessions, "cx1")
	platform.mu.Unlock()
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "이어서"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got := platform.session("cx2").prompts[0]
	if len(got) > 28<<10 || !strings.Contains(got, "질문7.") || strings.Contains(got, "질문0.") || !strings.Contains(got, "(앞부분 줄임)") || !strings.HasSuffix(got, "이어서") {
		t.Fatalf("%d bytes: %.300q", len(got), got)
	}
}
