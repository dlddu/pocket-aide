package debugsession

import (
	"errors"
	"testing"
	"time"
)

func fixedStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	s := NewWithClock(func() time.Time { return at })
	n := 0
	s.newID = func() string {
		n++
		return string(rune('a'+n-1)) + "0000000000000000"[:15]
	}
	return s, &at
}

func TestCreateDefaultsToEveryAspectAndPending(t *testing.T) {
	s, _ := fixedStore(t)
	got, err := s.Create(7, CreateOptions{Requester: " Claude Code 세션 — 채팅 탭 조사 "})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got.Requester != "Claude Code 세션 — 채팅 탭 조사" {
		t.Errorf("requester = %q, want it trimmed", got.Requester)
	}
	if got.Status != StatusPending {
		t.Errorf("status = %q, want %q", got.Status, StatusPending)
	}
	if len(got.Aspects) != len(DefaultAspects) {
		t.Errorf("aspects = %v, want all %v", got.Aspects, DefaultAspects)
	}
	if got.ActivatedAt != nil || got.PolledAt != nil {
		t.Errorf("a fresh session is neither polled nor activated: %+v", got)
	}
	if !got.ExpiresAt.Equal(got.CreatedAt.Add(DefaultTTL)) {
		t.Errorf("expires_at = %v, want created_at + %v", got.ExpiresAt, DefaultTTL)
	}
}

