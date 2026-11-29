package estimate

import "testing"

func TestTiersAndDefaults(t *testing.T) {
	if TierOf(1<<20) != 0 || TierOf(8<<20) != 0 || TierOf(8<<20+1) != 1 || TierOf(40<<20) != 1 || TierOf(90<<20) != 2 {
		t.Fatal("tier boundaries moved")
	}
	apk := Default(BucketOf("apk", 1<<20))
	elf := Default(BucketOf("elf", 2<<20))
	bigElf := Default(BucketOf("elf", 90<<20))
	if apk != (Range{Low: 90, High: 180}) || elf != (Range{Low: 180, High: 600}) || bigElf != (Range{Low: 360, High: 1200}) {
		t.Fatalf("%+v %+v %+v", apk, elf, bigElf)
	}
	if unknown := Default(BucketOf("something-new", 1)); unknown != elf {
		t.Fatalf("an unknown kind takes the slower default: %+v", unknown)
	}
	for tier := range 3 {
		above, upTo := SizeBounds(tier)
		if TierOf(above+1) != tier || TierOf(upTo) != tier {
			t.Fatalf("bounds of tier %d do not match TierOf", tier)
		}
	}
}

func TestRangeComesFromHistoryOnlyWhenThereIsEnough(t *testing.T) {
	bucket := BucketOf("apk", 1<<20)
	if got := FromSamples(bucket, []int{100, 110, 120, 130}); got != Default(bucket) {
		t.Fatalf("four samples are not enough: %+v", got)
	}
	if got := FromSamples(bucket, []int{0, -5, 100, 110, 120, 130}); got != Default(bucket) {
		t.Fatalf("unusable samples do not count: %+v", got)
	}
	got := FromSamples(bucket, []int{95, 100, 118, 121, 125, 130, 140, 150, 170, 420})
	if got != (Range{Low: 120, High: 180, Measured: true}) {
		t.Fatalf("median and ninetieth percentile, rounded: %+v", got)
	}
	tight := FromSamples(bucket, []int{120, 121, 122, 123, 124})
	if tight.High-tight.Low < 60 || !tight.Measured {
		t.Fatalf("a range is never narrower than a minute: %+v", tight)
	}
}

func TestWaitFollowsWhatIsAheadByKindAndLanes(t *testing.T) {
	lookup := func(bucket Bucket) Range {
		if bucket.Kind == "apk" {
			return Range{Low: 100, High: 140}
		}
		return Range{Low: 400, High: 800}
	}
	apk := Task{Kind: "apk", Size: 1}
	elf := Task{Kind: "elf", Size: 1}
	if got := Wait(nil, 1, lookup); got != 0 {
		t.Fatalf("nothing ahead: %d", got)
	}
	if got := Wait([]Task{apk}, 1, lookup); got != 120 {
		t.Fatalf("one small job ahead: %d", got)
	}
	if got := Wait([]Task{elf}, 1, lookup); got != 600 {
		t.Fatalf("one slow job ahead waits longer than a small one: %d", got)
	}
	runningElf := Task{Kind: "elf", Size: 1, Running: true, Elapsed: 500}
	if got := Wait([]Task{runningElf}, 1, lookup); got != 90 {
		t.Fatalf("a running job counts only what it has left: %d", got)
	}
	overdue := Task{Kind: "elf", Size: 1, Running: true, Elapsed: 5000}
	if got := Wait([]Task{overdue}, 1, lookup); got != 30 {
		t.Fatalf("an overdue job never yields a negative or zero wait: %d", got)
	}
	if got := Wait([]Task{runningElf, apk, apk}, 1, lookup); got != 330 {
		t.Fatalf("one lane adds everything up: %d", got)
	}
	if got := Wait([]Task{runningElf, apk, apk}, 2, lookup); got != 120 {
		t.Fatalf("two lanes take the earlier of the two: %d", got)
	}
	if got := Wait([]Task{apk}, 2, lookup); got != 0 {
		t.Fatalf("a free lane means no wait: %d", got)
	}
	if got := Wait([]Task{apk}, 0, lookup); got != 120 {
		t.Fatalf("lanes below one count as one: %d", got)
	}
}

func TestListedDescribesTheFirstFewAhead(t *testing.T) {
	lookup := func(Bucket) Range { return Range{Low: 100, High: 200} }
	ahead := []Task{{Kind: "elf", Running: true, Elapsed: 150}}
	for range 12 {
		ahead = append(ahead, Task{Kind: "apk"})
	}
	listed := Listed(ahead, lookup)
	if len(listed) != 8 {
		t.Fatalf("%d listed", len(listed))
	}
	if listed[0] != (Ahead{Kind: "elf", Low: 30, High: 60, Running: true}) || listed[1] != (Ahead{Kind: "apk", Low: 100, High: 200}) {
		t.Fatalf("%+v %+v", listed[0], listed[1])
	}
	late := Listed([]Task{{Kind: "elf", Running: true, Elapsed: 200}, {Kind: "elf", Running: true, Elapsed: 199}, {Kind: "elf", Elapsed: 900}}, lookup)
	if !late[0].Overdue || late[1].Overdue || late[2].Overdue {
		t.Fatalf("only a running job past the top of its range is overdue: %+v", late)
	}
	if got := Listed(nil, lookup); got == nil || len(got) != 0 {
		t.Fatalf("nothing ahead is an empty list, not null: %#v", got)
	}
}
