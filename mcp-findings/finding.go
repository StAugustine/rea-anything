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

func lensProperty(description string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"title", "body"},
		"description":          description,
		"properties": map[string]any{
			"title": textProperty("A short heading for this view of the app.", maxLensTitle),
			"body":  textProperty("Two or three sentences a non-expert can follow.", maxLensBody),
		},
	}
}

func overviewSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"app_name", "headline", "structure", "connections", "permissions", "lessons"},
		"properties": map[string]any{
			"app_name":    textProperty("The app's display name as a user would say it.", maxAppNameRunes),
			"headline":    textProperty("One sentence that sums up the most important thing about this app.", maxHeadlineRunes),
			"structure":   lensProperty("How the app is built: frameworks, layers, where the core logic lives."),
			"connections": lensProperty("Who the app talks to: its own backend, third-party services, or nobody."),
			"permissions": lensProperty("What the app asks for and whether each request is used."),
			"lessons":     lensProperty("What is worth learning from this app, and what could be better."),
			"story":       storySchema(),
			"limitations": map[string]any{
				"type":        "array",
				"maxItems":    maxLimitations,
				"description": "Fill this in only when the analysis could not see the real program: it is packed, heavily obfuscated, encrypted, or only partly examined. Leave it out otherwise. It is shown at the top of the report.",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"kind", "detail"},
					"properties": map[string]any{
						"kind":   map[string]any{"type": "string", "enum": limitationKinds, "description": "packed: a packer or protector hides the code. obfuscated: names or control flow were scrambled. encrypted: the code or its main payload is encrypted. incomplete: a large part was not examined."},
						"detail": textProperty("One sentence: what was observed and what could therefore not be analyzed.", maxLimitDetail),
					},
				},
			},
		},
	}
}

func citesProperty() map[string]any {
	return map[string]any{
		"type":        "array",
		"minItems":    1,
		"maxItems":    maxCites,
		"items":       textProperty("The label of a finding you emitted, copied exactly.", maxLabelRunes),
		"description": "Labels of the findings this item rests on. Items whose labels match no finding are dropped. The item is shown as no more certain than the least certain finding it cites.",
	}
}

func storyItemsProperty(description string, limit int, steps bool) map[string]any {
	properties := map[string]any{
		"title": textProperty("A short plain-language title, at most a few words.", maxStoryTitle),
		"body":  textProperty("One or two plain sentences for someone who does not read code.", maxStoryBody),
		"cites": citesProperty(),
	}
	if steps {
		properties["undisclosed"] = map[string]any{"type": "boolean", "description": "True when nothing the user sees before installing or running it tells them about this step."}
	}
	return map[string]any{
		"type":        "array",
		"maxItems":    limit,
		"description": description,
		"items": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"title", "body", "cites"},
			"properties":           properties,
		},
	}
}

func storySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"headline"},
		"description":          "The plain-language version of the report for readers who do not read code. Every item must rest on findings you emitted and must not claim more than they do.",
		"properties": map[string]any{
			"headline": textProperty("One plain sentence: what the app is and the single most surprising true thing about it.", maxStoryHeadline),
			"features": storyItemsProperty("What the app lets its user do, as the user would describe it.", maxFeatures, false),
			"secrets":  storyItemsProperty("Things it does that its user is not told about. Leave empty when there are none.", maxSecrets, false),
			"steps":    storyItemsProperty("What it does on the user's machine, in the order it happens, from install to normal use.", maxSteps, true),
			"knows": map[string]any{
				"type":        "array",
				"maxItems":    maxKnows,
				"description": "What the app may learn about its user and where that information is kept or sent.",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"subject", "data", "holder", "cites"},
					"properties": map[string]any{
						"subject": textProperty("What about the user, e.g. their account.", maxStoryTerm),
						"data":    textProperty("What exactly, e.g. login credentials.", maxStoryTerm),
						"holder":  textProperty("Where it is kept or who receives it.", maxStoryTerm),
						"cites":   citesProperty(),
					},
				},
			},
		},
	}
}
