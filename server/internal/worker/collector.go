package worker

import (
	"encoding/json"

	"rea-anything/server/internal/finding"
)

const (
	findingTool     = "mcp__findings__emit_finding"
	resultCompleted = "completed"
	maxPendingCalls = 64
	maxReportRunes  = 60_000
)

type runEvent struct {
	Type   string          `json:"type"`
	CallID string          `json:"callId"`
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	Status string          `json:"status"`
	Phase  string          `json:"phase"`
	Text   string          `json:"text"`
}

type collector struct {
	pending  map[string]json.RawMessage
	accept   func(finding.Finding) error
	progress func(steps int)
	steps    int
	report   string
	accepted int
	rejected int
}

func newCollector(accept func(finding.Finding) error, progress func(steps int)) *collector {
	return &collector{pending: map[string]json.RawMessage{}, accept: accept, progress: progress}
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func (c *collector) handle(line []byte) error {
	var event runEvent
	if err := json.Unmarshal(line, &event); err != nil {
		return nil
	}
	switch event.Type {
	case "tool_call":
		if event.Tool == findingTool && event.CallID != "" && len(c.pending) < maxPendingCalls {
			c.pending[event.CallID] = event.Input
		}
	case "tool_result":
		input, ok := c.pending[event.CallID]
		if !ok {
			return nil
		}
		delete(c.pending, event.CallID)
		if event.Status != resultCompleted {
			c.rejected++
			return nil
		}
		parsed, err := finding.Parse(input)
		if err != nil {
			c.rejected++
			return nil
		}
		if err := c.accept(parsed); err != nil {
			return err
		}
		c.accepted++
	case "status":
		if event.Phase == "step_end" {
			c.steps++
			c.progress(c.steps)
		}
	case "final":
		c.report = truncateRunes(event.Text, maxReportRunes)
	}
	return nil
}
