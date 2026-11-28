package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"
)

const (
	toolName           = "emit_finding"
	overviewTool       = "write_overview"
	maxOverviews       = 3
	serverName         = "findings"
	serverVersion      = "0.1.0"
	latestProtocol     = "2025-06-18"
	maxRequestBytes    = 1 << 20
	codeParseError     = -32700
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

var supportedProtocols = []string{"2024-11-05", "2025-03-26", latestProtocol}

type request struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type record struct {
	Seq  int       `json:"seq"`
	Time time.Time `json:"time"`
	Finding
}

type overviewRecord struct {
	Kind string    `json:"kind"`
	Time time.Time `json:"time"`
	Overview
}

type Server struct {
	sink        io.Writer
	now         func() time.Time
	maxFindings int
	count       int
	overviews   int
}

func NewServer(sink io.Writer, now func() time.Time, maxFindings int) *Server {
	return &Server{sink: sink, now: now, maxFindings: maxFindings}
}

func toolText(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]string{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (s *Server) initialize(params json.RawMessage) any {
	var requested struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	protocol := latestProtocol
	if err := json.Unmarshal(params, &requested); err == nil && slices.Contains(supportedProtocols, requested.ProtocolVersion) {
		protocol = requested.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": protocol,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]string{"name": serverName, "version": serverVersion},
	}
}

func listTools() any {
	return map[string]any{"tools": []map[string]any{{
		"name":        toolName,
		"description": "Record one finding about the analyzed application. Call it once for every distinct finding, as soon as the evidence is in hand.",
		"inputSchema": inputSchema(),
	}, {
		"name":        overviewTool,
		"description": "Write the overview of the analyzed application. Call it exactly once, after the last finding and before the final report.",
		"inputSchema": overviewSchema(),
	}}}
}

func (s *Server) writeOverview(arguments json.RawMessage) any {
	if s.overviews >= maxOverviews {
		return toolText("the overview has already been written", true)
	}
	overview, err := ParseOverview(arguments)
	if err != nil {
		return toolText("rejected: "+err.Error(), true)
	}
	encoded, err := json.Marshal(overviewRecord{Kind: "overview", Time: s.now().UTC(), Overview: overview})
	if err != nil {
		return toolText("could not encode overview", true)
	}
	if _, err := s.sink.Write(append(encoded, '\n')); err != nil {
		return toolText("could not store overview", true)
	}
	s.overviews++
	return toolText("overview recorded", false)
}

func (s *Server) callTool(params json.RawMessage) (any, *rpcError) {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: "invalid tools/call params"}
	}
	if call.Name == overviewTool {
		return s.writeOverview(call.Arguments), nil
	}
	if call.Name != toolName {
		return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown tool %q", call.Name)}
	}
	if s.count >= s.maxFindings {
		return toolText(fmt.Sprintf("finding limit of %d reached; no more findings are accepted", s.maxFindings), true), nil
	}
	finding, err := ParseFinding(call.Arguments)
	if err != nil {
		return toolText("rejected: "+err.Error(), true), nil
	}
	encoded, err := json.Marshal(record{Seq: s.count + 1, Time: s.now().UTC(), Finding: finding})
	if err != nil {
		return toolText("could not encode finding", true), nil
	}
	if _, err := s.sink.Write(append(encoded, '\n')); err != nil {
		return toolText("could not store finding", true), nil
	}
	s.count++
	return toolText(fmt.Sprintf("recorded finding %d", s.count), false), nil
}

func (s *Server) handle(line []byte) *response {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return &response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: codeParseError, Message: "invalid JSON"}}
	}
	var result any
	var rpcErr *rpcError
	switch req.Method {
	case "initialize":
		result = s.initialize(req.Params)
	case "ping":
		result = map[string]any{}
	case "tools/list":
		result = listTools()
	case "tools/call":
		result, rpcErr = s.callTool(req.Params)
	default:
		rpcErr = &rpcError{Code: codeMethodNotFound, Message: fmt.Sprintf("method %q not found", req.Method)}
	}
	if len(req.ID) == 0 {
		return nil
	}
	return &response{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rpcErr}
}

func (s *Server) Serve(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64<<10), maxRequestBytes)
	for scanner.Scan() {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		reply := s.handle(scanner.Bytes())
		if reply == nil {
			continue
		}
		encoded, err := json.Marshal(reply)
		if err != nil {
			return err
		}
		if _, err := out.Write(append(encoded, '\n')); err != nil {
			return err
		}
	}
	return scanner.Err()
}
