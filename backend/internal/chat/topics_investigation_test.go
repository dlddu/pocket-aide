package chat_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// taskEvent is the line the platform opens a turn with when a worker is done
// (session-platform deliverDirect).
func taskEvent(taskID string) string {
	return "session-platform direct event " + strings.Repeat("ab", 32) + ": task_id=" + taskID +
		" selection_id=s generation=1 turn_id=2 result_turn_id=0 submitted_turn_id=0 worker=\"w\" ticket=\"k\" seq=3 kind=worker_end detail=\"\".\n"
}

// ownTurn is a turn the session runs by itself to pass on what the worker of
// T1 found.
func ownTurn(t *testing.T, engine *chat.Engine, platform *fakePlatform, userID int64, text string) {
	t.Helper()
	ownTurnOn(t, engine, platform, userID, taskEvent("T1"), text)
}

func ownTurnOn(t *testing.T, engine *chat.Engine, platform *fakePlatform, userID int64, input, text string) {
	t.Helper()
	platform.mu.Lock()
	s := platform.sessions["cx1"]
	s.turns++
	s.transcript = append(s.transcript, marker("input", s.turns, "")+input+marker("output", s.turns, "")+
		text+platform.endMarker(s.turns)...)
	platform.mu.Unlock()
	engine.WithCatchUpEvery(0).CatchUp(context.Background(), userID)
	engine.Wait()
}

func runReport(topicID int64, state string, run int) string {
	return report(topicID, fmt.Sprintf(`,"title":"%s %d","investigation":"%s","investigation_run":%d`, state, run, state, run))
}

func wantInvestigation(t *testing.T, store *chat.Store, topicID int64, state, result string) {
	t.Helper()
	got, err := store.Topic(context.Background(), 1, topicID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Investigation == nil || got.Investigation.State != state || got.Investigation.Result != result {
		t.Fatalf("investigation = %+v, want %s %q", got.Investigation, state, result)
	}
}

func investigate(t *testing.T, engine *chat.Engine, topicID int64) {
	t.Helper()
	if _, err := engine.Investigate(context.Background(), 1, topicID, ""); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
}

// delegating answers every investigation by saying a worker has it.
func delegating(platform *fakePlatform, topicID int64) {
	platform.receipts = true
	platform.tasks = []string{"T1", "T2"}
	run := 0
	platform.answer = func(prompt string) string {
		if !strings.Contains(prompt, "읽기 전용 사전 조사") {
			return "답"
		}
		run++
		if !strings.Contains(prompt, fmt.Sprintf(`"investigation_run":%d,`, run)) {
			return "실행 번호가 없음"
		}
		return "맡김" + report(topicID, fmt.Sprintf(`,"investigation":"running","investigation_run":%d,"tasks":["T1"]`, run))
	}
}

// PRD-AI채팅 AC18: only the investigation asked for last counts, once, in
// whichever order the results arrive.
func TestTopics_InvestigationLateResultOfAnEarlierRun(t *testing.T) {
	for _, tc := range []struct {
		name     string
		oldFirst bool
	}{{"before the current one", true}, {"after the current one", false}} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사"})
			other := addTopic(t, store, 1, chat.NewTopic{Title: "다른 주제"})
			delegating(platform, topic.ID)
			investigate(t, engine, topic.ID)
			ownTurn(t, engine, platform, 1, "실패함"+runReport(topic.ID, "failed", 1))
			wantInvestigation(t, store, topic.ID, chat.InvestigationFailed, "실패함")
			investigate(t, engine, topic.ID)
			wantInvestigation(t, store, topic.ID, chat.InvestigationRunning, "")

			if tc.oldFirst {
				for _, state := range []string{"done", "failed", "running"} {
					ownTurn(t, engine, platform, 1, "옛 결과"+runReport(topic.ID, state, 1))
					wantInvestigation(t, store, topic.ID, chat.InvestigationRunning, "")
				}
			}
			ownTurn(t, engine, platform, 1, "새 결과"+runReport(topic.ID, "done", 2))
			for _, late := range []string{
				runReport(topic.ID, "done", 1), runReport(topic.ID, "failed", 1),
				runReport(topic.ID, "done", 2), runReport(topic.ID, "failed", 2), runReport(topic.ID, "running", 2),
				report(topic.ID, `,"investigation":"done"`),
			} {
				ownTurn(t, engine, platform, 1, "늦음"+late)
				wantInvestigation(t, store, topic.ID, chat.InvestigationDone, "새 결과")
			}
			if got, _ := store.Topic(context.Background(), 1, other.ID); got.Investigation != nil || got.Title != "다른 주제" {
				t.Fatalf("other topic = %+v", got)
			}
		})
	}
}

