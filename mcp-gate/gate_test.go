package main

import (
	"bytes"
	"encoding/json"
	"strconv"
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

func confinedGate(t *testing.T) *Gate {
	t.Helper()
	gate := newTestGate(t)
	if err := gate.ConfinePaths("/in"); err != nil {
		t.Fatal(err)
	}
	return gate
}

func callWith(arguments string) []byte {
	return []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"inspect","arguments":` + arguments + `}}`)
}

func TestPathArgumentsMustStayInsideTheRoot(t *testing.T) {
	gate := confinedGate(t)
	allowed := []string{
		`{"path":"/in/sample.apk"}`,
		`{"path":"/in/sample.apk","class_name":"/etc/passwd","query":"../../x"}`,
		`{"path":"/in/a/b","mapping_path":"/in/mapping.txt","library_paths":["/in/lib/a.so","/in/lib/b.so"]}`,
		`{"pattern":"usage","detail":"summary"}`,
		`{"roots":["/in/app"],"source":{"kind":"file","path":"/in/evidence.json"}}`,
		`{"snapshot_path":null}`,
		`{}`,
	}
	for _, arguments := range allowed {
		if forward, reply := gate.FromClient(callWith(arguments)); forward == nil || reply != nil {
			t.Errorf("%s was refused: %s", arguments, reply)
		}
	}
	refused := []string{
		`{"path":"/etc/passwd"}`,
		`{"path":"/proc/self/environ"}`,
		`{"path":"/in"}`,
		`{"path":"/in/../etc/passwd"}`,
		`{"path":"/in//sample.apk"}`,
		`{"path":"/in/./sample.apk"}`,
		`{"path":"/input/sample.apk"}`,
		`{"path":"in/sample.apk"}`,
		`{"path":"sample.apk"}`,
		`{"path":""}`,
		`{"path":"/in/a\u0000b"}`,
		`{"path":42}`,
		`{"path":"/in/sample.apk","mapping_path":"/home/runner/.config/x"}`,
		`{"path":"/in/sample.apk","snapshot_path":"/tmp/snap"}`,
		`{"path":"/in/sample.apk","output_root":"/tmp/out"}`,
		`{"library_paths":["/in/lib/a.so","/usr/lib/libc.so"]}`,
		`{"roots":["/"]}`,
		`{"source":{"kind":"file","path":"/home/runner/x.json"}}`,
		`{"items":[{"path":"/etc/shadow"}]}`,
		`{"path":{"nested":{"path":"/etc/passwd"}}}`,
	}
	for _, arguments := range refused {
		forward, reply := gate.FromClient(callWith(arguments))
		if forward != nil || reply == nil || !strings.Contains(string(reply), "inside /in") {
			t.Errorf("%s was forwarded: %s %s", arguments, forward, reply)
		}
	}
	if forward, reply := gate.FromClient(callWith(`"not an object"`)); forward == nil || reply != nil {
		t.Errorf("non-object arguments are the server's to reject: %s", reply)
	}
	if forward, reply := gate.FromClient(callWith(`{"path":`)); forward != nil && reply == nil {
		t.Errorf("malformed call forwarded: %s", forward)
	}
}

func TestPathsAreUnconfinedOnlyWhenNoRootIsSet(t *testing.T) {
	if forward, _ := newTestGate(t).FromClient(callWith(`{"path":"/etc/passwd"}`)); forward == nil {
		t.Fatal("a gate without a path root must not inspect arguments")
	}
	for _, root := range []string{"/", "in", "/in/", "/in/../etc", ""} {
		if err := newTestGate(t).ConfinePaths(root); err == nil {
			t.Errorf("root %q accepted", root)
		}
	}
}

func TestRunRejectsABadPathRoot(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-allow", "inspect", "-path-root", "relative", "--", "cat"}, strings.NewReader(""), &stdout, &stderr); err == nil {
		t.Fatal("relative path root accepted")
	}
}

func TestSeveralRootsAreEachAllowedAndNothingElse(t *testing.T) {
	gate := newTestGate(t)
	if err := gate.ConfinePaths("/in", "/tmp/prepared"); err != nil {
		t.Fatal(err)
	}
	for _, arguments := range []string{`{"path":"/in/sample"}`, `{"path":"/tmp/prepared/sample"}`} {
		if forward, reply := gate.FromClient(callWith(arguments)); forward == nil || reply != nil {
			t.Errorf("%s was refused: %s", arguments, reply)
		}
	}
	for _, arguments := range []string{`{"path":"/tmp/sample"}`, `{"path":"/tmp/unpacked/app/tool"}`, `{"path":"/tmp/prepared"}`, `{"path":"/tmp/preparedx/sample"}`, `{"path":"/etc/passwd"}`} {
		forward, reply := gate.FromClient(callWith(arguments))
		if forward != nil || !strings.Contains(string(reply), "inside /in or /tmp/prepared") {
			t.Errorf("%s was forwarded: %s", arguments, reply)
		}
	}
	if err := newTestGate(t).ConfinePaths("/in", "relative"); err == nil {
		t.Error("a bad root among good ones was accepted")
	}
	if err := newTestGate(t).ConfinePaths(); err == nil {
		t.Error("no roots accepted")
	}
}

func ruledGate(t *testing.T) *Gate {
	t.Helper()
	gate := newTestGate(t)
	if err := gate.RequireArguments("inspect.detail=summary"); err != nil {
		t.Fatal(err)
	}
	if err := gate.CapLimits(64); err != nil {
		t.Fatal(err)
	}
	return gate
}

func searchWith(arguments string) []byte {
	return []byte(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"search","arguments":` + arguments + `}}`)
}

