package dshrun

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/cost"
)

const stepLine = `{"type":"status","phase":"step_end","turn":1,"step":1,"usage":{"inputTokens":1000000,"outputTokens":0,"totalTokens":1000000}}`

var testRates = cost.Rates{Model: "m", PromptUSDPerMTok: 0.1, CacheReadUSDPerMTok: 0.1, CompletionUSDPerMTok: 0.4}

func newMeter(t *testing.T, limits cost.Limits) (*cost.Meter, *cost.Ledger) {
	t.Helper()
	ledger := cost.OpenLedger(filepath.Join(t.TempDir(), "spend.jsonl"))
	meter, err := cost.NewMeter("test", testRates, limits, ledger, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return meter, ledger
}

func script(lines ...string) []string {
	var body strings.Builder
	for _, line := range lines {
		body.WriteString("printf '%s\\n' '" + line + "'\n")
	}
	return []string{"-c", body.String()}
}

func generous() Limits {
	return Limits{MaxSteps: 100, MaxTokens: 1 << 40, Timeout: 20 * time.Second}
}

func supervise(t *testing.T, args []string, meter Recorder, limits Limits) (Outcome, string) {
	t.Helper()
	var events, diagnostics bytes.Buffer
	outcome, err := Supervise(context.Background(), "sh", args, meter, limits, &events, &diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	return outcome, events.String()
}

func TestCompletedRunIsMeteredAndRelayed(t *testing.T) {
	meter, ledger := newMeter(t, cost.Limits{RunUSD: 0.5, TotalUSD: 2})
	outcome, events := supervise(t, script(`{"type":"text","text":"hi"}`, stepLine, `not json`, stepLine, `{"type":"final","text":"done"}`), meter, generous())
	if outcome.Status != StatusCompleted || outcome.Steps != 2 || outcome.Tokens != 2_000_000 {
		t.Fatalf("%+v", outcome)
	}
	total, err := ledger.Total()
	if err != nil || total < 0.199 || total > 0.201 || outcome.SpentUSD != meter.Spent() {
		t.Fatalf("ledger %v %v outcome %+v", total, err, outcome)
	}
	if !strings.Contains(events, `"final"`) || !strings.Contains(events, "not json") {
		t.Fatalf("events not relayed: %s", events)
	}
}

func TestBudgetBreachStopsTheRun(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 0.25, TotalUSD: 2})
	args := script(stepLine, stepLine, stepLine)
	args[1] += "sleep 60\nprintf '%s\\n' '" + stepLine + "'\n"
	started := time.Now()
	outcome, _ := supervise(t, args, meter, generous())
	if outcome.Status != StatusBudgetExceeded || outcome.Steps != 3 {
		t.Fatalf("%+v", outcome)
	}
	if time.Since(started) > 15*time.Second {
		t.Fatalf("run was not stopped promptly: %s", time.Since(started))
	}
}

func TestTotalBudgetBreachStopsTheRun(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 0.15})
	outcome, _ := supervise(t, script(stepLine, stepLine, stepLine), meter, generous())
	if outcome.Status != StatusBudgetExceeded || outcome.Steps != 2 {
		t.Fatalf("%+v", outcome)
	}
}

func TestStepLimit(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	limits := generous()
	limits.MaxSteps = 2
	outcome, _ := supervise(t, script(stepLine, stepLine, stepLine, stepLine), meter, limits)
	if outcome.Status != StatusStepLimit || outcome.Steps != 2 {
		t.Fatalf("%+v", outcome)
	}
}

func TestTokenLimit(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	limits := generous()
	limits.MaxTokens = 1_500_000
	outcome, _ := supervise(t, script(stepLine, stepLine, stepLine), meter, limits)
	if outcome.Status != StatusTokenLimit || outcome.Steps != 2 {
		t.Fatalf("%+v", outcome)
	}
}

func TestTimeout(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	limits := generous()
	limits.Timeout = 300 * time.Millisecond
	started := time.Now()
	outcome, _ := supervise(t, []string{"-c", "sleep 60"}, meter, limits)
	if outcome.Status != StatusTimeout {
		t.Fatalf("%+v", outcome)
	}
	if time.Since(started) > 15*time.Second {
		t.Fatalf("timeout not enforced: %s", time.Since(started))
	}
}

func TestFailedRun(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	outcome, _ := supervise(t, []string{"-c", "exit 7"}, meter, generous())
	if outcome.Status != StatusFailed {
		t.Fatalf("%+v", outcome)
	}
}

func TestInvalidUsageFailsTheRun(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	bad := `{"type":"status","phase":"step_end","usage":{"inputTokens":-5,"outputTokens":1}}`
	outcome, _ := supervise(t, script(bad, stepLine), meter, generous())
	if outcome.Status != StatusFailed || outcome.Steps != 1 {
		t.Fatalf("%+v", outcome)
	}
}

func TestRejectsNonPositiveLimits(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	var sink bytes.Buffer
	if _, err := Supervise(context.Background(), "true", nil, meter, Limits{}, &sink, &sink); err == nil {
		t.Fatal("zero limits accepted")
	}
}

func TestCacheTokensAreChargedAndCounted(t *testing.T) {
	rates := cost.Rates{Model: "m", PromptUSDPerMTok: 0.1, CacheReadUSDPerMTok: 0.01, CompletionUSDPerMTok: 0.4}
	ledger := cost.OpenLedger(filepath.Join(t.TempDir(), "spend.jsonl"))
	meter, err := cost.NewMeter("test", rates, cost.Limits{RunUSD: 5, TotalUSD: 20}, ledger, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"type":"status","phase":"step_end","usage":{"inputTokens":1000000,"outputTokens":0,"cacheReadTokens":2000000,"cacheWriteTokens":1000000}}`
	outcome, _ := supervise(t, script(line), meter, generous())
	if outcome.Status != StatusCompleted || outcome.Tokens != 4_000_000 {
		t.Fatalf("%+v", outcome)
	}
	want := 2*0.1 + 2*0.01
	if outcome.SpentUSD < want-1e-9 || outcome.SpentUSD > want+1e-9 {
		t.Fatalf("spent %v want %v", outcome.SpentUSD, want)
	}
}

func TestNegativeCacheTokensFailTheRun(t *testing.T) {
	meter, _ := newMeter(t, cost.Limits{RunUSD: 5, TotalUSD: 20})
	bad := `{"type":"status","phase":"step_end","usage":{"inputTokens":10,"outputTokens":1,"cacheReadTokens":-20}}`
	outcome, _ := supervise(t, script(bad), meter, generous())
	if outcome.Status != StatusFailed {
		t.Fatalf("%+v", outcome)
	}
}
