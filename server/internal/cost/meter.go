package cost

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrRunBudgetExceeded   = errors.New("run budget exceeded")
	ErrTotalBudgetExceeded = errors.New("total budget exceeded")
)

type Limits struct {
	RunUSD   float64
	TotalUSD float64
}

type Meter struct {
	mu     sync.Mutex
	task   string
	rates  Rates
	limits Limits
	ledger *Ledger
	now    func() time.Time
	spent  float64
}

func NewMeter(task string, rates Rates, limits Limits, ledger *Ledger, now func() time.Time) (*Meter, error) {
	if limits.RunUSD <= 0 || limits.TotalUSD <= 0 {
		return nil, fmt.Errorf("limits must be positive, got %+v", limits)
	}
	total, err := ledger.Total()
	if err != nil {
		return nil, err
	}
	if total >= limits.TotalUSD {
		return nil, fmt.Errorf("%w: spent %.6f of %.2f", ErrTotalBudgetExceeded, total, limits.TotalUSD)
	}
	return &Meter{task: task, rates: rates, limits: limits, ledger: ledger, now: now}, nil
}

func (m *Meter) Spent() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.spent
}

func (m *Meter) Record(usage Usage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	amount, err := m.rates.Cost(usage)
	if err != nil {
		return err
	}
	entry := Entry{
		Time:               m.now().UTC(),
		Task:               m.task,
		Model:              m.rates.Model,
		PromptTokens:       usage.PromptTokens,
		CachedPromptTokens: usage.CachedPromptTokens,
		CompletionTokens:   usage.CompletionTokens,
		CostUSD:            amount,
	}
	if err := m.ledger.Append(entry); err != nil {
		return err
	}
	m.spent += amount
	if m.spent >= m.limits.RunUSD {
		return fmt.Errorf("%w: spent %.6f of %.2f", ErrRunBudgetExceeded, m.spent, m.limits.RunUSD)
	}
	total, err := m.ledger.Total()
	if err != nil {
		return err
	}
	if total >= m.limits.TotalUSD {
		return fmt.Errorf("%w: spent %.6f of %.2f", ErrTotalBudgetExceeded, total, m.limits.TotalUSD)
	}
	return nil
}
