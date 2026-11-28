package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const validArguments = `{"category":"permission","label":"WAKE_LOCK","summary":"Keeps the screen on while measuring.","confidence":"observed","evidence":[{"source":"AndroidManifest.xml","detail":"uses-permission WAKE_LOCK"}]}`

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func fixedNow() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) }

func exchange(t *testing.T, server *Server, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := server.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var reply map[string]any
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatalf("bad reply %q: %v", line, err)
		}
		replies = append(replies, reply)
	}
	return replies
}

func callLine(id int, arguments string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"emit_finding","arguments":%s}}`, id, arguments)
}

func isToolError(t *testing.T, reply map[string]any) bool {
	t.Helper()
	result, ok := reply["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", reply)
	}
	flagged, _ := result["isError"].(bool)
	return flagged
}

func TestHandshakeAndToolList(t *testing.T) {
	replies := exchange(t, NewServer(&bytes.Buffer{}, fixedNow, 10),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/list"}`,
	)
	if len(replies) != 4 {
		t.Fatalf("want 4 replies, got %d: %v", len(replies), replies)
	}
	if got := replies[0]["result"].(map[string]any)["protocolVersion"]; got != "2025-03-26" {
		t.Errorf("protocol %v", got)
	}
	tools := replies[1]["result"].(map[string]any)["tools"].([]any)
	tool := tools[0].(map[string]any)
	if len(tools) != 2 || tool["name"] != "emit_finding" || tool["inputSchema"] == nil || tools[1].(map[string]any)["name"] != "write_overview" {
		t.Errorf("tools %v", tools)
	}
	if replies[3]["error"] == nil {
		t.Errorf("unknown method accepted: %v", replies[3])
	}
}