// Finishing a topic drops an investigation that has not gone out, so it
// neither starts later nor keeps the session from being archived.
func TestTopics_FinishingDropsAQueuedInvestigation(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	topic := addTopic(t, store, 1, chat.NewTopic{Title: "조사"})
	platform.hold = make(chan struct{})
	if _, err := engine.Send(ctx, 1, "일반"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Investigate(ctx, 1, topic.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetTopicState(ctx, 1, topic.ID, chat.TopicDone); err != nil {
		t.Fatal(err)
	}
	close(platform.hold)
	engine.Wait()
	if got := attributed(messages(t, store, 1)); strings.Contains(got, "사전 조사 요청") {
		t.Fatalf("history = %q", got)
	}
	if _, err := engine.ArchiveSession(ctx, 1, sessionOf(t, store, 1)); err != nil {
		t.Fatalf("archive = %v", err)
	}
}

// PRD-AI채팅 AC15: an investigation that is waiting or being answered stops the
// archive. One asked for while an archive is under way waits for it and then
// goes out once.
func TestTopics_InvestigationAndArchive(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	first := addTopic(t, store, 1, chat.NewTopic{Title: "하나"})
	if _, err := engine.Send(ctx, 1, "일반"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	session := sessionOf(t, store, 1)

	hold := make(chan struct{})
	platform.mu.Lock()
	platform.hold = hold
	platform.mu.Unlock()
	if _, err := engine.Investigate(ctx, 1, first.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ArchiveSession(ctx, 1, session); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("archive during an investigation = %v, want ErrBusy", err)
	}
	close(hold)
	engine.Wait()
	wantDone, _ := store.Topic(ctx, 1, first.ID)
	if wantDone.Investigation.State != chat.InvestigationDone {
		t.Fatalf("investigation = %+v", wantDone.Investigation)
	}

	// Queued with no turn behind it, as a restart leaves it.
	second := addTopic(t, store, 1, chat.NewTopic{Title: "둘", Investigate: true})
	if _, err := engine.ArchiveSession(ctx, 1, session); !errors.Is(err, chat.ErrArchiveQueued) {
		t.Fatalf("archive with an investigation waiting = %v, want ErrArchiveQueued", err)
	}
	if got := platform.archiveCalls(); len(got) != 0 {
		t.Fatalf("archived %v", got)
	}
	engine.ResumeInvestigations(ctx, 1)
	engine.Wait()

	platform.mu.Lock()
	platform.hold, platform.snapshotHold = nil, make(chan struct{})
	platform.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := engine.ArchiveSession(ctx, 1, session)
		done <- err
	}()
	waitForArchiveCall(t, platform)
	third := addTopic(t, store, 1, chat.NewTopic{Title: "셋"})
	if _, err := engine.Investigate(ctx, 1, third.ID, ""); err != nil {
		t.Fatal(err)
	}
	wantInvestigation(t, store, third.ID, chat.InvestigationQueued, "")
	close(platform.snapshotHold)
	if err := <-done; err != nil {
		t.Fatalf("archive = %v", err)
	}
	engine.ResumeInvestigations(ctx, 1)
	engine.ResumeInvestigations(ctx, 1)
	engine.Wait()
	sent := 0
	for _, m := range messages(t, store, 1) {
		if m.Role == chat.RoleUser && m.TopicID == third.ID {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("the investigation went out %d times: %q", sent, attributed(messages(t, store, 1)))
	}
	for _, before := range []chat.Topic{wantDone, second, third} {
		got, _ := store.Topic(ctx, 1, before.ID)
		if got.Investigation.State != chat.InvestigationDone || got.State != chat.TopicWaiting {
			t.Fatalf("topic = %+v %+v", got, got.Investigation)
		}
	}
}