func TestRequiredArgumentsMustHaveExactlyTheGivenValue(t *testing.T) {
	gate := ruledGate(t)
	if forward, reply := gate.FromClient(callWith(`{"path":"/in/a","detail":"summary"}`)); forward == nil || reply != nil {
		t.Fatalf("a call that follows the rule was refused: %s", reply)
	}
	for _, arguments := range []string{`{"path":"/in/a"}`, `{"detail":"complete"}`, `{"detail":null}`, `{"detail":["summary"]}`, `{"view":{"detail":"summary"}}`, `{}`} {
		forward, reply := gate.FromClient(callWith(arguments))
		if forward != nil || reply == nil || !strings.Contains(string(reply), `\"detail\" set to \"summary\"`) {
			t.Errorf("%s was forwarded: %s %s", arguments, forward, reply)
		}
	}
	if forward, reply := gate.FromClient(callWith(`"summary"`)); forward != nil || reply == nil {
		t.Errorf("arguments that are not an object skipped the rule: %s", forward)
	}
	missing := []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"inspect"}}`)
	if forward, reply := gate.FromClient(missing); forward != nil || reply == nil {
		t.Errorf("a call without arguments skipped the rule: %s", forward)
	}
	if forward, reply := gate.FromClient(searchWith(`{"detail":"complete"}`)); forward == nil || reply != nil {
		t.Errorf("the rule leaked onto another tool: %s", reply)
	}
}

func TestPageSizesAreCappedWhereverTheLimitAppears(t *testing.T) {
	gate := ruledGate(t)
	for _, arguments := range []string{`{"limit":64}`, `{"view":{"kind":"page","offset":900000,"limit":1}}`, `{"limit":"all"}`, `{"query":"limit"}`, `{}`} {
		if forward, reply := gate.FromClient(searchWith(arguments)); forward == nil || reply != nil {
			t.Errorf("%s was refused: %s", arguments, reply)
		}
	}
	for _, arguments := range []string{`{"limit":65}`, `{"limit":1e9}`, `{"view":{"kind":"page","limit":5000}}`, `{"pages":[{"limit":1},{"limit":65}]}`} {
		forward, reply := gate.FromClient(searchWith(arguments))
		if forward != nil || reply == nil || !strings.Contains(string(reply), "at most 64") {
			t.Errorf("%s was forwarded: %s %s", arguments, forward, reply)
		}
	}
	if forward, _ := newTestGate(t).FromClient(searchWith(`{"limit":1e9}`)); forward == nil {
		t.Error("a gate without a cap must leave page sizes alone")
	}
}

func TestRulesThatCannotBeEnforcedAreRefusedAtStartup(t *testing.T) {
	for _, rule := range []string{"inspect.detail", "inspect=summary", ".detail=summary", "inspect.=summary", "inspect.detail=", "unlisted.detail=summary", ""} {
		if err := newTestGate(t).RequireArguments(rule); err == nil {
			t.Errorf("rule %q accepted", rule)
		}
	}
	for _, most := range []int{0, -1} {
		if err := newTestGate(t).CapLimits(most); err == nil {
			t.Errorf("cap %d accepted", most)
		}
	}
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-allow", "inspect", "-require", "other.detail=summary", "--", "cat"}, strings.NewReader(""), &stdout, &stderr); err == nil {
		t.Fatal("a rule for a tool outside the allowlist was accepted")
	}
	if err := run([]string{"-allow", "inspect", "-max-limit", "-5", "--", "cat"}, strings.NewReader(""), &stdout, &stderr); err == nil {
		t.Fatal("a negative cap was accepted")
	}
}

func call(id int, tool string) []byte {
	return []byte(`{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":{}}}`)
}

