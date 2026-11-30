package estimate

import "slices"

type Lanes struct {
	Platform int
	User     int
}

type Queued struct {
	Task
	OwnKey  bool
	EarlyOf bool
}

type Outlook struct {
	Wait  int
	Ahead []Task
}

func ForLane(others []Queued, ownKey bool, lanes Lanes, lookup func(Bucket) Range) Outlook {
	platform := make([]int, max(lanes.Platform, 1))
	user := make([]int, max(lanes.User, 0))
	length := func(task Task) int { return typical(lookup(BucketOf(task.Kind, task.Size))) }
	var inPlatform, inUser []Task
	for _, other := range others {
		if !other.Running {
			continue
		}
		remaining := max(length(other.Task)-other.Elapsed, runningFloor)
		if other.OwnKey && occupy(user, remaining) {
			inUser = append(inUser, other.Task)
			continue
		}
		occupy(platform, remaining)
		inPlatform = append(inPlatform, other.Task)
	}
	for _, other := range others {
		if !other.Running && !other.OwnKey && (other.EarlyOf || ownKey) {
			platform[earliest(platform)] += length(other.Task)
			inPlatform = append(inPlatform, other.Task)
		}
	}
	if !ownKey {
		return Outlook{Wait: settle(platform), Ahead: orEmpty(inPlatform)}
	}
	both := slices.Concat(user, platform)
	ahead := inUser
	if len(user) == 0 {
		ahead = inPlatform
	}
	for _, other := range others {
		if !other.Running && other.OwnKey && other.EarlyOf {
			both[earliest(both)] += length(other.Task)
			ahead = append(ahead, other.Task)
		}
	}
	return Outlook{Wait: settle(both), Ahead: orEmpty(ahead)}
}

func orEmpty(tasks []Task) []Task {
	if tasks == nil {
		return []Task{}
	}
	return tasks
}

func occupy(slots []int, remaining int) bool {
	for i := range slots {
		if slots[i] == 0 {
			slots[i] = remaining
			return true
		}
	}
	return false
}

func earliest(slots []int) int {
	first := 0
	for i := range slots {
		if slots[i] < slots[first] {
			first = i
		}
	}
	return first
}

func settle(slots []int) int {
	start := slots[earliest(slots)]
	if start <= 0 {
		return 0
	}
	return rounded(float64(start))
}
