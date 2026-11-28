package cost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	tokensPerPricingUnit = 1_000_000
	pricingUnit          = "perMTokens"
	pricingCurrency      = "USD"
	maxCatalogBytes      = 16 << 20
)

var ErrModelNotPriced = errors.New("model has no usable pricing")

type Rates struct {
	Model                string
	PromptUSDPerMTok     float64
	CacheReadUSDPerMTok  float64
	CompletionUSDPerMTok float64
}

type Usage struct {
	PromptTokens       int64
	CachedPromptTokens int64
	CompletionTokens   int64
}

type priceTier struct {
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"`
	Currency string  `json:"currency"`
}

type catalog struct {
	Data []struct {
		ID       string                 `json:"id"`
		Pricings map[string][]priceTier `json:"pricings"`
	} `json:"data"`
}

func (u Usage) validate() error {
	if u.PromptTokens < 0 || u.CachedPromptTokens < 0 || u.CompletionTokens < 0 {
		return fmt.Errorf("negative token count in usage %+v", u)
	}
	if u.CachedPromptTokens > u.PromptTokens {
		return fmt.Errorf("cached prompt tokens %d exceed prompt tokens %d", u.CachedPromptTokens, u.PromptTokens)
	}
	return nil
}

func (r Rates) Cost(u Usage) (float64, error) {
	if err := u.validate(); err != nil {
		return 0, err
	}
	uncached := float64(u.PromptTokens - u.CachedPromptTokens)
	total := uncached*r.PromptUSDPerMTok +
		float64(u.CachedPromptTokens)*r.CacheReadUSDPerMTok +
		float64(u.CompletionTokens)*r.CompletionUSDPerMTok
	return total / tokensPerPricingUnit, nil
}

func FetchRates(ctx context.Context, client *http.Client, modelsURL, model string) (Rates, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, http.NoBody)
	if err != nil {
		return Rates{}, fmt.Errorf("build pricing request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Rates{}, fmt.Errorf("fetch pricing: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes+1))
	if closeErr := resp.Body.Close(); closeErr != nil {
		return Rates{}, fmt.Errorf("close pricing response: %w", closeErr)
	}
	if readErr != nil {
		return Rates{}, fmt.Errorf("read pricing: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return Rates{}, fmt.Errorf("fetch pricing: unexpected status %d", resp.StatusCode)
	}
	if len(body) > maxCatalogBytes {
		return Rates{}, fmt.Errorf("pricing catalog exceeds %d bytes", maxCatalogBytes)
	}
	return ParseRates(body, model)
}

func ParseRates(body []byte, model string) (Rates, error) {
	var parsed catalog
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Rates{}, fmt.Errorf("decode pricing catalog: %w", err)
	}
	for _, entry := range parsed.Data {
		if entry.ID != model {
			continue
		}
		prompt, err := highestTier(entry.Pricings["prompt"])
		if err != nil {
			return Rates{}, fmt.Errorf("%w: %s prompt: %w", ErrModelNotPriced, model, err)
		}
		completion, err := highestTier(entry.Pricings["completion"])
		if err != nil {
			return Rates{}, fmt.Errorf("%w: %s completion: %w", ErrModelNotPriced, model, err)
		}
		cacheRead := prompt
		if tiers, ok := entry.Pricings["input_cache_read"]; ok {
			cacheRead, err = highestTier(tiers)
			if err != nil {
				return Rates{}, fmt.Errorf("%w: %s input_cache_read: %w", ErrModelNotPriced, model, err)
			}
		}
		return Rates{
			Model:                model,
			PromptUSDPerMTok:     prompt,
			CacheReadUSDPerMTok:  cacheRead,
			CompletionUSDPerMTok: completion,
		}, nil
	}
	return Rates{}, fmt.Errorf("%w: %s not in catalog", ErrModelNotPriced, model)
}

func highestTier(tiers []priceTier) (float64, error) {
	if len(tiers) == 0 {
		return 0, errors.New("no price tiers")
	}
	highest := 0.0
	for _, tier := range tiers {
		if tier.Unit != pricingUnit || tier.Currency != pricingCurrency {
			return 0, fmt.Errorf("unsupported price unit %q %q", tier.Unit, tier.Currency)
		}
		if tier.Value <= 0 {
			return 0, fmt.Errorf("non-positive price %v", tier.Value)
		}
		highest = max(highest, tier.Value)
	}
	return highest, nil
}

func FetchRatesPatiently(ctx context.Context, client *http.Client, modelsURL, model string, attempts int, pause time.Duration) (Rates, error) {
	var failures []error
	for attempt := 0; attempt < attempts; attempt++ {
		rates, err := FetchRates(ctx, client, modelsURL, model)
		if err == nil {
			return rates, nil
		}
		failures = append(failures, err)
		if errors.Is(err, ErrModelNotPriced) {
			break
		}
		select {
		case <-ctx.Done():
			return Rates{}, errors.Join(append(failures, ctx.Err())...)
		case <-time.After(pause):
		}
	}
	return Rates{}, errors.Join(failures...)
}
