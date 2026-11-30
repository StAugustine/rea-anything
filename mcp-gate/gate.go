package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync"
)

const (
	methodToolsList    = "tools/list"
	methodToolsCall    = "tools/call"
	codeInvalidRequest = -32600
	codeInvalidParams  = -32602
	providerTimeout    = `"code":"provider_timeout"`
	stoppedMessage     = "the analysis engine already ran out of time importing this program in this sandbox; another call would start the whole import again and run out of time the same way. Use the remaining tools and report from what you already have"
)

type envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type errorReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcError        `json:"error"`
}

type Gate struct {
	mu           sync.Mutex
	allowed      map[string]struct{}
	pendingLists map[string]struct{}
	pathRoots    []string
	required     map[string]map[string]string
	maxLimit     float64
	stopping     map[string]struct{}
	pendingCalls map[string]struct{}
	timedOut     bool
}

func (g *Gate) StopAfterTimeout(tools ...string) error {
	if len(tools) == 0 {
		return fmt.Errorf("at least one tool to stop is required")
	}
	g.stopping = map[string]struct{}{}
	for _, tool := range tools {
		if !g.permits(tool) {
			return fmt.Errorf("tool %q to stop after a timeout is not allowed", tool)
		}
		g.stopping[tool] = struct{}{}
	}
	return nil
}

func (g *Gate) stopped(tool string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, stops := g.stopping[tool]
	return stops && g.timedOut
}

func reportsTimeout(result json.RawMessage) bool {
	var outcome struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(result, &outcome); err != nil || !outcome.IsError {
		return false
	}
	for _, part := range outcome.Content {
		if strings.Contains(part.Text, providerTimeout) {
			return true
		}
	}
	return false
}

func (g *Gate) RequireArguments(rules ...string) error {
	g.required = map[string]map[string]string{}
	for _, rule := range rules {
		target, value, hasValue := strings.Cut(rule, "=")
		tool, argument, hasArgument := strings.Cut(target, ".")
		if !hasValue || !hasArgument || tool == "" || argument == "" || value == "" {
			return fmt.Errorf("required argument %q must look like tool.argument=value", rule)
		}
		if !g.permits(tool) {
			return fmt.Errorf("required argument %q names a tool that is not allowed", rule)
		}
		if g.required[tool] == nil {
			g.required[tool] = map[string]string{}
		}
		g.required[tool][argument] = value
	}
	return nil
}

func (g *Gate) CapLimits(most int) error {
	if most <= 0 {
		return fmt.Errorf("the largest page size must be positive, got %d", most)
	}
	g.maxLimit = float64(most)
	return nil
}

func (g *Gate) withinLimit(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if size, isNumber := item.(float64); key == "limit" && isNumber && size > g.maxLimit {
				return fmt.Errorf("argument \"limit\" must be at most %d; ask for a smaller page and continue with offset", int(g.maxLimit))
			}
			if err := g.withinLimit(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := g.withinLimit(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *Gate) argumentsFollowRules(tool string, raw json.RawMessage) error {
	rules := g.required[tool]
	if len(rules) == 0 && g.maxLimit == 0 {
		return nil
	}
	arguments := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &arguments); err != nil {
			return fmt.Errorf("arguments are not a JSON object")
		}
	}
	for argument, value := range rules {
		if given, isText := arguments[argument].(string); !isText || given != value {
			return fmt.Errorf("tool %q must be called with argument %q set to %q", tool, argument, value)
		}
	}
	if g.maxLimit == 0 {
		return nil
	}
	return g.withinLimit(arguments)
}

func (g *Gate) ConfinePaths(roots ...string) error {
	if len(roots) == 0 {
		return fmt.Errorf("at least one path root is required")
	}
	for _, root := range roots {
		if !path.IsAbs(root) || path.Clean(root) != root || root == "/" {
			return fmt.Errorf("path root %q must be a clean absolute directory other than /", root)
		}
	}
	g.pathRoots = roots
	return nil
}

func (g *Gate) rootList() string {
	return strings.Join(g.pathRoots, " or ")
}

func namesAPath(key string) bool {
	return key == "path" || key == "paths" || key == "root" || key == "roots" ||
		strings.HasSuffix(key, "_path") || strings.HasSuffix(key, "_paths") || strings.HasSuffix(key, "_root") || strings.HasSuffix(key, "_roots")
}

func (g *Gate) inside(candidate string) bool {
	if !path.IsAbs(candidate) || path.Clean(candidate) != candidate || strings.ContainsRune(candidate, 0) {
		return false
	}
	for _, root := range g.pathRoots {
		if strings.HasPrefix(candidate, root+"/") {
			return true
		}
	}
	return false
}

