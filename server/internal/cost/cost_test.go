package cost

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const catalogJSON = `{"data":[
{"id":"other/model","pricings":{"prompt":[{"value":9,"unit":"perMTokens","currency":"USD"}],"completion":[{"value":9,"unit":"perMTokens","currency":"USD"}]}},
{"id":"deepseek/flash","pricings":{
 "prompt":[{"value":0.075,"unit":"perMTokens","currency":"USD"},{"value":0.15,"unit":"perMTokens","currency":"USD"}],
 "input_cache_read":[{"value":0.0015,"unit":"perMTokens","currency":"USD"},{"value":0.003,"unit":"perMTokens","currency":"USD"}],
 "completion":[{"value":0.3,"unit":"perMTokens","currency":"USD"},{"value":0.6,"unit":"perMTokens","currency":"USD"}]}},
{"id":"no/cache","pricings":{"prompt":[{"value":2,"unit":"perMTokens","currency":"USD"}],"completion":[{"value":4,"unit":"perMTokens","currency":"USD"}]}},
{"id":"odd/unit","pricings":{"prompt":[{"value":2,"unit":"perKTokens","currency":"USD"}],"completion":[{"value":4,"unit":"perMTokens","currency":"USD"}]}},
{"id":"odd/currency","pricings":{"prompt":[{"value":2,"unit":"perMTokens","currency":"CNY"}],"completion":[{"value":4,"unit":"perMTokens","currency":"USD"}]}},
{"id":"free/model","pricings":{"prompt":[{"value":0,"unit":"perMTokens","currency":"USD"}],"completion":[{"value":4,"unit":"perMTokens","currency":"USD"}]}},
{"id":"half/priced","pricings":{"prompt":[{"value":2,"unit":"perMTokens","currency":"USD"}]}}
]}`

var flashRates = Rates{Model: "deepseek/flash", PromptUSDPerMTok: 0.15, CacheReadUSDPerMTok: 0.003, CompletionUSDPerMTok: 0.6}

func fixedClock() time.Time {
	return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
}

func closeTo(a, b float64) bool {
	return math.Abs(a-b) < 1e-12
}

func newLedger(t *testing.T) *Ledger {
	t.Helper()
	return OpenLedger(filepath.Join(t.TempDir(), "spend.jsonl"))
}

func TestParseRatesUsesHighestTier(t *testing.T) {
	rates, err := ParseRates([]byte(catalogJSON), "deepseek/flash")
	if err != nil {
		t.Fatal(err)
	}
	if rates != flashRates {
		t.Fatalf("got %+v want %+v", rates, flashRates)
	}
}

func TestParseRatesChargesCacheAtPromptRateWhenUnlisted(t *testing.T) {
	rates, err := ParseRates([]byte(catalogJSON), "no/cache")
	if err != nil {
		t.Fatal(err)
	}
	if rates.CacheReadUSDPerMTok != rates.PromptUSDPerMTok {
		t.Fatalf("cache rate %v should equal prompt rate %v", rates.CacheReadUSDPerMTok, rates.PromptUSDPerMTok)
	}
}

func TestParseRatesRejectsUnusablePricing(t *testing.T) {
	for _, model := range []string{"missing/model", "odd/unit", "odd/currency", "free/model", "half/priced"} {
		if _, err := ParseRates([]byte(catalogJSON), model); !errors.Is(err, ErrModelNotPriced) {
			t.Errorf("%s: got %v want ErrModelNotPriced", model, err)
		}
	}
	if _, err := ParseRates([]byte("not json"), "deepseek/flash"); err == nil {
		t.Error("malformed catalog accepted")
	}
}

func TestFetchRates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(catalogJSON)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	rates, err := FetchRates(context.Background(), server.Client(), server.URL, "deepseek/flash")
	if err != nil {
		t.Fatal(err)
	}
	if rates != flashRates {
		t.Fatalf("got %+v", rates)
	}
}

func TestFetchRatesRejectsErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, catalogJSON, http.StatusBadGateway)
	}))
	defer server.Close()
	if _, err := FetchRates(context.Background(), server.Client(), server.URL, "deepseek/flash"); err == nil {
		t.Fatal("error status accepted")
	}
}

