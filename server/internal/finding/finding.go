package finding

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
	categories  = []string{"identity", "permission", "component", "network", "storage", "crypto", "sensor", "third_party", "native", "behavior", "risk", "system_api", "signature", "persistence", "install_script", "packer"}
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

func Parse(arguments json.RawMessage) (Finding, error) {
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
