package worker

import (
	"encoding/json"
	"regexp"
	"strings"

	"rea-anything/server/internal/finding"
)

const (
	findingTool     = "mcp__findings__emit_finding"
	overviewTool    = "mcp__findings__write_overview"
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
	Reason *turnReason     `json:"reason"`

	Identity json.RawMessage `json:"identity"`
}

const (
	identityEvent = "identity"
	preparePrefix = "prepare-"
)

type turnReason struct {
	Kind  string `json:"kind"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

const (
	modelKeyRejected = "the model key was rejected"
	modelKeyNoCredit = "the model key has no credit left"
	modelUnreachable = "the model service could not be reached"
)

var modelFailures = map[string]string{
	"AUTH": modelKeyRejected, "INVALID_CREDENTIAL": modelKeyRejected, "MISSING_CREDENTIAL": modelKeyRejected,
	"QUOTA": modelKeyNoCredit, "ACCOUNT_QUOTA": modelKeyNoCredit,
	"RATE_LIMIT": modelUnreachable, "SERVER": modelUnreachable, "TIMEOUT": modelUnreachable, "TRANSPORT": modelUnreachable,
}

var (
	providerCreditWords = regexp.MustCompile(`(?i)\b402\b|insufficient[\s_-]*credit|no[\s_-]*credit|credit[\s_-]+required|quote_exceeded|quota|balance|overdue|spend(?:ing)?[\s_-]+limit|budget|\blimit\b`)
	ambiguousCodes      = map[string]bool{"AUTH": true, "PI_AI_ERROR": true, "HTTP_402": true}
)

func classifyModelFailure(code, message string) string {
	if ambiguousCodes[code] && providerCreditWords.MatchString(message) {
		return modelKeyNoCredit
	}
	return modelFailures[code]
}

type pendingCall struct {
	tool  string
	input json.RawMessage
}

type collector struct {
	watch func(tool string, input json.RawMessage, inFlight bool, calls int)

	identity   func(raw json.RawMessage)
	identified bool
	sealed     bool

	current string
	calls   int

	currentTool  string
	currentInput json.RawMessage

	pending  map[string]pendingCall
	overview func(finding.Overview) error
	accept   func(finding.Finding) error
	progress func(steps int)
	steps    int
	report   string
	modelErr string
	accepted int
	rejected int
}

func newCollector(accept func(finding.Finding) error, overview func(finding.Overview) error, progress func(steps int)) *collector {
	return &collector{pending: map[string]pendingCall{}, accept: accept, overview: overview, progress: progress}
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func fromPrepare(event runEvent) bool {
	switch event.Type {
	case identityEvent:
		return true
	case "tool_call", "tool_result":
		return strings.HasPrefix(event.CallID, preparePrefix)
	}
	return false
}

func (c *collector) handle(line []byte) error {
	var event runEvent
	if err := json.Unmarshal(line, &event); err != nil {
		return nil
	}
	if !fromPrepare(event) {
		c.sealed = true
	}
	switch event.Type {
	case identityEvent:
		if c.sealed || c.identified || c.identity == nil {
			return nil
		}
		c.identified = true
		c.identity(event.Identity)
	case "tool_call":
		if !strings.HasPrefix(event.CallID, preparePrefix) {
			c.current = event.CallID
			c.observe(event.Tool, event.Input, true)
		}
		ours := event.Tool == findingTool || event.Tool == overviewTool
		if ours && event.CallID != "" && len(c.pending) < maxPendingCalls {
			c.pending[event.CallID] = pendingCall{tool: event.Tool, input: event.Input}
		}
	case "tool_result":
		if !strings.HasPrefix(event.CallID, preparePrefix) {
			c.calls++
			if event.CallID == c.current {
				c.observe(c.currentTool, c.currentInput, false)
			}
		}
		call, ok := c.pending[event.CallID]
		if !ok {
			return nil
		}
		delete(c.pending, event.CallID)
		if event.Status != resultCompleted {
			c.rejected++
			return nil
		}
		return c.settle(call)
	case "status":
		if event.Phase == "step_end" {
			c.steps++
			c.progress(c.steps)
		}
		if event.Phase == "turn_end" && event.Reason != nil && event.Reason.Kind == "error" {
			c.modelErr = classifyModelFailure(event.Reason.Error.Code, event.Reason.Error.Message)
		}
	case "final":
		c.report = truncateRunes(event.Text, maxReportRunes)
	}
	return nil
}

func (c *collector) observe(tool string, input json.RawMessage, inFlight bool) {
	c.currentTool, c.currentInput = tool, input
	if c.watch != nil {
		c.watch(tool, input, inFlight, c.calls)
	}
}

func (c *collector) settle(call pendingCall) error {
	if call.tool == overviewTool {
		parsed, err := finding.ParseOverview(call.input)
		if err != nil {
			c.rejected++
			return nil
		}
		return c.overview(parsed)
	}
	parsed, err := finding.Parse(call.input)
	if err != nil {
		c.rejected++
		return nil
	}
	if err := c.accept(parsed); err != nil {
		return err
	}
	c.accepted++
	return nil
}