func answer(t *testing.T, gate *Gate, id int, isError bool, text string) {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"isError": isError, "content": []map[string]string{{"type": "text", "text": text}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gate.FromServer(encoded); err != nil {
		t.Fatal(err)
	}
}

func TestToolsStopAfterTheEngineTimesOut(t *testing.T) {
	gate, err := NewGate([]string{"overview", "classes", "headers"})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.StopAfterTimeout("overview", "classes"); err != nil {
		t.Fatal(err)
	}
	if forward, _ := gate.FromClient(call(1, "overview")); forward == nil {
		t.Fatal("the first call was not forwarded")
	}
	answer(t, gate, 1, true, `Error: {"error":{"code":"provider_timeout","category":"timeout"}}`)
	if forward, reply := gate.FromClient(call(2, "classes")); forward != nil || !strings.Contains(string(reply), "ran out of time") {
		t.Fatalf("a stopped tool went through: forward=%s reply=%s", forward, reply)
	}
	if forward, _ := gate.FromClient(call(3, "headers")); forward == nil {
		t.Fatal("a tool outside the stop list was refused")
	}
}

func TestOnlyAnErrorReportingTheTimeoutStopsTools(t *testing.T) {
	gate, err := NewGate([]string{"overview", "strings"})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.StopAfterTimeout("overview"); err != nil {
		t.Fatal(err)
	}
	gate.FromClient(call(1, "strings"))
	answer(t, gate, 1, false, `found "code":"provider_timeout" inside the sample`)
	gate.FromClient(call(2, "overview"))
	answer(t, gate, 2, true, `Error: {"error":{"code":"invalid_request"}}`)
	answer(t, gate, 9, true, `Error: {"error":{"code":"provider_timeout"}}`)
	if forward, _ := gate.FromClient(call(3, "overview")); forward == nil {
		t.Fatal("tools stopped without a timeout reported for one of our calls")
	}
}

func TestStopListMustNameAllowedTools(t *testing.T) {
	gate, err := NewGate([]string{"overview"})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.StopAfterTimeout("capture_process"); err == nil {
		t.Error("a stop list naming a tool outside the allowlist was accepted")
	}
	if err := gate.StopAfterTimeout(); err == nil {
		t.Error("an empty stop list was accepted")
	}
}
