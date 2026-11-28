package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
)

const (
	methodToolsList    = "tools/list"
	methodToolsCall    = "tools/call"
	codeInvalidRequest = -32600
	codeInvalidParams  = -32602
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
	return &Gate{allowed: set, pendingLists: map[string]struct{}{}}, nil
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
			Name string `json:"name"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil || params.Name == "" {
			return nil, reject(message.ID, codeInvalidRequest, "tools/call requires a tool name")
		}
		if !g.permits(params.Name) {
			return nil, reject(message.ID, codeInvalidParams, fmt.Sprintf("tool %q is not permitted", params.Name))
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
