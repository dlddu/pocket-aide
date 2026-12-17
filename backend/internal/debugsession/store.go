// Package debugsession holds the debug sessions an agent opens on this app.
//
// The shape of the thing being solved: an agent cannot look at the phone. When
// it needs to know what the app is actually running against — which build, how
// the screen is configured, whether the network is there — it has to ask the
// app, and the app is not reachable from outside. So the agent leaves a request
// here, the app finds it on its own poll, turns its debugging mode on, writes
// what it sees back into that same request, and the agent reads the answer by
// the id it was given.
//
// A session lives in process memory beside the chat diagnostics buffer and is
// lost with the pod. That is deliberate: these are minutes-old notes for one
// investigation, not a record. The ttl is what bounds how long debugging mode
// may stay on without the agent asking again.
package debugsession

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"
)

// How long a session may run, how many a person may have open, and how much one
// may hold.
//
// The default ttl is the length of one trial — long enough to open the app,
// walk through the screen being chased, and have the agent read the answer,
// short enough that a forgotten session stops asking the app to collect. The
// ceiling matches the chat diagnostics retention so neither outlives the other.
const (
	DefaultTTL = 15 * time.Minute
	MinTTL     = time.Minute
	MaxTTL     = 2 * time.Hour

	// Per person. An eleventh session drops the oldest rather than being
	// refused: the agent that opened the oldest one has long since read it.
	PerUserCap = 10

	// Per session. One pass of every aspect is a couple of dozen
	// observations, so this holds many passes without becoming a log.
	ObservationCap = 200

	// Per request from the app.
	ObservationMaxBatch = 100

	// What the agent may write as who is asking. Shown to the person in the
	// app as the agent's own unverified words, like a commit status request.
	RequesterMaxLen = 200
)

// The statuses a session can be in, as the agent reads them.
const (
	// StatusPending — created, and the app has not turned debugging mode on
	// for it yet. A session the app never finds stays here until it expires.
	StatusPending = "pending"
	// StatusActive — the app found it on a poll and turned debugging mode
	// on. Observations may or may not have landed yet.
	StatusActive = "active"
	// StatusExpired — past its ttl. The app stops collecting for it and the
	// agent should open a new one.
	StatusExpired = "expired"
)

// The aspects an agent may ask the app to look at. An aspect is a group of
// observation items, so the agent asks for "the display" rather than naming
// every item it hopes exists; the app decides which items under that aspect it
// can actually answer on its platform.
const (
	AspectAppBuild     = "app_build"
	AspectDevice       = "device"
	AspectDisplay      = "display"
	AspectConnectivity = "connectivity"
	AspectPermissions  = "permissions"
	AspectChatState    = "chat_state"
)

// DefaultAspects is what a create with no aspects asks for: everything the app
// can answer. An agent that knows what it is chasing narrows it.
var DefaultAspects = []string{
	AspectAppBuild,
	AspectDevice,
	AspectDisplay,
	AspectConnectivity,
	AspectPermissions,
	AspectChatState,
}

// Which aspect each observation item belongs to. The server owns this map, not
// the app: an item the server does not know is dropped rather than stored, and
// an item outside the aspects the agent asked for is dropped too. That is what
// keeps a debug session from becoming an open channel out of the phone — there
// is no key the app can invent.
var observationAspects = map[string]string{
	// Which build is actually installed. Half of the reports that reach an
	// agent are about a build that is not the one it is reading.
	"platform":     AspectAppBuild,
	"app_version":  AspectAppBuild,
	"app_build":    AspectAppBuild,
	"debuggable":   AspectAppBuild,
	"build_source": AspectAppBuild,

	"os_version":   AspectDevice,
	"device_model": AspectDevice,
	"manufacturer": AspectDevice,
	"locale":       AspectDevice,

	// The screen's own geometry. A fault that only shows up on a tall
	// bubble or a large font scale is invisible without these.
	"screen_width_dp":  AspectDisplay,
	"screen_height_dp": AspectDisplay,
	"density":          AspectDisplay,
	"font_scale":       AspectDisplay,
	"dark_mode":        AspectDisplay,

	// Whether the backend answers this phone, and how slowly. The app's own
	// reachability rather than the radio's state: it is the question an agent
	// is actually asking, and it needs no permission the app would otherwise
	// not hold.
	"backend_reachable":  AspectConnectivity,
	"backend_latency_ms": AspectConnectivity,

	"notifications":     AspectPermissions,
	"battery_optimized": AspectPermissions,

	// Whether the chat screen is even being looked at. What the gestures
	// themselves did is the chat diagnostics buffer's job and is read with its
	// own tool; these two say whether that buffer should have anything in it.
	"signed_in":        AspectChatState,
	"chat_tab_visible": AspectChatState,
}

// ObservationItemAspect reports which aspect item belongs to, and whether the
// server knows the item at all.
func ObservationItemAspect(item string) (string, bool) {
	aspect, ok := observationAspects[item]
	return aspect, ok
}

