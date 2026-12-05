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

func TestStatusReportsOkFailingAndDown(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = 10 * time.Millisecond
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()

	if status := tracker.Status("source-1"); status.State != StateOk || status.Since != "" {
		t.Fatalf("a source with no failures must report ok with no since, got %+v", status)
	}

	tracker.RecordFailure("source-1")
	if status := tracker.Status("source-1"); status.State != StateFailing || status.Since == "" {
		t.Fatalf("a recent failure must report failing with a since, got %+v", status)
	}

	time.Sleep(20 * time.Millisecond)
	if status := tracker.Status("source-1"); status.State != StateDown {
		t.Fatalf("a sustained failure must report down, got %+v", status)
	}

	tracker.RecordSuccess("source-1")
	if status := tracker.Status("source-1"); status.State != StateOk {
		t.Fatalf("a recovered source must report ok, got %+v", status)
	}
}

func TestAllStatusesListsOnlyStreakedSources(t *testing.T) {
	originalGracePeriod := GracePeriod
	GracePeriod = 10 * time.Millisecond
	defer func() { GracePeriod = originalGracePeriod }()

	tracker := NewTracker()
	tracker.RecordFailure("source-1")
	time.Sleep(20 * time.Millisecond)
	tracker.RecordFailure("source-2")

	statuses := tracker.AllStatuses()
	if len(statuses) != 2 {
		t.Fatalf("expected statuses for the two streaked sources only, got %d", len(statuses))
	}
	if statuses["source-1"].State != StateDown {
		t.Fatalf("source-1 must be down, got %+v", statuses["source-1"])
	}
	if statuses["source-2"].State != StateFailing {
		t.Fatalf("source-2 must be failing, got %+v", statuses["source-2"])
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
