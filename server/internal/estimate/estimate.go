package estimate

import (
	"sort"
)

const (
	megabyte        = 1 << 20
	smallUpTo       = 8 * megabyte
	mediumUpTo      = 40 * megabyte
	minSamples      = 5
	roundTo         = 30
	narrowestSpread = 60
	runningFloor    = 15
	mostListed      = 8
)

type Bucket struct {
	Kind string
	Tier int
}

type Range struct {
	Low      int  `json:"low"`
	High     int  `json:"high"`
	Measured bool `json:"measured"`
}

type Task struct {
	Kind    string
	Size    int64
	Elapsed int
	Running bool
}

type Ahead struct {
	Kind    string `json:"kind"`
	Low     int    `json:"low"`
	High    int    `json:"high"`
	Running bool   `json:"running"`
	Overdue bool   `json:"overdue"`
}

var managedKinds = map[string]bool{
	"apk": true, "xapk": true, "apks": true, "jar": true, "war": true,
	"dotnet": true, "netbundle": true, "asar": true, "electron": true,
}

var tierScale = []float64{1, 1.5, 2}

func TierOf(size int64) int {
	switch {
	case size <= smallUpTo:
		return 0
	case size <= mediumUpTo:
		return 1
	default:
		return 2
	}
}

func BucketOf(kind string, size int64) Bucket {
	return Bucket{Kind: kind, Tier: TierOf(size)}
}

func SizeBounds(tier int) (above, upTo int64) {
	switch tier {
	case 0:
		return -1, smallUpTo
	case 1:
		return smallUpTo, mediumUpTo
	default:
		return mediumUpTo, 1 << 62
	}
}

func Default(bucket Bucket) Range {
	low, high := 180.0, 600.0
	if managedKinds[bucket.Kind] {
		low, high = 90, 180
	}
	scale := tierScale[min(max(bucket.Tier, 0), len(tierScale)-1)]
	return Range{Low: rounded(low * scale), High: rounded(high * scale)}
}

func FromSamples(bucket Bucket, seconds []int) Range {
	usable := make([]int, 0, len(seconds))
	for _, value := range seconds {
		if value > 0 {
			usable = append(usable, value)
		}
	}
	if len(usable) < minSamples {
		return Default(bucket)
	}
	sort.Ints(usable)
	low := rounded(float64(percentile(usable, 0.5)))
	high := rounded(float64(percentile(usable, 0.9)))
	if high < low+narrowestSpread {
		high = low + narrowestSpread
	}
	return Range{Low: low, High: high, Measured: true}
}

func percentile(sorted []int, fraction float64) int {
	index := int(float64(len(sorted)-1)*fraction + 0.5)
	return sorted[min(max(index, 0), len(sorted)-1)]
}

func rounded(seconds float64) int {
	steps := int(seconds/roundTo + 0.5)
	return max(steps, 1) * roundTo
}

func typical(r Range) int {
	return (r.Low + r.High) / 2
}

func Wait(ahead []Task, lanes int, lookup func(Bucket) Range) int {
	lanes = max(lanes, 1)
	free := make([]int, lanes)
	next := 0
	for _, task := range ahead {
		if !task.Running {
			continue
		}
		remaining := max(typical(lookup(BucketOf(task.Kind, task.Size)))-task.Elapsed, runningFloor)
		if next < lanes {
			free[next] = remaining
			next++
		}
	}
	for _, task := range ahead {
		if task.Running {
			continue
		}
		earliest := 0
		for lane := range free {
			if free[lane] < free[earliest] {
				earliest = lane
			}
		}
		free[earliest] += typical(lookup(BucketOf(task.Kind, task.Size)))
	}
	start := free[0]
	for _, at := range free {
		start = min(start, at)
	}
	if start <= 0 {
		return 0
	}
	return rounded(float64(start))
}

func Listed(ahead []Task, lookup func(Bucket) Range) []Ahead {
	listed := make([]Ahead, 0, min(len(ahead), mostListed))
	for _, task := range ahead {
		if len(listed) == mostListed {
			break
		}
		expected := lookup(BucketOf(task.Kind, task.Size))
		low, high := expected.Low, expected.High
		overdue := task.Running && task.Elapsed >= expected.High
		if task.Running {
			low, high = rounded(float64(max(low-task.Elapsed, runningFloor))), rounded(float64(max(high-task.Elapsed, runningFloor)))
		}
		listed = append(listed, Ahead{Kind: task.Kind, Low: low, High: high, Running: task.Running, Overdue: overdue})
	}
	return listed
}
