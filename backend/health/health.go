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