func TestUnknownProtocolFallsBackToLatest(t *testing.T) {
	replies := exchange(t, NewServer(&bytes.Buffer{}, fixedNow, 10), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if got := replies[0]["result"].(map[string]any)["protocolVersion"]; got != latestProtocol {
		t.Errorf("protocol %v", got)
	}
}

func TestValidFindingIsWrittenAsJSONL(t *testing.T) {
	var sink bytes.Buffer
	replies := exchange(t, NewServer(&sink, fixedNow, 10), callLine(1, validArguments), callLine(2, validArguments))
	if isToolError(t, replies[0]) || isToolError(t, replies[1]) {
		t.Fatalf("valid finding rejected: %v", replies)
	}
	lines := strings.Split(strings.TrimSpace(sink.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %q", sink.String())
	}
	var stored record
	if err := json.Unmarshal([]byte(lines[1]), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Seq != 2 || stored.Category != "permission" || stored.Label != "WAKE_LOCK" || stored.Confidence != "observed" ||
		len(stored.Evidence) != 1 || stored.Evidence[0].Source != "AndroidManifest.xml" || !stored.Time.Equal(fixedNow()) {
		t.Fatalf("stored %+v", stored)
	}
}

func TestInvalidFindingsAreRejectedAndNotStored(t *testing.T) {
	long := strings.Repeat("x", maxSummaryRunes+1)
	manyEvidence := strings.Repeat(`{"source":"a"},`, maxEvidenceItems) + `{"source":"a"}`
	cases := map[string]string{
		"unknown category":   strings.Replace(validArguments, `"permission"`, `"exploit"`, 1),
		"unknown confidence": strings.Replace(validArguments, `"observed"`, `"certain"`, 1),
		"blank label":        strings.Replace(validArguments, `"WAKE_LOCK"`, `"   "`, 1),
		"long summary":       strings.Replace(validArguments, "Keeps the screen on while measuring.", long, 1),
		"no evidence":        strings.Replace(validArguments, `[{"source":"AndroidManifest.xml","detail":"uses-permission WAKE_LOCK"}]`, `[]`, 1),
		"too much evidence":  strings.Replace(validArguments, `[{"source":"AndroidManifest.xml","detail":"uses-permission WAKE_LOCK"}]`, `[`+manyEvidence+`]`, 1),
		"blank source":       strings.Replace(validArguments, `"AndroidManifest.xml"`, `""`, 1),
		"control characters": strings.Replace(validArguments, `"WAKE_LOCK"`, `"WAKE\u0000LOCK"`, 1),
		"unknown field":      strings.Replace(validArguments, `{"category"`, `{"command":"rm -rf /","category"`, 1),
		"wrong type":         strings.Replace(validArguments, `"WAKE_LOCK"`, `5`, 1),
		"not an object":      `"text"`,
		"null":               `null`,
	}
	for name, arguments := range cases {
		var sink bytes.Buffer
		replies := exchange(t, NewServer(&sink, fixedNow, 10), callLine(1, arguments))
		if !isToolError(t, replies[0]) {
			t.Errorf("%s: accepted", name)
		}
		if sink.Len() != 0 {
			t.Errorf("%s: stored %q", name, sink.String())
		}
	}
}

func TestMissingArgumentsAndUnknownTool(t *testing.T) {
	var sink bytes.Buffer
	replies := exchange(t, NewServer(&sink, fixedNow, 10),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"emit_finding"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"run_shell","arguments":{}}}`,
		`not json`,
	)
	if !isToolError(t, replies[0]) {
		t.Errorf("missing arguments accepted")
	}
	if replies[1]["error"] == nil || replies[2]["error"] == nil {
		t.Errorf("unknown tool or bad JSON accepted: %v", replies)
	}
	if sink.Len() != 0 {
		t.Errorf("stored %q", sink.String())
	}
}

func TestFindingLimit(t *testing.T) {
	var sink bytes.Buffer
	replies := exchange(t, NewServer(&sink, fixedNow, 2), callLine(1, validArguments), callLine(2, validArguments), callLine(3, validArguments))
	if isToolError(t, replies[1]) || !isToolError(t, replies[2]) {
		t.Fatalf("limit not enforced: %v", replies)
	}
	if strings.Count(sink.String(), "\n") != 2 {
		t.Fatalf("stored %q", sink.String())
	}
}

func TestStorageFailureIsReported(t *testing.T) {
	replies := exchange(t, NewServer(failingWriter{}, fixedNow, 10), callLine(1, validArguments))
	if !isToolError(t, replies[0]) {
		t.Fatal("storage failure reported as success")
	}
}

func TestRunWritesToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "findings.jsonl")
	var out bytes.Buffer
	if err := run([]string{"-out", path}, strings.NewReader(callLine(1, validArguments)+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte(`"label":"WAKE_LOCK"`)) {
		t.Fatalf("file %q %v", data, err)
	}
	if err := run(nil, strings.NewReader(""), &out); err == nil {
		t.Error("missing -out accepted")
	}
}

const validOverview = `{"app_name":"Level","headline":"An offline bubble level that reads only the accelerometer.","structure":{"title":"One activity, one sensor loop","body":"A launcher activity drives a custom surface view."},"connections":{"title":"Talks to nobody","body":"No INTERNET permission is declared."},"permissions":{"title":"One permission","body":"WAKE_LOCK keeps the screen on."},"lessons":{"title":"Small and focused","body":"It does one thing without any SDKs."}}`

func overviewCall(id int, arguments string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"write_overview","arguments":%s}}`, id, arguments)
}

func TestOverviewIsValidatedAndStored(t *testing.T) {
	var sink bytes.Buffer
	replies := exchange(t, NewServer(&sink, fixedNow, 10), overviewCall(1, validOverview))
	if isToolError(t, replies[0]) {
		t.Fatalf("valid overview rejected: %v", replies[0])
	}
	var stored overviewRecord
	if err := json.Unmarshal(bytes.TrimSpace(sink.Bytes()), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Kind != "overview" || stored.AppName != "Level" || stored.Connections.Title != "Talks to nobody" {
		t.Fatalf("%+v", stored)
	}
}

func TestInvalidOverviewsAreRejected(t *testing.T) {
	cases := map[string]string{
		"missing lens":   strings.Replace(validOverview, `,"lessons":{"title":"Small and focused","body":"It does one thing without any SDKs."}`, ``, 1),
		"blank headline": strings.Replace(validOverview, "An offline bubble level that reads only the accelerometer.", " ", 1),
		"long body":      strings.Replace(validOverview, "No INTERNET permission is declared.", strings.Repeat("x", maxLensBody+1), 1),
		"unknown field":  strings.Replace(validOverview, `{"app_name"`, `{"score":10,"app_name"`, 1),
		"unknown lens":   strings.Replace(validOverview, `"title":"Talks to nobody"`, `"title":"Talks to nobody","url":"http://x"`, 1),
		"null":           `null`,
	}
	for name, arguments := range cases {
		var sink bytes.Buffer
		replies := exchange(t, NewServer(&sink, fixedNow, 10), overviewCall(1, arguments))
		if !isToolError(t, replies[0]) || sink.Len() != 0 {
			t.Errorf("%s: accepted, stored %q", name, sink.String())
		}
	}
}

func TestOverviewRewritesAreCapped(t *testing.T) {
	var sink bytes.Buffer
	calls := make([]string, 0, maxOverviews+1)
	for i := range maxOverviews + 1 {
		calls = append(calls, overviewCall(i+1, validOverview))
	}
	replies := exchange(t, NewServer(&sink, fixedNow, 10), calls...)
	if isToolError(t, replies[maxOverviews-1]) || !isToolError(t, replies[maxOverviews]) {
		t.Fatalf("cap not enforced: %v", replies)
	}
}
