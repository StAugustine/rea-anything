package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func newTestGate(t *testing.T) *Gate {
	t.Helper()
	gate, err := NewGate([]string{"inspect", "search"})
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func toolNames(t *testing.T, line []byte) []string {
	t.Helper()
	var message struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
			NextCursor string `json:"nextCursor"`
		} `json:"result"`
	}
	if err := json.Unmarshal(line, &message); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(message.Result.Tools))
	for _, tool := range message.Result.Tools {
		names = append(names, tool.Name)
	}
	if message.Result.NextCursor != "c1" {
		t.Errorf("nextCursor lost: %q", message.Result.NextCursor)
	}
	return names
}

func TestNewGateRejectsEmptyAllowlist(t *testing.T) {
	if _, err := NewGate(nil); err == nil {
		t.Error("empty allowlist accepted")
	}
	if _, err := NewGate([]string{"a", ""}); err == nil {
		t.Error("blank tool name accepted")
	}
}

func TestAllowedCallIsForwarded(t *testing.T) {
	line := []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"inspect","arguments":{}}}`)
	forward, reply := newTestGate(t).FromClient(line)
	if !bytes.Equal(forward, line) || reply != nil {
		t.Fatalf("forward=%s reply=%s", forward, reply)
	}
}

func TestDeniedCallIsAnsweredLocally(t *testing.T) {
	line := []byte(`{"jsonrpc":"2.0","id":"x-1","method":"tools/call","params":{"name":"capture_process_scenario"}}`)
	forward, reply := newTestGate(t).FromClient(line)
	if forward != nil {
		t.Fatalf("denied call forwarded: %s", forward)
	}
	var decoded errorReply
	if err := json.Unmarshal(reply, &decoded); err != nil {
		t.Fatal(err)
	}
	if string(decoded.ID) != `"x-1"` || decoded.Error.Code != codeInvalidParams {
		t.Fatalf("unexpected reply %s", reply)
	}
}

func TestMalformedCallsAreNotForwarded(t *testing.T) {
	cases := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":""}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":5}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[]}`,
		`[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"capture_process_scenario"}}]`,
		`not json`,
	}
	for _, line := range cases {
		if forward, _ := newTestGate(t).FromClient([]byte(line)); forward != nil {
			t.Errorf("forwarded %s", line)
		}
	}
}

func TestDeniedNotificationIsDroppedSilently(t *testing.T) {
	forward, reply := newTestGate(t).FromClient([]byte(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"other"}}`))
	if forward != nil || reply != nil {
		t.Fatalf("forward=%s reply=%s", forward, reply)
	}
}

func TestOtherMethodsPassThrough(t *testing.T) {
	line := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	forward, reply := newTestGate(t).FromClient(line)
	if !bytes.Equal(forward, line) || reply != nil {
		t.Fatalf("forward=%s reply=%s", forward, reply)
	}
}

func TestToolListIsFiltered(t *testing.T) {
	gate := newTestGate(t)
	if forward, _ := gate.FromClient([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)); forward == nil {
		t.Fatal("tools/list not forwarded")
	}
	response := `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"inspect","inputSchema":{}},{"name":"capture_process_scenario"},{"name":"search"}],"nextCursor":"c1"}}`
	filtered, err := gate.FromServer([]byte(response))
	if err != nil {
		t.Fatal(err)
	}
	names := toolNames(t, filtered)
	if strings.Join(names, ",") != "inspect,search" {
		t.Fatalf("got %v", names)
	}
	if !bytes.Contains(filtered, []byte(`"inputSchema"`)) {
		t.Error("tool schema lost")
	}
}

func TestOnlyListResponsesAreRewritten(t *testing.T) {
	gate := newTestGate(t)
	response := []byte(`{"jsonrpc":"2.0","id":9,"result":{"tools":[{"name":"capture_process_scenario"}]}}`)
	passed, err := gate.FromServer(response)
	if err != nil || !bytes.Equal(passed, response) {
		t.Fatalf("unrelated response changed: %s %v", passed, err)
	}
	notification := []byte(`{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`)
	passed, err = gate.FromServer(notification)
	if err != nil || !bytes.Equal(passed, notification) {
		t.Fatalf("notification changed: %s %v", passed, err)
	}
}

func TestMalformedListResponseFailsClosed(t *testing.T) {
	cases := []string{
		`{"jsonrpc":"2.0","id":2,"result":{"tools":"all"}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"tools":[5]}}`,
		`{"jsonrpc":"2.0","id":2,"result":[]}`,
	}
	for _, response := range cases {
		gate := newTestGate(t)
		gate.FromClient([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
		if line, err := gate.FromServer([]byte(response)); err == nil {
			t.Errorf("accepted %s as %s", response, line)
		}
	}
	if _, err := newTestGate(t).FromServer([]byte(`garbage`)); err == nil {
		t.Error("invalid server JSON accepted")
	}
}

func TestRunProxiesThroughChildProcess(t *testing.T) {
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"inspect"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"blocked"}}`,
	}, "\n") + "\n"
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-allow", "inspect", "--", "cat"}, strings.NewReader(input), &stdout, &stderr); err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, `"name":"inspect"`) {
		t.Errorf("allowed call did not reach the server: %s", output)
	}
	if strings.Contains(output, `"name":"blocked"`) {
		t.Errorf("blocked call reached the server: %s", output)
	}
	if !strings.Contains(output, `is not permitted`) {
		t.Errorf("no rejection for blocked call: %s", output)
	}
}

func TestRunRequiresAllowlistAndCommand(t *testing.T) {
	var sink bytes.Buffer
	if err := run([]string{"--", "cat"}, strings.NewReader(""), &sink, &sink); err == nil {
		t.Error("missing allowlist accepted")
	}
	if err := run([]string{"-allow", "a"}, strings.NewReader(""), &sink, &sink); err == nil {
		t.Error("missing command accepted")
	}
}
