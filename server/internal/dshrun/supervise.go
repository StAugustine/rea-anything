package dshrun

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"

	"rea-anything/server/internal/cost"
)

const (
	StatusCompleted      = "completed"
	StatusFailed         = "failed"
	StatusBudgetExceeded = "budget_exceeded"
	StatusStepLimit      = "step_limit"
	StatusTokenLimit     = "token_limit"
	StatusTimeout        = "timeout"

	maxEventBytes = 64 << 20
	stopGrace     = 10 * time.Second
)

type Recorder interface {
	Record(cost.Usage) error
	Spent() float64
}

type Limits struct {
	MaxSteps  int
	MaxTokens int64
	Timeout   time.Duration
}

type Outcome struct {
	Status   string  `json:"status"`
	Steps    int     `json:"steps"`
	Tokens   int64   `json:"tokens"`
	SpentUSD float64 `json:"spent_usd"`
	Detail   string  `json:"detail,omitempty"`
}

type event struct {
	Type  string `json:"type"`
	Phase string `json:"phase"`
	Usage *struct {
		InputTokens      int64 `json:"inputTokens"`
		OutputTokens     int64 `json:"outputTokens"`
		CacheReadTokens  int64 `json:"cacheReadTokens"`
		CacheWriteTokens int64 `json:"cacheWriteTokens"`
	} `json:"usage"`
}

func (l Limits) Validate() error {
	if l.MaxSteps <= 0 || l.MaxTokens <= 0 || l.Timeout <= 0 {
		return fmt.Errorf("limits must be positive, got %+v", l)
	}
	return nil
}

func stepUsage(line []byte) (cost.Usage, bool) {
	var parsed event
	if err := json.Unmarshal(line, &parsed); err != nil {
		return cost.Usage{}, false
	}
	if parsed.Type != "status" || parsed.Phase != "step_end" || parsed.Usage == nil {
		return cost.Usage{}, false
	}
	if parsed.Usage.InputTokens < 0 || parsed.Usage.CacheReadTokens < 0 || parsed.Usage.CacheWriteTokens < 0 {
		return cost.Usage{PromptTokens: -1}, true
	}
	return cost.Usage{
		PromptTokens:       parsed.Usage.InputTokens + parsed.Usage.CacheReadTokens + parsed.Usage.CacheWriteTokens,
		CachedPromptTokens: parsed.Usage.CacheReadTokens,
		CompletionTokens:   parsed.Usage.OutputTokens,
	}, true
}

func breach(recorder Recorder, limits Limits, outcome *Outcome, usage cost.Usage) (string, string) {
	outcome.Steps++
	outcome.Tokens += usage.PromptTokens + usage.CompletionTokens
	err := recorder.Record(usage)
	outcome.SpentUSD = recorder.Spent()
	switch {
	case errors.Is(err, cost.ErrRunBudgetExceeded), errors.Is(err, cost.ErrTotalBudgetExceeded), errors.Is(err, cost.ErrDailyBudgetExceeded):
		return StatusBudgetExceeded, err.Error()
	case err != nil:
		return StatusFailed, err.Error()
	case outcome.Steps >= limits.MaxSteps:
		return StatusStepLimit, fmt.Sprintf("reached %d steps", outcome.Steps)
	case outcome.Tokens >= limits.MaxTokens:
		return StatusTokenLimit, fmt.Sprintf("reached %d tokens", outcome.Tokens)
	}
	return "", ""
}

func Consume(stream io.Reader, recorder Recorder, limits Limits, relay func([]byte) error) (Outcome, error) {
	outcome := Outcome{}
	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 0, 64<<10), maxEventBytes)
	for scanner.Scan() {
		if err := relay(scanner.Bytes()); err != nil {
			outcome.Status, outcome.Detail = StatusFailed, err.Error()
			return outcome, nil
		}
		usage, ok := stepUsage(scanner.Bytes())
		if !ok {
			continue
		}
		if status, detail := breach(recorder, limits, &outcome, usage); status != "" {
			outcome.Status, outcome.Detail = status, detail
			return outcome, nil
		}
	}
	return outcome, scanner.Err()
}

func Supervise(ctx context.Context, name string, args []string, recorder Recorder, limits Limits, events, diagnostics io.Writer) (Outcome, error) {
	if err := limits.Validate(); err != nil {
		return Outcome{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	child := exec.CommandContext(ctx, name, args...)
	child.Stderr = diagnostics
	child.Cancel = func() error { return child.Process.Signal(syscall.SIGTERM) }
	child.WaitDelay = stopGrace
	stdout, err := child.StdoutPipe()
	if err != nil {
		return Outcome{}, err
	}
	if err := child.Start(); err != nil {
		return Outcome{}, fmt.Errorf("start run: %w", err)
	}
	outcome, scanErr := Consume(stdout, recorder, limits, func(line []byte) error {
		_, err := events.Write(append(line, '\n'))
		return err
	})
	if outcome.Status != "" {
		cancel()
	}
	if _, err := io.Copy(io.Discard, stdout); err != nil && scanErr == nil {
		scanErr = err
	}
	waitErr := child.Wait()
	outcome.SpentUSD = recorder.Spent()
	switch {
	case outcome.Status != "":
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		outcome.Status, outcome.Detail = StatusTimeout, fmt.Sprintf("exceeded %s", limits.Timeout)
	case scanErr != nil:
		outcome.Status, outcome.Detail = StatusFailed, scanErr.Error()
	case waitErr != nil:
		outcome.Status, outcome.Detail = StatusFailed, waitErr.Error()
	default:
		outcome.Status = StatusCompleted
	}
	return outcome, nil
}
