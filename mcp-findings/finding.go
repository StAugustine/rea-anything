package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxLabelRunes    = 120
	maxSummaryRunes  = 600
	maxSourceRunes   = 300
	maxDetailRunes   = 600
	maxEvidenceItems = 8
)

var (
	categories  = []string{"identity", "permission", "component", "network", "storage", "crypto", "sensor", "third_party", "native", "behavior", "risk"}
	confidences = []string{"observed", "inferred", "speculative"}
)

type Evidence struct {
	Source string `json:"source"`
	Detail string `json:"detail,omitempty"`
}

type Finding struct {
	Category   string     `json:"category"`
	Label      string     `json:"label"`
	Summary    string     `json:"summary"`
	Evidence   []Evidence `json:"evidence"`
	Confidence string     `json:"confidence"`
}

func checkText(field, value string, limit int, required bool) (string, error) {
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%s is not valid UTF-8", field)
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" && required {
		return "", fmt.Errorf("%s is required", field)
	}
	if utf8.RuneCountInString(trimmed) > limit {
		return "", fmt.Errorf("%s exceeds %d characters", field, limit)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", fmt.Errorf("%s contains control characters", field)
		}
	}
	return trimmed, nil
}

func ParseFinding(arguments json.RawMessage) (Finding, error) {
	if len(bytes.TrimSpace(arguments)) == 0 {
		return Finding{}, errors.New("arguments are required")
	}
	decoder := json.NewDecoder(bytes.NewReader(arguments))
	decoder.DisallowUnknownFields()
	var finding Finding
	if err := decoder.Decode(&finding); err != nil {
		return Finding{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if decoder.More() {
		return Finding{}, errors.New("invalid arguments: trailing data")
	}
	if !slices.Contains(categories, finding.Category) {
		return Finding{}, fmt.Errorf("category must be one of %s", strings.Join(categories, ", "))
	}
	if !slices.Contains(confidences, finding.Confidence) {
		return Finding{}, fmt.Errorf("confidence must be one of %s", strings.Join(confidences, ", "))
	}
	var err error
	if finding.Label, err = checkText("label", finding.Label, maxLabelRunes, true); err != nil {
		return Finding{}, err
	}
	if finding.Summary, err = checkText("summary", finding.Summary, maxSummaryRunes, true); err != nil {
		return Finding{}, err
	}
	if len(finding.Evidence) == 0 || len(finding.Evidence) > maxEvidenceItems {
		return Finding{}, fmt.Errorf("evidence must have 1 to %d items", maxEvidenceItems)
	}
	for i := range finding.Evidence {
		item := &finding.Evidence[i]
		if item.Source, err = checkText("evidence.source", item.Source, maxSourceRunes, true); err != nil {
			return Finding{}, err
		}
		if item.Detail, err = checkText("evidence.detail", item.Detail, maxDetailRunes, false); err != nil {
			return Finding{}, err
		}
	}
	return finding, nil
}

func textProperty(description string, limit int) map[string]any {
	return map[string]any{"type": "string", "minLength": 1, "maxLength": limit, "description": description}
}

func inputSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"category", "label", "summary", "evidence", "confidence"},
		"properties": map[string]any{
			"category":   map[string]any{"type": "string", "enum": categories, "description": "Which part of the application map this finding belongs to."},
			"label":      textProperty("Short name of the finding, shown as the node title.", maxLabelRunes),
			"summary":    textProperty("One or two sentences stating what was found.", maxSummaryRunes),
			"confidence": map[string]any{"type": "string", "enum": confidences, "description": "observed: read directly from tool output. inferred: follows from observations. speculative: a guess."},
			"evidence": map[string]any{
				"type":        "array",
				"minItems":    1,
				"maxItems":    maxEvidenceItems,
				"description": "Where the finding comes from.",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"source"},
					"properties": map[string]any{
						"source": textProperty("Class, method, manifest entry or file the finding was read from.", maxSourceRunes),
						"detail": map[string]any{"type": "string", "maxLength": maxDetailRunes, "description": "Short quote or explanation of what the source shows."},
					},
				},
			},
		},
	}
}
