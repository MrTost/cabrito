package health

import (
	"testing"
	"time"
)

func TestHealthyByDefault(t *testing.T) {
	tracker := NewTracker()

	if tracker.IsDown("source-1") {
		t.Fatal("a source with no recorded failures must not be down")
	}
}

func TestFailureBelowGracePeriodIsNotDown(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = time.Hour
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()
	tracker.RecordFailure("source-1")

	if tracker.IsDown("source-1") {
		t.Fatal("a single recent failure must not mark a source down before the grace period elapses")
	}
}

func TestSustainedFailurePastGracePeriodIsDown(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = 10 * time.Millisecond
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()
	tracker.RecordFailure("source-1")

	time.Sleep(20 * time.Millisecond)

	if !tracker.IsDown("source-1") {
		t.Fatal("a source failing continuously past the grace period must be down")
	}

	ids := tracker.DownSourceIds()
	if len(ids) != 1 || ids[0] != "source-1" {
		t.Fatalf("expected DownSourceIds to return [source-1], got %v", ids)
	}
}

func TestSuccessClearsFailureStreak(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = 10 * time.Millisecond
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()
	tracker.RecordFailure("source-1")

	time.Sleep(20 * time.Millisecond)

	if !tracker.IsDown("source-1") {
		t.Fatal("expected source to be down before recovery")
	}

	tracker.RecordSuccess("source-1")

	if tracker.IsDown("source-1") {
		t.Fatal("a recorded success must clear the failure streak")
	}
	if len(tracker.DownSourceIds()) != 0 {
		t.Fatal("a recovered source must not appear in DownSourceIds")
	}
}

func TestRepeatedFailuresDoNotResetTheStreak(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = 30 * time.Millisecond
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()
	tracker.RecordFailure("source-1")

	time.Sleep(20 * time.Millisecond)
	tracker.RecordFailure("source-1")
	time.Sleep(20 * time.Millisecond)

	if !tracker.IsDown("source-1") {
		t.Fatal("the failure streak's start time must not reset on repeated failures")
	}
}
