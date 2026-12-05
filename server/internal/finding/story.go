package finding

import (
	"errors"
	"fmt"
)

const (
	maxStoryHeadline = 60
	maxStoryTitle    = 30
	maxStoryBody     = 160
	maxStoryTerm     = 16
	maxCites         = 4
	maxFeatures      = 6
	maxSecrets       = 3
	maxSteps         = 8
	maxKnows         = 4
)

type StoryItem struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Undisclosed bool     `json:"undisclosed,omitempty"`
	Cites       []string `json:"cites,omitempty"`
	Findings    []int    `json:"findings,omitempty"`
	Confidence  string   `json:"confidence,omitempty"`
}

type StoryKnow struct {
	Subject    string   `json:"subject"`
	Data       string   `json:"data"`
	Holder     string   `json:"holder"`
	Cites      []string `json:"cites,omitempty"`
	Findings   []int    `json:"findings,omitempty"`
	Confidence string   `json:"confidence,omitempty"`
}

type Story struct {
	Headline string      `json:"headline"`
	Features []StoryItem `json:"features,omitempty"`
	Secrets  []StoryItem `json:"secrets,omitempty"`
	Steps    []StoryItem `json:"steps,omitempty"`
	Knows    []StoryKnow `json:"knows,omitempty"`
}

func checkCites(field string, cites []string, findings []int, confidence string) ([]string, error) {
	if len(findings) > 0 || confidence != "" {
		return nil, fmt.Errorf("%s: findings and confidence are filled in by the platform", field)
	}
	if len(cites) == 0 || len(cites) > maxCites {
		return nil, fmt.Errorf("%s.cites must name 1 to %d finding labels", field, maxCites)
	}
	cleaned := make([]string, 0, len(cites))
	for _, cite := range cites {
		label, err := checkText(field+".cites", cite, maxLabelRunes, true)
		if err != nil {
			return nil, err
		}
		cleaned = append(cleaned, label)
	}
	return cleaned, nil
}

func checkStoryItems(field string, items []StoryItem, limit int, undisclosedAllowed bool) error {
	if len(items) > limit {
		return fmt.Errorf("%s must have at most %d items", field, limit)
	}
	for i := range items {
		item := &items[i]
		if item.Undisclosed && !undisclosedAllowed {
			return fmt.Errorf("%s.undisclosed is only for steps", field)
		}
		var err error
		if item.Title, err = checkText(field+".title", item.Title, maxStoryTitle, true); err != nil {
			return err
		}
		if item.Body, err = checkText(field+".body", item.Body, maxStoryBody, true); err != nil {
			return err
		}
		if item.Cites, err = checkCites(field, item.Cites, item.Findings, item.Confidence); err != nil {
			return err
		}
	}
	return nil
}

func checkKnows(knows []StoryKnow) error {
	if len(knows) > maxKnows {
		return fmt.Errorf("knows must have at most %d items", maxKnows)
	}
	for i := range knows {
		know := &knows[i]
		var err error
		if know.Subject, err = checkText("knows.subject", know.Subject, maxStoryTerm, true); err != nil {
			return err
		}
		if know.Data, err = checkText("knows.data", know.Data, maxStoryTerm, true); err != nil {
			return err
		}
		if know.Holder, err = checkText("knows.holder", know.Holder, maxStoryTerm, true); err != nil {
			return err
		}
		if know.Cites, err = checkCites("knows", know.Cites, know.Findings, know.Confidence); err != nil {
			return err
		}
	}
	return nil
}

func checkStory(story *Story) error {
	if story == nil {
		return errors.New("story is empty")
	}
	var err error
	if story.Headline, err = checkText("story.headline", story.Headline, maxStoryHeadline, true); err != nil {
		return err
	}
	if err := checkStoryItems("features", story.Features, maxFeatures, false); err != nil {
		return err
	}
	if err := checkStoryItems("secrets", story.Secrets, maxSecrets, false); err != nil {
		return err
	}
	if err := checkStoryItems("steps", story.Steps, maxSteps, true); err != nil {
		return err
	}
	return checkKnows(story.Knows)
}
