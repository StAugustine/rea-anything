package finding

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	maxAppNameRunes  = 60
	maxHeadlineRunes = 140
	maxLensTitle     = 60
	maxLensBody      = 400
	maxLimitations   = 4
	maxLimitDetail   = 300
)

type Lens struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

var limitationKinds = []string{"packed", "obfuscated", "encrypted", "incomplete"}

type Limitation struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func checkLimitations(limitations []Limitation) error {
	if len(limitations) > maxLimitations {
		return fmt.Errorf("limitations must have at most %d items", maxLimitations)
	}
	for i := range limitations {
		if !slices.Contains(limitationKinds, limitations[i].Kind) {
			return fmt.Errorf("limitations.kind must be one of %s", strings.Join(limitationKinds, ", "))
		}
		detail, err := checkText("limitations.detail", limitations[i].Detail, maxLimitDetail, true)
		if err != nil {
			return err
		}
		limitations[i].Detail = detail
	}
	return nil
}

type Overview struct {
	AppName     string `json:"app_name"`
	Headline    string `json:"headline"`
	Structure   Lens   `json:"structure"`
	Connections Lens   `json:"connections"`
	Permissions Lens   `json:"permissions"`
	Lessons     Lens   `json:"lessons"`

	Limitations []Limitation `json:"limitations,omitempty"`

	Story *Story `json:"story,omitempty"`
}

func checkLens(name string, lens *Lens) error {
	var err error
	if lens.Title, err = checkText(name+".title", lens.Title, maxLensTitle, true); err != nil {
		return err
	}
	lens.Body, err = checkText(name+".body", lens.Body, maxLensBody, true)
	return err
}

func ParseOverview(arguments json.RawMessage) (Overview, error) {
	if len(bytes.TrimSpace(arguments)) == 0 {
		return Overview{}, errors.New("arguments are required")
	}
	decoder := json.NewDecoder(bytes.NewReader(arguments))
	decoder.DisallowUnknownFields()
	var overview Overview
	if err := decoder.Decode(&overview); err != nil {
		return Overview{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if decoder.More() {
		return Overview{}, errors.New("invalid arguments: trailing data")
	}
	var err error
	if overview.AppName, err = checkText("app_name", overview.AppName, maxAppNameRunes, true); err != nil {
		return Overview{}, err
	}
	if overview.Headline, err = checkText("headline", overview.Headline, maxHeadlineRunes, true); err != nil {
		return Overview{}, err
	}
	lenses := []struct {
		name string
		lens *Lens
	}{
		{"structure", &overview.Structure}, {"connections", &overview.Connections},
		{"permissions", &overview.Permissions}, {"lessons", &overview.Lessons},
	}
	for _, item := range lenses {
		if err := checkLens(item.name, item.lens); err != nil {
			return Overview{}, err
		}
	}
	if err := checkLimitations(overview.Limitations); err != nil {
		return Overview{}, err
	}
	if overview.Story != nil {
		if err := checkStory(overview.Story); err != nil {
			return Overview{}, err
		}
	}
	return overview, nil
}
