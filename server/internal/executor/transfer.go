package executor

import "time"

const (
	transferBase   = 2 * time.Minute
	transferFloor  = 160 << 10
	transferCap    = 90 * time.Minute
	stagingGrace   = 2 * time.Minute
	minimumAnalyze = time.Second
)

func TransferBudget(bytes int64) time.Duration {
	if bytes < 0 {
		bytes = 0
	}
	return min(transferBase+time.Duration(bytes/transferFloor)*time.Second, transferCap)
}

func (r *Remote) Staging(bytes int64) time.Duration {
	return TransferBudget(bytes) + stagingGrace
}