// ValidAspect reports whether aspect is one an agent may ask for.
func ValidAspect(aspect string) bool {
	for _, a := range DefaultAspects {
		if a == aspect {
			return true
		}
	}
	return false
}

// What an observation's value may be. A version string, a model name and a
// bucket all fit; a sentence, an address and a token do not. The cap and the
// character set are the whole guard — there is no free-text field in a debug
// session, by design, because the person being debugged did not agree to have
// their content read.
const observationValueMaxLen = 64

func validObservationValue(v string) bool {
	if v == "" || len(v) > observationValueMaxLen {
		return false
	}
	for _, c := range v {
		switch {
		case c >= '0' && c <= '9',
			c >= 'a' && c <= 'z',
			c >= 'A' && c <= 'Z',
			c == '.', c == '_', c == '-', c == '+', c == ':', c == '/', c == ' ':
		default:
			return false
		}
	}
	return true
}

// Observation is one thing the app saw while debugging mode was on.
//
// At is the device's own clock in unix milliseconds, as the chat diagnostics
// events record it, so two readings taken on the phone can be ordered against
// each other without trusting the server's.
type Observation struct {
	At     int64  `json:"at"`
	Aspect string `json:"aspect"`
	Item   string `json:"item"`
	Value  string `json:"value"`
}

// Session is one debug session: what the agent asked for, whether the app has
// picked it up, and what the app has written into it.
type Session struct {
	ID        string    `json:"id"`
	Requester string    `json:"requester"`
	Aspects   []string  `json:"aspects"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`

	// PolledAt is when the app last asked whether there was anything to do.
	// It is how an agent tells "the app has not run since I asked" from "the
	// app is running and found nothing to say".
	PolledAt *time.Time `json:"polled_at,omitempty"`

	// ActivatedAt is when the app turned debugging mode on for this session.
	ActivatedAt *time.Time `json:"activated_at,omitempty"`

	Observations []Observation `json:"observations"`

	// Dropped counts observations the app offered that the server refused —
	// an unknown item, an item outside the asked-for aspects, or a value
	// that does not fit. A non-zero count beside a short list is the signal
	// that app and server disagree about the vocabulary.
	Dropped int `json:"dropped"`

	userID int64
}

// Store keeps each person's debug sessions, scoped to that person and nobody
// else. A caller creates and reads sessions belonging to the person who
// registered it; the app polls and writes for the person signed in to it. No
// request carries a user id, so there is nothing to point at somebody else.
type Store struct {
	mu       sync.Mutex
	byUser   map[int64][]*Session
	byID     map[string]*Session
	now      func() time.Time
	newID    func() string
	maxBatch int
}

// New builds an empty store.
func New() *Store { return NewWithClock(time.Now) }

// NewWithClock builds a store reading time from now.
func NewWithClock(now func() time.Time) *Store {
	return &Store{
		byUser:   map[int64][]*Session{},
		byID:     map[string]*Session{},
		now:      now,
		newID:    randomID,
		maxBatch: ObservationMaxBatch,
	}
}

