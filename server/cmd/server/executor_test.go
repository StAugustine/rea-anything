package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestExecutorNeedsItsConnectionSettings(t *testing.T) {
	if _, err := parseExecutorFlags([]string{"-name", "mac"}, io.Discard); err == nil {
		t.Fatal("accepted an executor with nowhere to connect")
	}
	o, err := parseExecutorFlags([]string{"-name", "mac", "-connect", "http://100.97.183.100:8470", "-token-file", "t", "-network", "n", "-host-samples", "/h"}, io.Discard)
	if err != nil || o.lanes != 1 || o.runLimit != 0.50 {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestClearSamplesEmptiesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := clearSamples(dir); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("%v %v", entries, err)
	}
}

func TestRemoteLanesNeedTheGateway(t *testing.T) {
	if _, err := parseWorkerFlags([]string{"-remote-lanes", "1"}, io.Discard); err == nil {
		t.Fatal("remote lanes without a gateway were accepted")
	}
}
