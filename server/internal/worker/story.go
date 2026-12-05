package worker

import (
	"slices"
	"strings"
	"sync"

	"rea-anything/server/internal/finding"
)

var certainty = map[string]int{"observed": 0, "inferred": 1, "speculative": 2}

type citedFinding struct {
	seq        int
	confidence string
}

type findingIndex struct {
	mu      sync.Mutex
	byLabel map[string][]citedFinding
}

func newFindingIndex() *findingIndex {
	return &findingIndex{byLabel: map[string][]citedFinding{}}
}

func labelKey(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func (x *findingIndex) add(label string, seq int, confidence string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	key := labelKey(label)
	x.byLabel[key] = append(x.byLabel[key], citedFinding{seq: seq, confidence: confidence})
}

func (x *findingIndex) resolve(cites []string) (seqs []int, confidence string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	weakest := -1
	for _, cite := range cites {
		for _, found := range x.byLabel[labelKey(cite)] {
			if slices.Contains(seqs, found.seq) {
				continue
			}
			seqs = append(seqs, found.seq)
			if rank, ok := certainty[found.confidence]; ok && rank > weakest {
				weakest, confidence = rank, found.confidence
			}
		}
	}
	if len(seqs) == 0 || weakest < 0 {
		return nil, ""
	}
	slices.Sort(seqs)
	return seqs, confidence
}

func resolveItems(items []finding.StoryItem, index *findingIndex, clean func(string) string) []finding.StoryItem {
	var kept []finding.StoryItem
	for _, item := range items {
		seqs, confidence := index.resolve(item.Cites)
		if len(seqs) == 0 {
			continue
		}
		kept = append(kept, finding.StoryItem{
			Title: clean(item.Title), Body: clean(item.Body), Undisclosed: item.Undisclosed,
			Findings: seqs, Confidence: confidence,
		})
	}
	return kept
}

func resolveStory(story *finding.Story, index *findingIndex, clean func(string) string) *finding.Story {
	if story == nil {
		return nil
	}
	resolved := &finding.Story{
		Headline: clean(story.Headline),
		Features: resolveItems(story.Features, index, clean),
		Secrets:  resolveItems(story.Secrets, index, clean),
		Steps:    resolveItems(story.Steps, index, clean),
	}
	for _, know := range story.Knows {
		seqs, confidence := index.resolve(know.Cites)
		if len(seqs) == 0 {
			continue
		}
		resolved.Knows = append(resolved.Knows, finding.StoryKnow{
			Subject: clean(know.Subject), Data: clean(know.Data), Holder: clean(know.Holder),
			Findings: seqs, Confidence: confidence,
		})
	}
	if len(resolved.Features)+len(resolved.Secrets)+len(resolved.Steps)+len(resolved.Knows) == 0 {
		return nil
	}
	return resolved
}
