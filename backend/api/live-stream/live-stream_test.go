package live_stream

import (
	"testing"
	"time"
)

func TestProbeBackoffDelayDoublesAndCaps(t *testing.T) {
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{1, 1 * time.Minute},
		{2, 2 * time.Minute},
		{3, 4 * time.Minute},
		{4, 8 * time.Minute},
		{5, 15 * time.Minute}, // capped
		{10, 15 * time.Minute},
	}

	for _, c := range cases {
		if got := probeBackoffDelay(c.failures); got != c.want {
			t.Fatalf("probeBackoffDelay(%d) = %v, want %v", c.failures, got, c.want)
		}
	}
}

func TestProbeDueScheduling(t *testing.T) {
	api := &LiveStreamApi{probeBackoff: make(map[string]probeState)}
	now := time.Now()

	// A source that just went down has no state — due immediately.
	if !api.probeDue("source-1", now) {
		t.Fatal("a source with no probe state must be due immediately")
	}

	api.noteProbeFailure("source-1", now)
	if api.probeDue("source-1", now.Add(30*time.Second)) {
		t.Fatal("a source must not be re-probed before its backoff window elapses")
	}
	if !api.probeDue("source-1", now.Add(2*time.Minute)) {
		t.Fatal("a source must be due once its backoff window elapses")
	}

	// Recovery clears the schedule so a future outage probes at full rate.
	api.clearProbeState("source-1")
	if !api.probeDue("source-1", now) {
		t.Fatal("a cleared source must be due immediately again")
	}
}

func TestPruneProbeStateDropsRecoveredSources(t *testing.T) {
	api := &LiveStreamApi{probeBackoff: make(map[string]probeState)}
	now := time.Now()

	api.noteProbeFailure("source-1", now)
	api.noteProbeFailure("source-2", now)

	// source-2 recovered (e.g. via a viewer's playback); source-1 is still down.
	api.pruneProbeState([]string{"source-1"})

	if _, exists := api.probeBackoff["source-2"]; exists {
		t.Fatal("a recovered source's backoff state must be pruned")
	}
	if _, exists := api.probeBackoff["source-1"]; !exists {
		t.Fatal("a still-down source's backoff state must be kept")
	}
}
