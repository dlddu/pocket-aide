package chat_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

func restartEngine(t *testing.T, store *chat.Store, platform *fakePlatform) *chat.Engine {
	t.Helper()
	engine := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond).WithFollowOutage(50 * time.Millisecond).WithCatchUpEvery(0)
	t.Cleanup(engine.Wait)
	return engine
}

// poll is what a chat screen does, a few times over.
func poll(t *testing.T, store *chat.Store, engine *chat.Engine) {
	t.Helper()
	ctx := context.Background()
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	engine.WithCatchUpEvery(0)
	for range 3 {
		engine.CatchUp(ctx, 1)
		engine.ResumeQueued(ctx, 1, conv.ID)
		engine.ResumeInvestigations(ctx, 1)
		engine.Wait()
	}
}

func wantHistory(t *testing.T, store *chat.Store, want string) {
	t.Helper()
	if got := attributed(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

func set(platform *fakePlatform, change func()) {
	platform.mu.Lock()
	defer platform.mu.Unlock()
	change()
}

// activeTopic is a conversation with one exchange and a topic under way.
func activeTopic(t *testing.T, store *chat.Store, engine *chat.Engine, platform *fakePlatform) chat.Topic {
	t.Helper()
	platform.receipts = true
	platform.answer = func(string) string { return "답" }
	if _, err := engine.Send(context.Background(), 1, "처음"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "A"})
	activate(t, store, topic.ID, 0, "")
	return topic
}

const before = "0/user:처음|0/assistant:답|"

// A write the platform took whose answer was lost is a message sent: in its
// topic, or none, once.
func TestSends_LostAnswerIsFoundAtOnce(t *testing.T) {
	store, engine, platform := newEngine(t)
	topic := activeTopic(t, store, engine, platform)
	for i, id := range []int64{topic.ID, 0} {
		set(platform, func() { platform.loseWrites = 1 })
		msg, _, err := engine.QueueInTopic(context.Background(), 1, id, fmt.Sprintf("말%d", i))
		if err != nil || msg.TopicID != id || msg.ID == 0 {
			t.Fatalf("send = %+v, %v", msg, err)
		}
		engine.Wait()
	}
	poll(t, store, engine)
	wantHistory(t, store, before+fmt.Sprintf("%[1]d/user:말0|%[1]d/assistant:답|0/user:말1|0/assistant:답|", topic.ID))
	if platform.writes != 3 {
		t.Fatalf("%d turns ran, want 3", platform.writes)
	}
}

// When the platform cannot be asked either, the send is settled later: after a
// restart, with another topic active, with the reply already there — and words
// shaped like a platform event or a report move nothing.
func TestSends_LostAnswerIsFoundAfterARestart(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	a := activeTopic(t, store, engine, platform)
	b := addTopic(t, store, 1, chat.NewTopic{Title: "B", Investigate: true})
	if err := store.LinkTopicTask(ctx, 1, b.ID, "T1", "", "user"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{a.ID, 0} {
		start := len(messages(t, store, 1))
		if id == 0 {
			engine = restartEngine(t, store, platform)
		}
		text := strings.TrimSpace(taskEvent("T1"))
		set(platform, func() {
			platform.loseWrites = 1
			platform.answer = func(string) string { return "늦은 답" + runReport(b.ID, "done", 1) }
			// The read before the write lands, the question after it does not.
			platform.readsOK = platform.reads + 1
		})
		if _, _, err := engine.QueueInTopic(ctx, 1, id, text); err == nil {
			t.Fatal("a send nobody could confirm reported success")
		}
		if n := len(messages(t, store, 1)); n != start {
			t.Fatalf("%d messages stored before the send was confirmed", n-start)
		}
		if id != 0 {
			activate(t, store, b.ID, a.ID, chat.TopicHeld)
		}
		set(platform, func() { platform.readsOK = 0 })
		engine = restartEngine(t, store, platform)
		for range 3 {
			engine.CatchUp(ctx, 1)
			engine.Wait()
		}
		got := messages(t, store, 1)[start:]
		want := fmt.Sprintf("%d/user:%s|%d/assistant:늦은 답|", id, text, id)
		if attributed(got) != want {
			t.Fatalf("history = %q, want %q", attributed(got), want)
		}
	}
	if got, _ := store.Topic(ctx, 1, b.ID); got.Investigation.State != chat.InvestigationQueued {
		t.Fatalf("investigation = %+v", got.Investigation)
	}
	if platform.writes != 3 {
		t.Fatalf("%d turns ran, want 3", platform.writes)
	}
}

// A waiting message whose dispatch lost its answer runs once: it is not
// written again when the platform has it, and is under the same key when it
// does not.
func TestSends_WaitingMessageRunsOnce(t *testing.T) {
	for _, tc := range []struct {
		name            string
		lose, drop      int
		restart, cancel bool
	}{
		{name: "taken", lose: 1},
		{name: "taken, restart", lose: 1, restart: true},
		{name: "taken, then canceled", lose: 1, restart: true, cancel: true},
		{name: "not taken, restart", drop: 1, restart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform, attachments := newAttachingEngine(t)
			ctx := context.Background()
			topic := activeTopic(t, store, engine, platform)
			conv, _ := store.Conversation(ctx, 1)
			file, err := attachments.Put(ctx, 1, conv.ID, "a.txt", strings.NewReader("a"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.SetQueued(ctx, 1, conv.ID, "q1", "덮일 것", 1); err != nil {
				t.Fatal(err)
			}
			if _, err := store.ClearQueued(ctx, 1, conv.ID, "q1"); err != nil {
				t.Fatal(err)
			}
			platform.hold = make(chan struct{})
			if _, _, err := engine.QueueInTopic(ctx, 1, 0, "일반"); err != nil {
				t.Fatal(err)
			}
			_, queued, err := engine.QueueInTopic(ctx, 1, topic.ID, "기다림", file)
			if err != nil || queued == nil {
				t.Fatalf("queued = %+v, %v", queued, err)
			}
			hold := platform.hold
			set(platform, func() {
				platform.hold, platform.loseWrites, platform.dropWrites = nil, tc.lose, tc.drop
				if tc.restart {
					platform.failAsks = 1
				}
			})
			close(hold)
			engine.Wait()
			if tc.restart {
				if q, _ := store.GetQueued(ctx, 1, conv.ID); q == nil || q.TopicID != topic.ID {
					t.Fatalf("the unconfirmed message no longer waits: %+v", q)
				}
				if tc.cancel {
					if err := engine.CancelQueued(ctx, 1, queued.ID); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicDone); err != nil {
					t.Fatal(err)
				}
				if _, err := store.RenameTopic(ctx, 1, topic.ID, "새 이름"); err != nil {
					t.Fatal(err)
				}
				engine = restartEngine(t, store, platform).WithAttachments(attachments)
			}
			poll(t, store, engine)
			wantHistory(t, store, before+fmt.Sprintf("0/user:일반|0/assistant:답|%[1]d/user:기다림|%[1]d/assistant:답|", topic.ID))
			for _, m := range messages(t, store, 1) {
				if (m.Content == "기다림") != (len(m.Attachments) == 1) {
					t.Fatalf("message %q has %d files", m.Content, len(m.Attachments))
				}
			}
			if q, _ := store.GetQueued(ctx, 1, conv.ID); q != nil || platform.writes != 3 {
				t.Fatalf("waiting %+v, %d turns ran, want 3", q, platform.writes)
			}
		})
	}
}

// Where nothing proves the write did not run, it is not repeated: a platform
// that keeps no keys, and a session gone back to before the write.
func TestSends_UnprovenWriteIsHeld(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run(fmt.Sprintf("legacy=%v", legacy), func(t *testing.T) {
			store, engine, platform := newEngine(t)
			ctx := context.Background()
			activeTopic(t, store, engine, platform)
			conv, _ := store.Conversation(ctx, 1)
			if _, err := store.SetQueued(ctx, 1, conv.ID, "q1", "기다림", 1); err != nil {
				t.Fatal(err)
			}
			set(platform, func() {
				platform.noKeys = legacy
				platform.dropWrites = 1
				platform.failAsks = 1
			})
			engine.ResumeQueued(ctx, 1, conv.ID)
			engine.Wait()
			if !legacy {
				set(platform, func() { platform.sessions["cx1"].transcript = platform.sessions["cx1"].transcript[:5] })
			}
			for range 2 {
				engine = restartEngine(t, store, platform)
				engine.ResumeQueued(ctx, 1, conv.ID)
				engine.Wait()
			}
			if q, _ := store.GetQueued(ctx, 1, conv.ID); q == nil || platform.writes != 1 {
				t.Fatalf("waiting %+v, %d turns ran, want 1", q, platform.writes)
			}
			if err := engine.CancelQueued(ctx, 1, "q1"); err != nil {
				t.Fatal(err)
			}
			poll(t, store, engine)
			if q, _ := store.GetQueued(ctx, 1, conv.ID); q != nil || platform.writes != 1 {
				t.Fatalf("after the cancel: waiting %+v, %d turns ran", q, platform.writes)
			}
		})
	}
}

// A direct send that did not arrive is never written by this server again. The
// person sending the same words again repeats it under the same key.
func TestSends_DirectSendIsRepeatedOnlyByThePerson(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	topic := activeTopic(t, store, engine, platform)
	set(platform, func() { platform.dropWrites = 1 })
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "말"); err == nil {
		t.Fatal("a send that never arrived reported success")
	}
	poll(t, store, engine)
	wantHistory(t, store, before)
	if platform.writes != 1 {
		t.Fatalf("%d turns ran, want 1", platform.writes)
	}
	if _, _, err := engine.QueueInTopic(ctx, 1, topic.ID, "말"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	wantHistory(t, store, before+fmt.Sprintf("%[1]d/user:말|%[1]d/assistant:답|", topic.ID))
	asked := platform.asks
	poll(t, store, engine)
	if platform.asks != asked || platform.writes != 2 {
		t.Fatalf("a settled send was asked about again, or ran again (%d turns)", platform.writes)
	}
}

// An investigation whose write lost its answer is the same run when found.
func TestSends_InvestigationKeepsItsRun(t *testing.T) {
	store, engine, platform := newEngine(t)
	topic := activeTopic(t, store, engine, platform)
	set(platform, func() { platform.loseWrites, platform.failAsks = 1, 1 })
	investigate(t, engine, topic.ID)
	got, _ := store.Topic(context.Background(), 1, topic.ID)
	if got.Investigation.State != chat.InvestigationFailed {
		t.Fatalf("investigation = %+v", got.Investigation)
	}
	engine = restartEngine(t, store, platform)
	poll(t, store, engine)
	wantInvestigation(t, store, topic.ID, chat.InvestigationDone, "답")
	if platform.writes != 2 {
		t.Fatalf("%d turns ran, want 2", platform.writes)
	}
}
