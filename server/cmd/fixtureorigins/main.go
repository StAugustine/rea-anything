package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"rea-anything/server/internal/origin"
)

const assumedRetention = 6 * time.Hour

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fixtureorigins DIR (rewrites every job JSON in DIR so each evidence entry carries its origin and each owner view says when the file expires)")
	}
	paths, err := filepath.Glob(filepath.Join(args[0], "*.json"))
	if err != nil {
		return err
	}
	sort.Strings(paths)
	for _, path := range paths {
		changed, err := rewrite(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if changed {
			fmt.Println("updated", filepath.Base(path))
		}
	}
	return nil
}

func fillExpiry(job map[string]any) {
	upload, _ := job["upload"].(map[string]any)
	created, _ := job["created_at"].(string)
	if mine, _ := job["mine"].(bool); !mine || upload == nil {
		return
	}
	if _, present := upload["expires_at"]; present {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return
	}
	upload["expires_at"] = at.Add(assumedRetention).UTC().Format(time.RFC3339Nano)
}

func rewrite(path string) (bool, error) {
	before, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	decoder := json.NewDecoder(bytes.NewReader(before))
	decoder.UseNumber()
	var job map[string]any
	if err := decoder.Decode(&job); err != nil {
		return false, err
	}
	fillExpiry(job)
	findings, _ := job["findings"].([]any)
	for _, finding := range findings {
		fields, _ := finding.(map[string]any)
		evidence, _ := fields["evidence"].([]any)
		for _, item := range evidence {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			source, _ := entry["source"].(string)
			place := origin.Normalize(source)
			entry["origin"] = map[string]any{"kind": place.Kind, "key": place.Key}
		}
	}
	var after bytes.Buffer
	encoder := json.NewEncoder(&after)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(job); err != nil {
		return false, err
	}
	if bytes.Equal(before, after.Bytes()) {
		return false, nil
	}
	return true, os.WriteFile(path, after.Bytes(), 0o644)
}