func TestCreateRefusesWhatItCannotCollect(t *testing.T) {
	s, _ := fixedStore(t)
	for name, tc := range map[string]struct {
		opts CreateOptions
		want error
	}{
		"no requester":    {CreateOptions{Requester: "  "}, ErrNoRequester},
		"unknown aspect":  {CreateOptions{Requester: "agent", Aspects: []string{"keystrokes"}}, ErrUnknownAspect},
		"ttl under floor": {CreateOptions{Requester: "agent", TTL: time.Second}, ErrTTLRange},
		"ttl over cap":    {CreateOptions{Requester: "agent", TTL: 3 * time.Hour}, ErrTTLRange},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Create(7, tc.opts); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCreateOrdersAndDeduplicatesAspects(t *testing.T) {
	s, _ := fixedStore(t)
	got, err := s.Create(7, CreateOptions{
		Requester: "agent",
		Aspects:   []string{AspectDisplay, AspectAppBuild, AspectDisplay},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := []string{AspectAppBuild, AspectDisplay}
	if len(got.Aspects) != len(want) {
		t.Fatalf("aspects = %v, want %v", got.Aspects, want)
	}
	for i, a := range want {
		if got.Aspects[i] != a {
			t.Fatalf("aspects = %v, want %v", got.Aspects, want)
		}
	}
}

func TestOnlyTheOwnerFindsTheirSession(t *testing.T) {
	s, _ := fixedStore(t)
	mine, err := s.Create(7, CreateOptions{Requester: "agent"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := s.Get(7, mine.ID); err != nil {
		t.Errorf("owner Get: %v", err)
	}
	if _, err := s.Get(8, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger Get err = %v, want %v", err, ErrNotFound)
	}
	if _, err := s.Activate(8, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger Activate err = %v, want %v", err, ErrNotFound)
	}
	if _, _, err := s.Record(8, mine.ID, []Observation{{Item: "platform", Value: "android"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger Record err = %v, want %v", err, ErrNotFound)
	}
}

func TestPollFindsTheNewestLiveSessionAndRecordsTheAsking(t *testing.T) {
	s, at := fixedStore(t)
	if got := s.Poll(7); got != nil {
		t.Fatalf("Poll with nothing open = %+v, want nil", got)
	}
	first, _ := s.Create(7, CreateOptions{Requester: "first"})
	*at = at.Add(time.Minute)
	second, _ := s.Create(7, CreateOptions{Requester: "second"})

	got := s.Poll(7)
	if got == nil || got.ID != second.ID {
		t.Fatalf("Poll = %+v, want the newest session %s", got, second.ID)
	}
	if got.PolledAt == nil || !got.PolledAt.Equal(*at) {
		t.Errorf("polled_at = %v, want %v", got.PolledAt, *at)
	}
	if got.Status != StatusPending {
		t.Errorf("polling alone must not activate: status = %q", got.Status)
	}
	// The first session is still readable — polling does not retire it.
	if _, err := s.Get(7, first.ID); err != nil {
		t.Errorf("first session Get: %v", err)
	}
}

func TestActivateTurnsItActiveAndKeepsTheFirstTime(t *testing.T) {
	s, at := fixedStore(t)
	sess, _ := s.Create(7, CreateOptions{Requester: "agent"})

	activated, err := s.Activate(7, sess.ID)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if activated.Status != StatusActive {
		t.Errorf("status = %q, want %q", activated.Status, StatusActive)
	}
	first := *activated.ActivatedAt

	*at = at.Add(time.Minute)
	again, err := s.Activate(7, sess.ID)
	if err != nil {
		t.Fatalf("Activate again: %v", err)
	}
	if !again.ActivatedAt.Equal(first) {
		t.Errorf("activated_at moved to %v, want it to stay at %v", again.ActivatedAt, first)
	}
}

func TestRecordKeepsTheKnownAndCountsTheRest(t *testing.T) {
	s, _ := fixedStore(t)
	sess, _ := s.Create(7, CreateOptions{Requester: "agent", Aspects: []string{AspectAppBuild}})

	got, kept, err := s.Record(7, sess.ID, []Observation{
		{At: 1, Item: "app_version", Value: "1.42.0"},
		{At: 2, Item: "dark_mode", Value: "true"},          // display — not asked for
		{At: 3, Item: "clipboard", Value: "whatever"},      // unknown item
		{At: 4, Item: "app_build", Value: "a message, no"}, // comma is outside the value set
		{At: 5, Item: "platform", Value: "android"},
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if kept != 2 {
		t.Errorf("kept = %d, want 2", kept)
	}
	if got.Dropped != 3 {
		t.Errorf("dropped = %d, want 3", got.Dropped)
	}
	if got.Status != StatusActive {
		t.Errorf("recording must activate: status = %q", got.Status)
	}
	for _, o := range got.Observations {
		if o.Aspect != AspectAppBuild {
			t.Errorf("observation %+v: aspect must be the server's, not the app's", o)
		}
	}
}

func TestRecordDropsWhatIsOverTheBatchAndTheCap(t *testing.T) {
	s, _ := fixedStore(t)
	sess, _ := s.Create(7, CreateOptions{Requester: "agent"})

	over := make([]Observation, ObservationMaxBatch+5)
	for i := range over {
		over[i] = Observation{At: int64(i), Item: "platform", Value: "android"}
	}
	got, kept, err := s.Record(7, sess.ID, over)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if kept != ObservationMaxBatch {
		t.Errorf("kept = %d, want %d", kept, ObservationMaxBatch)
	}
	if got.Dropped != 5 {
		t.Errorf("dropped = %d, want 5", got.Dropped)
	}

	for n := 0; n < 3; n++ {
		if _, _, err := s.Record(7, sess.ID, over[:ObservationMaxBatch]); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}
	final, err := s.Get(7, sess.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(final.Observations) != ObservationCap {
		t.Errorf("observations held = %d, want the cap %d", len(final.Observations), ObservationCap)
	}
}

func TestExpiryStopsCollectingAndIsReadableUntilItIsGone(t *testing.T) {
	s, at := fixedStore(t)
	sess, _ := s.Create(7, CreateOptions{Requester: "agent", TTL: MinTTL})

	*at = at.Add(MinTTL)
	got, err := s.Get(7, sess.ID)
	if err != nil {
		t.Fatalf("Get at expiry: %v", err)
	}
	if got.Status != StatusExpired {
		t.Errorf("status = %q, want %q", got.Status, StatusExpired)
	}
	if _, err := s.Activate(7, sess.ID); !errors.Is(err, ErrExpired) {
		t.Errorf("Activate err = %v, want %v", err, ErrExpired)
	}
	if _, _, err := s.Record(7, sess.ID, nil); !errors.Is(err, ErrExpired) {
		t.Errorf("Record err = %v, want %v", err, ErrExpired)
	}
	if got := s.Poll(7); got != nil {
		t.Errorf("Poll = %+v, want nil once everything expired", got)
	}
	// Poll pruned it, so the agent now learns the session is gone rather
	// than reading a stale answer.
	if _, err := s.Get(7, sess.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after prune err = %v, want %v", err, ErrNotFound)
	}
}

func TestPerUserCapDropsTheOldest(t *testing.T) {
	s, at := fixedStore(t)
	ids := make([]string, 0, PerUserCap+2)
	for i := 0; i < PerUserCap+2; i++ {
		sess, err := s.Create(7, CreateOptions{Requester: "agent"})
		if err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
		ids = append(ids, sess.ID)
		*at = at.Add(time.Second)
	}
	for _, id := range ids[:2] {
		if _, err := s.Get(7, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("oldest session %s err = %v, want %v", id, err, ErrNotFound)
		}
	}
	for _, id := range ids[2:] {
		if _, err := s.Get(7, id); err != nil {
			t.Errorf("session %s: %v", id, err)
		}
	}
}

func TestReadsAreCopiesNotTheStoredSession(t *testing.T) {
	s, _ := fixedStore(t)
	sess, _ := s.Create(7, CreateOptions{Requester: "agent"})
	if _, _, err := s.Record(7, sess.ID, []Observation{{At: 1, Item: "platform", Value: "android"}}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	got, _ := s.Get(7, sess.ID)
	got.Observations[0].Value = "tampered"
	got.Aspects[0] = "tampered"

	again, _ := s.Get(7, sess.ID)
	if again.Observations[0].Value != "android" {
		t.Errorf("stored observation changed to %q through a read", again.Observations[0].Value)
	}
	if again.Aspects[0] == "tampered" {
		t.Error("stored aspects changed through a read")
	}
}

func TestEveryKnownItemBelongsToAnAspectAnAgentCanAskFor(t *testing.T) {
	for item, aspect := range observationAspects {
		if !ValidAspect(aspect) {
			t.Errorf("item %q sits under %q, which no agent can ask for", item, aspect)
		}
	}
	for _, aspect := range DefaultAspects {
		found := false
		for _, a := range observationAspects {
			if a == aspect {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("aspect %q has no items, so asking for it collects nothing", aspect)
		}
	}
}