func (g *Gate) pathValue(key string, value any) error {
	switch typed := value.(type) {
	case string:
		if !g.inside(typed) {
			return fmt.Errorf("argument %q must be a path inside %s", key, g.rootList())
		}
	case []any:
		for _, item := range typed {
			if err := g.pathValue(key, item); err != nil {
				return err
			}
		}
	case map[string]any:
		return g.confined(typed)
	case nil:
	default:
		return fmt.Errorf("argument %q must be a path inside %s", key, g.rootList())
	}
	return nil
}

func (g *Gate) confined(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if namesAPath(key) {
				if err := g.pathValue(key, item); err != nil {
					return err
				}
				continue
			}
			if err := g.confined(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := g.confined(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *Gate) argumentsStayInside(raw json.RawMessage) error {
	if len(g.pathRoots) == 0 || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var arguments any
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return fmt.Errorf("arguments are not valid JSON")
	}
	return g.confined(arguments)
}

func NewGate(allowed []string) (*Gate, error) {
	if len(allowed) == 0 {
		return nil, fmt.Errorf("allowlist is empty")
	}
	set := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		if name == "" {
			return nil, fmt.Errorf("allowlist contains an empty tool name")
		}
		set[name] = struct{}{}
	}
	return &Gate{allowed: set, pendingLists: map[string]struct{}{}, pendingCalls: map[string]struct{}{}}, nil
}

func (g *Gate) permits(name string) bool {
	_, ok := g.allowed[name]
	return ok
}

func reject(id json.RawMessage, code int, message string) []byte {
	if len(id) == 0 {
		return nil
	}
	encoded, err := json.Marshal(errorReply{JSONRPC: "2.0", ID: id, Error: rpcError{Code: code, Message: message}})
	if err != nil {
		return nil
	}
	return encoded
}

func (g *Gate) FromClient(line []byte) (forward, reply []byte) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, nil
	}
	var message envelope
	if err := json.Unmarshal(trimmed, &message); err != nil {
		return nil, nil
	}
	switch message.Method {
	case methodToolsList:
		if len(message.ID) > 0 {
			g.mu.Lock()
			g.pendingLists[string(message.ID)] = struct{}{}
			g.mu.Unlock()
		}
		return trimmed, nil
	case methodToolsCall:
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil || params.Name == "" {
			return nil, reject(message.ID, codeInvalidRequest, "tools/call requires a tool name")
		}
		if !g.permits(params.Name) {
			return nil, reject(message.ID, codeInvalidParams, fmt.Sprintf("tool %q is not permitted", params.Name))
		}
		if err := g.argumentsStayInside(params.Arguments); err != nil {
			return nil, reject(message.ID, codeInvalidParams, err.Error())
		}
		if err := g.argumentsFollowRules(params.Name, params.Arguments); err != nil {
			return nil, reject(message.ID, codeInvalidParams, err.Error())
		}
		if g.stopped(params.Name) {
			return nil, reject(message.ID, codeInvalidParams, stoppedMessage)
		}
		if len(g.stopping) > 0 && len(message.ID) > 0 {
			g.mu.Lock()
			g.pendingCalls[string(message.ID)] = struct{}{}
			g.mu.Unlock()
		}
		return trimmed, nil
	default:
		return trimmed, nil
	}
}

func (g *Gate) FromServer(line []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, nil
	}
	var message envelope
	if err := json.Unmarshal(trimmed, &message); err != nil {
		return nil, fmt.Errorf("server sent invalid JSON: %w", err)
	}
	if message.Method != "" || len(message.ID) == 0 {
		return trimmed, nil
	}
	g.mu.Lock()
	_, isList := g.pendingLists[string(message.ID)]
	delete(g.pendingLists, string(message.ID))
	_, isCall := g.pendingCalls[string(message.ID)]
	delete(g.pendingCalls, string(message.ID))
	if isCall && reportsTimeout(message.Result) {
		g.timedOut = true
	}
	g.mu.Unlock()
	if !isList || len(message.Result) == 0 {
		return trimmed, nil
	}
	filtered, err := g.filterToolList(message.Result)
	if err != nil {
		return nil, err
	}
	message.Result = filtered
	return json.Marshal(message)
}

func (g *Gate) filterToolList(result json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result, &fields); err != nil {
		return nil, fmt.Errorf("tools/list result is not an object: %w", err)
	}
	var tools []json.RawMessage
	if err := json.Unmarshal(fields["tools"], &tools); err != nil {
		return nil, fmt.Errorf("tools/list result has no tools array: %w", err)
	}
	kept := make([]json.RawMessage, 0, len(tools))
	for _, tool := range tools {
		var named struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(tool, &named); err != nil {
			return nil, fmt.Errorf("tools/list entry is malformed: %w", err)
		}
		if g.permits(named.Name) {
			kept = append(kept, tool)
		}
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	fields["tools"] = encoded
	return json.Marshal(fields)
}
