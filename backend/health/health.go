package health

import (
	"sync"
	"time"
)

// GracePeriod is how long a source must be continuously failing before it's
// considered down and excluded from new playback sessions. A single blip
// shouldn't pull a source out of rotation - only a sustained outage should.
// A var (not const) so tests can shrink it instead of sleeping for real.
var GracePeriod = 2 * time.Minute

type sourceHealth struct {
	firstFailureAt time.Time
}

// State is the health-tracker's view of one source, as reported to the admin
// UI. Failing means a failure streak is in progress but hasn't lasted past
// the grace period yet; Down means it has and the source is being kept out
// of new playback sessions.
type State string

const (
	StateOk      State = "ok"
	StateFailing State = "failing"
	StateDown    State = "down"
)

// SourceStatus is the per-source health snapshot returned by the admin API.
type SourceStatus struct {
	State State `json:"state"`
	// Since is when the current failure streak started (RFC3339), or "" when
	// the source is healthy.
	Since string `json:"since,omitempty"`
}

type Tracker struct {
	mu    sync.Mutex
	state map[string]*sourceHealth
}

func NewTracker() *Tracker {
	return &Tracker{state: make(map[string]*sourceHealth)}
}

// RecordSuccess clears any failure streak for the source.
func (t *Tracker) RecordSuccess(sourceId string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.state, sourceId)
}

// RecordFailure marks a failure for the source, starting its failure streak
// if one isn't already in progress.
func (t *Tracker) RecordFailure(sourceId string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, exists := t.state[sourceId]; !exists {
		t.state[sourceId] = &sourceHealth{firstFailureAt: time.Now()}
	}
}

// StreakStart reports when the source's current failure streak started, and
// whether one is in progress at all. The proxy persists this on the source
// row (down_since) so the outage clock survives restarts for the cleanup
// task's 7-day rule.
func (t *Tracker) StreakStart(sourceId string) (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	h, exists := t.state[sourceId]
	if !exists {
		return time.Time{}, false
	}
	return h.firstFailureAt, true
}

// IsDown reports whether a source has been continuously failing for at least
// GracePeriod.
func (t *Tracker) IsDown(sourceId string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	h, exists := t.state[sourceId]
	return exists && time.Since(h.firstFailureAt) >= GracePeriod
}

// DownSourceIds returns the ids of all sources currently flagged down, for
// background re-probing.
func (t *Tracker) DownSourceIds() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	ids := make([]string, 0, len(t.state))
	for id, h := range t.state {
		if time.Since(h.firstFailureAt) >= GracePeriod {
			ids = append(ids, id)
		}
	}
	return ids
}

// Status reports the health state of one source: StateOk when it has no
// recorded failure streak, StateFailing when a streak is in progress but
// hasn't lasted past the grace period, StateDown once it has.
func (t *Tracker) Status(sourceId string) SourceStatus {
	t.mu.Lock()
	defer t.mu.Unlock()

	h, exists := t.state[sourceId]
	if !exists {
		return SourceStatus{State: StateOk}
	}

	if time.Since(h.firstFailureAt) >= GracePeriod {
		return SourceStatus{State: StateDown, Since: h.firstFailureAt.UTC().Format(time.RFC3339)}
	}
	return SourceStatus{State: StateFailing, Since: h.firstFailureAt.UTC().Format(time.RFC3339)}
}

// AllStatuses returns the status of every source with a recorded failure
// streak (healthy sources are simply absent — the UI treats absence as ok).
func (t *Tracker) AllStatuses() map[string]SourceStatus {
	t.mu.Lock()
	defer t.mu.Unlock()

	statuses := make(map[string]SourceStatus, len(t.state))
	for id, h := range t.state {
		if time.Since(h.firstFailureAt) >= GracePeriod {
			statuses[id] = SourceStatus{State: StateDown, Since: h.firstFailureAt.UTC().Format(time.RFC3339)}
		} else {
			statuses[id] = SourceStatus{State: StateFailing, Since: h.firstFailureAt.UTC().Format(time.RFC3339)}
		}
	}
	return statuses
}
