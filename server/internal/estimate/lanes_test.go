package estimate

import "testing"

func laneLookup(Bucket) Range { return Range{Low: 100, High: 140} }

func running(ownKey bool) Queued {
	return Queued{Task: Task{Kind: "apk", Size: 1, Running: true, Elapsed: 20}, OwnKey: ownKey}
}

func queued(ownKey, early bool) Queued {
	return Queued{Task: Task{Kind: "apk", Size: 1}, OwnKey: ownKey, EarlyOf: early}
}

func TestPlatformJobsIgnoreOwnKeyJobs(t *testing.T) {
	others := []Queued{running(false), queued(true, true), queued(true, true), queued(false, true), queued(false, false)}
	got := ForLane(others, false, Lanes{Platform: 1, User: 1}, laneLookup)
	if len(got.Ahead) != 2 || got.Wait != 210 {
		t.Fatalf("%+v", got)
	}
}

func TestOwnKeyJobUsesItsOwnLane(t *testing.T) {
	others := []Queued{running(false), queued(false, true), queued(false, false), queued(false, false)}
	got := ForLane(others, true, Lanes{Platform: 1, User: 1}, laneLookup)
	if got.Wait != 0 || len(got.Ahead) != 0 {
		t.Fatalf("an idle own-key lane still made it wait: %+v", got)
	}
}

func TestOwnKeyJobWaitsBehindOwnKeyJobsAhead(t *testing.T) {
	others := []Queued{running(true), queued(true, true), queued(true, false), queued(false, false)}
	got := ForLane(others, true, Lanes{Platform: 1, User: 1}, laneLookup)
	if got.Wait != 120 {
		t.Fatalf("idle platform lane should take the queued own-key job ahead first: %+v", got)
	}
	busy := append([]Queued{running(false)}, others...)
	got = ForLane(busy, true, Lanes{Platform: 1, User: 1}, laneLookup)
	if got.Wait != 210 || len(got.Ahead) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestWithoutOwnKeyLanesOwnKeyJobsWaitForThePlatformQueue(t *testing.T) {
	others := []Queued{running(false), queued(false, false), queued(true, false)}
	got := ForLane(others, true, Lanes{Platform: 1}, laneLookup)
	if got.Wait != 210 || len(got.Ahead) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestOwnKeyJobsBeyondTheirLanesHoldPlatformLanes(t *testing.T) {
	others := []Queued{running(true), running(true)}
	got := ForLane(others, false, Lanes{Platform: 1, User: 1}, laneLookup)
	if got.Wait != 90 || len(got.Ahead) != 1 {
		t.Fatalf("%+v", got)
	}
}