func TestCost(t *testing.T) {
	got, err := flashRates.Cost(Usage{PromptTokens: 1_000_000, CachedPromptTokens: 400_000, CompletionTokens: 100_000})
	if err != nil {
		t.Fatal(err)
	}
	want := 0.6*0.15 + 0.4*0.003 + 0.1*0.6
	if !closeTo(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCostRejectsInvalidUsage(t *testing.T) {
	invalid := []Usage{
		{PromptTokens: -1},
		{CompletionTokens: -1},
		{PromptTokens: 5, CachedPromptTokens: -1},
		{PromptTokens: 5, CachedPromptTokens: 6},
	}
	for _, usage := range invalid {
		if _, err := flashRates.Cost(usage); err == nil {
			t.Errorf("accepted %+v", usage)
		}
	}
}

func TestLedgerAppendAndTotal(t *testing.T) {
	ledger := newLedger(t)
	total, err := ledger.Total()
	if err != nil || total != 0 {
		t.Fatalf("empty ledger: %v %v", total, err)
	}
	for _, amount := range []float64{0.25, 0.5} {
		if err := ledger.Append(Entry{Time: fixedClock(), Task: "t", Model: "m", CostUSD: amount}); err != nil {
			t.Fatal(err)
		}
	}
	total, err = ledger.Total()
	if err != nil || !closeTo(total, 0.75) {
		t.Fatalf("got %v %v", total, err)
	}
	reopened, err := OpenLedger(ledger.path).Total()
	if err != nil || !closeTo(reopened, 0.75) {
		t.Fatalf("reopened: %v %v", reopened, err)
	}
}

func TestLedgerNamesTheExecutorOnlyWhenThereIsOne(t *testing.T) {
	ledger := newLedger(t)
	meter, err := NewMeter("run", flashRates, Limits{RunUSD: 0.5, TotalUSD: 2}, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := meter.Record(Usage{PromptTokens: 10}); err != nil {
		t.Fatal(err)
	}
	meter.RunsOn("mac-mini")
	if err := meter.Record(Usage{PromptTokens: 10}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ledger.path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || strings.Contains(lines[0], "executor") || !strings.Contains(lines[1], `"executor":"mac-mini"`) {
		t.Fatalf("%q", lines)
	}
	old := `{"time":"2026-11-01T00:00:00Z","task":"t","model":"m","cost_usd":0.1}` + "\n"
	if err := os.WriteFile(ledger.path, append([]byte(old), data...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Total(); err != nil {
		t.Fatalf("lines written before the field existed must still read: %v", err)
	}
}

func TestLedgerFailsClosedOnCorruption(t *testing.T) {
	for _, content := range []string{"{broken\n", `{"cost_usd":-1}` + "\n"} {
		ledger := newLedger(t)
		if err := os.WriteFile(ledger.path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ledger.Total(); err == nil {
			t.Errorf("accepted %q", content)
		}
		if _, err := NewMeter("t", flashRates, Limits{RunUSD: 0.5, TotalUSD: 2}, ledger, fixedClock); err == nil {
			t.Errorf("meter admitted with ledger %q", content)
		}
	}
}

func TestMeterStopsAtRunLimit(t *testing.T) {
	ledger := newLedger(t)
	meter, err := NewMeter("run-1", flashRates, Limits{RunUSD: 0.5, TotalUSD: 2}, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	step := Usage{PromptTokens: 2_000_000}
	if err := meter.Record(step); err != nil {
		t.Fatalf("first call at 0.30: %v", err)
	}
	if err := meter.Record(step); !errors.Is(err, ErrRunBudgetExceeded) {
		t.Fatalf("second call at 0.60: got %v", err)
	}
	if !closeTo(meter.Spent(), 0.6) {
		t.Fatalf("spent %v", meter.Spent())
	}
	total, err := ledger.Total()
	if err != nil || !closeTo(total, 0.6) {
		t.Fatalf("ledger must keep the overrun: %v %v", total, err)
	}
}

func TestMeterStopsExactlyAtRunLimit(t *testing.T) {
	rates := Rates{Model: "m", PromptUSDPerMTok: 0.5, CacheReadUSDPerMTok: 0.5, CompletionUSDPerMTok: 0.5}
	meter, err := NewMeter("run", rates, Limits{RunUSD: 0.5, TotalUSD: 2}, newLedger(t), fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := meter.Record(Usage{PromptTokens: 1_000_000}); !errors.Is(err, ErrRunBudgetExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestMeterStopsAtTotalLimitAcrossRuns(t *testing.T) {
	ledger := newLedger(t)
	limits := Limits{RunUSD: 0.5, TotalUSD: 0.7}
	step := Usage{PromptTokens: 2_000_000}
	first, err := NewMeter("run-1", flashRates, limits, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Record(step); err != nil {
		t.Fatal(err)
	}
	second, err := NewMeter("run-2", flashRates, limits, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Record(step); err != nil {
		t.Fatalf("total 0.60 of 0.70: %v", err)
	}
	third, err := NewMeter("run-3", flashRates, limits, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := third.Record(step); !errors.Is(err, ErrTotalBudgetExceeded) {
		t.Fatalf("total 0.90 of 0.70: got %v", err)
	}
	if _, err := NewMeter("run-4", flashRates, limits, ledger, fixedClock); !errors.Is(err, ErrTotalBudgetExceeded) {
		t.Fatalf("new run after exhaustion: got %v", err)
	}
}

func TestMeterRejectsInvalidInput(t *testing.T) {
	ledger := newLedger(t)
	if _, err := NewMeter("t", flashRates, Limits{RunUSD: 0, TotalUSD: 2}, ledger, fixedClock); err == nil {
		t.Error("zero run limit accepted")
	}
	meter, err := NewMeter("t", flashRates, Limits{RunUSD: 0.5, TotalUSD: 2}, ledger, fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := meter.Record(Usage{PromptTokens: -5}); err == nil {
		t.Error("negative usage accepted")
	}
	if meter.Spent() != 0 {
		t.Errorf("invalid usage changed spend to %v", meter.Spent())
	}
}

func TestDailyLimitResetsAtUTCMidnight(t *testing.T) {
	ledger := newLedger(t)
	limits := Limits{RunUSD: 0.5, DailyUSD: 0.5}
	step := Usage{PromptTokens: 2_000_000}
	now := time.Date(2026, 11, 28, 23, 50, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, task := range []string{"a", "b"} {
		meter, err := NewMeter(task, flashRates, limits, ledger, clock)
		if err != nil {
			t.Fatal(err)
		}
		if err := meter.Record(step); task == "b" && !errors.Is(err, ErrDailyBudgetExceeded) {
			t.Fatalf("0.60 of 0.50 today: got %v", err)
		}
	}
	if _, err := NewMeter("c", flashRates, limits, ledger, clock); !errors.Is(err, ErrDailyBudgetExceeded) {
		t.Fatalf("same day after exhaustion: got %v", err)
	}
	now = time.Date(2026, 11, 29, 0, 0, 0, 0, time.FixedZone("east", 8*3600))
	if _, err := NewMeter("d", flashRates, limits, ledger, clock); !errors.Is(err, ErrDailyBudgetExceeded) {
		t.Fatalf("local midnight is still the same UTC day: got %v", err)
	}
	now = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	next, err := NewMeter("e", flashRates, limits, ledger, clock)
	if err != nil {
		t.Fatalf("next day: %v", err)
	}
	if err := next.Record(step); err != nil {
		t.Fatalf("0.30 of 0.50 on the new day: %v", err)
	}
	total, err := ledger.Total()
	if err != nil || !closeTo(total, 0.9) {
		t.Fatalf("ledger lost history: %v %v", total, err)
	}
}

func TestTotalLimitStillAppliesBesideDaily(t *testing.T) {
	ledger := newLedger(t)
	yesterday := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	if err := ledger.Append(Entry{Time: yesterday, Task: "old", Model: "m", CostUSD: 1.9}); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return yesterday.Add(24 * time.Hour) }
	if _, err := NewMeter("t", flashRates, Limits{RunUSD: 0.5, DailyUSD: 1}, ledger, clock); err != nil {
		t.Fatalf("daily only: %v", err)
	}
	meter, err := NewMeter("t", flashRates, Limits{RunUSD: 0.5, DailyUSD: 1, TotalUSD: 2}, ledger, clock)
	if err != nil {
		t.Fatal(err)
	}
	if err := meter.Record(Usage{PromptTokens: 2_000_000}); !errors.Is(err, ErrTotalBudgetExceeded) {
		t.Fatalf("2.20 of 2.00 in total: got %v", err)
	}
}

func TestLimitsNeedACeiling(t *testing.T) {
	for _, limits := range []Limits{{RunUSD: 0.5}, {RunUSD: 0.5, DailyUSD: -1, TotalUSD: 2}, {RunUSD: 0.5, DailyUSD: 1, TotalUSD: -1}} {
		if _, err := NewMeter("t", flashRates, limits, newLedger(t), fixedClock); err == nil {
			t.Errorf("accepted %+v", limits)
		}
	}
}

func TestFetchRatesPatientlyRetriesTransientFailuresOnly(t *testing.T) {
	calls := 0
	failFirst := 2
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls <= failFirst {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"deepseek/flash","pricings":{"prompt":[{"value":0.5,"unit":"perMTokens","currency":"USD"}],"completion":[{"value":1,"unit":"perMTokens","currency":"USD"}]}}]}`)
	}))
	defer server.Close()
	ctx := context.Background()
	rates, err := FetchRatesPatiently(ctx, server.Client(), server.URL, "deepseek/flash", 3, time.Millisecond)
	if err != nil || rates.PromptUSDPerMTok != 0.5 || calls != 3 {
		t.Fatalf("%+v %v after %d calls", rates, err, calls)
	}
	calls, failFirst = 0, 99
	if _, err := FetchRatesPatiently(ctx, server.Client(), server.URL, "deepseek/flash", 3, time.Millisecond); err == nil || calls != 3 {
		t.Fatalf("%v after %d calls", err, calls)
	}
	calls, failFirst = 0, 0
	if _, err := FetchRatesPatiently(ctx, server.Client(), server.URL, "someone/else", 3, time.Millisecond); !errors.Is(err, ErrModelNotPriced) || calls != 1 {
		t.Fatalf("%v after %d calls", err, calls)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	calls, failFirst = 0, 99
	if _, err := FetchRatesPatiently(stopped, server.Client(), server.URL, "deepseek/flash", 3, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}
