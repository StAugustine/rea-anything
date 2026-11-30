package cost

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"
)

type Entry struct {
	Time               time.Time `json:"time"`
	Task               string    `json:"task"`
	Model              string    `json:"model"`
	PromptTokens       int64     `json:"prompt_tokens"`
	CachedPromptTokens int64     `json:"cached_prompt_tokens"`
	CompletionTokens   int64     `json:"completion_tokens"`
	CostUSD            float64   `json:"cost_usd"`
	Executor           string    `json:"executor,omitempty"`
}

type Ledger struct {
	mu   sync.Mutex
	path string
}

func OpenLedger(path string) *Ledger {
	return &Ledger{path: path}
}

type Spend struct {
	Total float64
	Since float64
}

func (l *Ledger) Total() (float64, error) {
	spend, err := l.Spend(time.Time{})
	return spend.Total, err
}

func (l *Ledger) Spend(since time.Time) (Spend, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.spend(since)
}

func (l *Ledger) Append(entry Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.append(entry)
}

func (l *Ledger) spend(since time.Time) (Spend, error) {
	data, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Spend{}, nil
	}
	if err != nil {
		return Spend{}, fmt.Errorf("read ledger: %w", err)
	}
	var sum Spend
	scanner := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for scanner.Scan() {
		line++
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return Spend{}, fmt.Errorf("ledger line %d: %w", line, err)
		}
		if entry.CostUSD < 0 {
			return Spend{}, fmt.Errorf("ledger line %d: negative cost", line)
		}
		sum.Total += entry.CostUSD
		if !entry.Time.Before(since) {
			sum.Since += entry.CostUSD
		}
	}
	if err := scanner.Err(); err != nil {
		return Spend{}, fmt.Errorf("scan ledger: %w", err)
	}
	return sum, nil
}

func (l *Ledger) append(entry Entry) error {
	encoded, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode ledger entry: %w", err)
	}
	file, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open ledger: %w", err)
	}
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return errors.Join(fmt.Errorf("write ledger: %w", err), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("sync ledger: %w", err), file.Close())
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close ledger: %w", err)
	}
	return nil
}
