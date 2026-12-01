package executor

import (
	"errors"

	"rea-anything/server/internal/profile"
)

const (
	routeHello  = "/executor/v1/hello"
	routeNext   = "/executor/v1/next"
	routeRuns   = "/executor/v1/runs/"
	partSample  = "sample"
	partOutput  = "output"
	partExit    = "exit"
	sampleToken = "X-Sample-Token"
	maxLanes    = 16
	maxBatch    = 1 << 20
	Protocol    = 3
)

var ErrExecutorLost = errors.New("the remote executor stopped answering")

type Resources struct {
	MemoryBytes int64   `json:"memory_bytes"`
	CPUs        float64 `json:"cpus"`
	PIDs        int64   `json:"pids"`
}

func (r Resources) covers(need Resources) bool {
	return r.MemoryBytes >= need.MemoryBytes && r.CPUs >= need.CPUs && r.PIDs >= need.PIDs
}

type Hello struct {
	Protocol      int       `json:"protocol"`
	Executor      string    `json:"executor"`
	Arch          string    `json:"arch"`
	RunnerDigest  string    `json:"runner_digest"`
	ProfileDigest string    `json:"profile_digest"`
	Lanes         int       `json:"lanes"`
	Ceiling       Resources `json:"ceiling"`
}

type Welcome struct {
	Session string `json:"session"`
}

type Poll struct {
	Session string `json:"session"`
}

type RunRequest struct {
	Run             string         `json:"run"`
	Job             string         `json:"job"`
	Intent          profile.Intent `json:"intent"`
	SampleSHA256    string         `json:"sample_sha256"`
	SampleBytes     int64          `json:"sample_bytes"`
	SampleToken     string         `json:"sample_token"`
	SampleURL       string         `json:"sample_url,omitempty"`
	SampleExpires   int64          `json:"sample_expires,omitempty"`
	Limits          Resources      `json:"limits"`
	TransferSeconds int64          `json:"transfer_seconds"`
	TimeoutSeconds  int64          `json:"timeout_seconds"`
}

type Batch struct {
	Session string `json:"session"`
	Seq     int64  `json:"seq"`
	Data    []byte `json:"data"`
	Sandbox bool   `json:"sandbox"`
	Fetched int64  `json:"fetched,omitempty"`
}

type BatchReply struct {
	Cancel bool `json:"cancel"`
}

type Exit struct {
	Session     string `json:"session"`
	Code        int    `json:"code"`
	OutOfMemory bool   `json:"out_of_memory"`
	TimedOut    bool   `json:"timed_out,omitempty"`
	Diagnostics string `json:"diagnostics"`
}
