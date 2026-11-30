package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/cost"
)

func TestExecutorNeedsItsConnectionSettings(t *testing.T) {
	if _, err := parseExecutorFlags([]string{"-name", "mac"}, io.Discard); err == nil {
		t.Fatal("accepted an executor with nowhere to connect")
	}
	o, err := parseExecutorFlags([]string{"-name", "mac", "-connect", "http://100.97.183.100:8470", "-network", "n", "-host-samples", "/h"}, io.Discard)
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

var (
	portList  = regexp.MustCompile(`ports:\s*\[([^\]]*)\]`)
	portEntry = regexp.MustCompile(`"([^"]+)"`)
)

var publicOnPurpose = map[string]bool{"80:80": true, "443:443": true, "443:443/udp": true}

func TestEveryPublishedPortNamesItsAddress(t *testing.T) {
	for _, file := range []string{"../../../compose.yaml", "../../../deploy/compose.prod.yaml", "../../../deploy/compose.executor.yaml"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range portList.FindAllStringSubmatch(string(data), -1) {
			for _, entry := range portEntry.FindAllStringSubmatch(list[1], -1) {
				published := entry[1]
				if publicOnPurpose[published] {
					continue
				}
				if strings.Count(strings.ReplaceAll(published, "::", ""), ":") < 2 {
					t.Errorf("%s publishes %q on every address; Docker ports skip the firewall", file, published)
				}
			}
		}
	}
}

func TestRatesAreFetchedOnceWhileFresh(t *testing.T) {
	calls := 0
	clock := time.Unix(0, 0)
	rates := cachedRates(func(context.Context) (cost.Rates, error) {
		calls++
		return cost.Rates{Model: "m"}, nil
	}, time.Minute, func() time.Time { return clock })
	for range 3 {
		if _, err := rates(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	clock = clock.Add(2 * time.Minute)
	if _, err := rates(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("fetched %d times", calls)
	}
}
