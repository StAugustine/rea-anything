package executor

import (
	"testing"
	"time"
)

func TestTheTransferBudgetGrowsWithTheSampleAndIsCapped(t *testing.T) {
	if got := TransferBudget(13); got != transferBase {
		t.Fatalf("a tiny sample gets the base budget: %s", got)
	}
	got := TransferBudget(402202476)
	if got < 30*time.Minute || got > 50*time.Minute {
		t.Fatalf("402MB at the floor rate needs about 40 minutes, got %s", got)
	}
	if got := TransferBudget(1 << 40); got != transferCap {
		t.Fatalf("the budget is capped: %s", got)
	}
	if time.Duration(maxRunSeconds)*time.Second < transferCap+60*time.Minute {
		t.Fatal("the longest transfer plus the longest analysis must fit an executor run")
	}
}
