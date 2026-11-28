package finding

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	maxAppNameRunes  = 60
	maxHeadlineRunes = 140
	maxLensTitle     = 60
	maxLensBody      = 400
)

type Lens struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Overview struct {
	AppName     string `json:"app_name"`
	Headline    string `json:"headline"`
	Structure   Lens   `json:"structure"`
	Connections Lens   `json:"connections"`
	Permissions Lens   `json:"permissions"`
	Lessons     Lens   `json:"lessons"`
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
	return overview, nil
}