func randomID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand does not fail on the platforms this runs on; an id
		// that is not unguessable is worse than no session at all.
		panic("debugsession: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// CreateOptions is what an agent asks for when it opens a session.
type CreateOptions struct {
	Requester string
	Aspects   []string
	TTL       time.Duration
}

// Create opens a session for userID and returns it.
//
// Aspects are deduplicated and ordered the way DefaultAspects is, so two
// agents asking for the same things in a different order get the same session
// shape. An empty list means every aspect. An unknown aspect is an error
// rather than a silent drop: an agent that asked for something this app cannot
// collect should be told, not left reading an answer that looks complete.
func (s *Store) Create(userID int64, opts CreateOptions) (*Session, error) {
	requester := trimTo(opts.Requester, RequesterMaxLen)
	if requester == "" {
		return nil, ErrNoRequester
	}
	aspects, err := normalizeAspects(opts.Aspects)
	if err != nil {
		return nil, err
	}
	ttl := opts.TTL
	switch {
	case ttl == 0:
		ttl = DefaultTTL
	case ttl < MinTTL, ttl > MaxTTL:
		return nil, ErrTTLRange
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(userID)
	now := s.now()
	sess := &Session{
		ID:           s.newID(),
		Requester:    requester,
		Aspects:      aspects,
		CreatedAt:    now,
		ExpiresAt:    now.Add(ttl),
		Observations: []Observation{},
		userID:       userID,
	}
	s.byUser[userID] = append(s.byUser[userID], sess)
	s.byID[sess.ID] = sess
	s.capLocked(userID)
	return s.viewLocked(sess), nil
}

func normalizeAspects(asked []string) ([]string, error) {
	if len(asked) == 0 {
		out := make([]string, len(DefaultAspects))
		copy(out, DefaultAspects)
		return out, nil
	}
	seen := map[string]bool{}
	for _, a := range asked {
		if !ValidAspect(a) {
			return nil, ErrUnknownAspect
		}
		seen[a] = true
	}
	out := make([]string, 0, len(seen))
	for _, a := range DefaultAspects {
		if seen[a] {
			out = append(out, a)
		}
	}
	return out, nil
}

// Get returns userID's session id, or ErrNotFound when there is no such
// session of theirs. Another person's session is not found rather than
// forbidden: the id of one is not a fact a caller is entitled to either.
func (s *Store) Get(userID int64, id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok || sess.userID != userID {
		return nil, ErrNotFound
	}
	return s.viewLocked(sess), nil
}

// Poll is the app asking what it should be collecting. It records that the app
// asked and returns the session the app should be in debugging mode for, or nil
// when there is none.
//
// The newest live session wins when a person has several: an agent that opened
// a second one has moved on from the first, and collecting for both would give
// each a partial answer.
func (s *Store) Poll(userID int64) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(userID)
	live := s.byUser[userID]
	if len(live) == 0 {
		return nil
	}
	sess := live[len(live)-1]
	now := s.now()
	sess.PolledAt = &now
	return s.viewLocked(sess)
}

// Activate records that the app turned debugging mode on for this session.
// Calling it again is not an error and does not move the first time: what the
// agent wants to know is when debugging started, and a re-activation after a
// process death is the same debugging run as far as the session is concerned.
func (s *Store) Activate(userID int64, id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok || sess.userID != userID {
		return nil, ErrNotFound
	}
	if s.expiredLocked(sess) {
		return nil, ErrExpired
	}
	if sess.ActivatedAt == nil {
		now := s.now()
		sess.ActivatedAt = &now
	}
	return s.viewLocked(sess), nil
}

// Record stores the observations the app collected and reports how many it
// kept. An observation the server does not recognise, or one outside the
// aspects the agent asked for, is dropped on its own and counted — a pass is
// not lost because the app offered one item this server does not know.
//
// Recording also activates: an app that is writing observations is in
// debugging mode whether or not its activate call arrived.
func (s *Store) Record(userID int64, id string, obs []Observation) (*Session, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok || sess.userID != userID {
		return nil, 0, ErrNotFound
	}
	if s.expiredLocked(sess) {
		return nil, 0, ErrExpired
	}
	if sess.ActivatedAt == nil {
		now := s.now()
		sess.ActivatedAt = &now
	}
	if len(obs) > s.maxBatch {
		sess.Dropped += len(obs) - s.maxBatch
		obs = obs[:s.maxBatch]
	}
	asked := map[string]bool{}
	for _, a := range sess.Aspects {
		asked[a] = true
	}
	kept := 0
	for _, o := range obs {
		aspect, known := ObservationItemAspect(o.Item)
		if !known || !asked[aspect] || !validObservationValue(o.Value) {
			sess.Dropped++
			continue
		}
		o.Aspect = aspect
		sess.Observations = append(sess.Observations, o)
		kept++
	}
	if len(sess.Observations) > ObservationCap {
		sess.Observations = sess.Observations[len(sess.Observations)-ObservationCap:]
	}
	return s.viewLocked(sess), kept, nil
}

// viewLocked copies sess with its status filled in, so a caller reading one
// cannot reach the stored session. Caller holds the lock.
func (s *Store) viewLocked(sess *Session) *Session {
	out := *sess
	out.Aspects = append([]string(nil), sess.Aspects...)
	out.Observations = append([]Observation{}, sess.Observations...)
	switch {
	case s.expiredLocked(sess):
		out.Status = StatusExpired
	case sess.ActivatedAt != nil:
		out.Status = StatusActive
	default:
		out.Status = StatusPending
	}
	return &out
}

func (s *Store) expiredLocked(sess *Session) bool {
	return !s.now().Before(sess.ExpiresAt)
}

// pruneLocked forgets userID's expired sessions. Caller holds the lock.
func (s *Store) pruneLocked(userID int64) {
	kept := s.byUser[userID][:0]
	for _, sess := range s.byUser[userID] {
		if s.expiredLocked(sess) {
			delete(s.byID, sess.ID)
			continue
		}
		kept = append(kept, sess)
	}
	if len(kept) == 0 {
		delete(s.byUser, userID)
		return
	}
	s.byUser[userID] = kept
}

// capLocked drops userID's oldest sessions past the cap. Caller holds the lock.
func (s *Store) capLocked(userID int64) {
	live := s.byUser[userID]
	if len(live) <= PerUserCap {
		return
	}
	sort.SliceStable(live, func(i, j int) bool { return live[i].CreatedAt.Before(live[j].CreatedAt) })
	for _, sess := range live[:len(live)-PerUserCap] {
		delete(s.byID, sess.ID)
	}
	s.byUser[userID] = live[len(live)-PerUserCap:]
}

func trimTo(s string, max int) string {
	s = trimSpace(s)
	if len(s) > max {
		return s[:max]
	}
	return s
}

// trimSpace trims the ASCII whitespace the app and an agent can both produce
// without pulling in unicode tables for a field that is already capped.
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
