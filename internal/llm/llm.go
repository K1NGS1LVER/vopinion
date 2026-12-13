package llm

import (
	"context"
	"errors"
	"time"
)

type Tier string

const (
	TierPrimary Tier = "primary"
	TierBurst   Tier = "burst"
	TierLocal   Tier = "local"
)

type Stakes string

const (
	StakesHigh Stakes = "high"
	StakesLow  Stakes = "low"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Request struct {
	Model       string
	Messages    []Message
	MaxTokens   int
	Temperature float64
	JSON        bool
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func (u Usage) Total() int {
	return u.InputTokens + u.OutputTokens
}

type RateLimitInfo struct {
	LimitRequests     int
	RemainingRequests int
	LimitTokens       int
	RemainingTokens   int
	ResetTokens       time.Duration
	RetryAfter        time.Duration
}

type Response struct {
	Text      string
	Usage     Usage
	Provider  string
	Model     string
	Latency   time.Duration
	RateLimit RateLimitInfo
}

type Client interface {
	Provider() string
	Complete(ctx context.Context, req Request) (Response, error)
}

var (
	ErrBudgetExhausted = errors.New("llm: daily budget exhausted")
	ErrRateLimited     = errors.New("llm: rate limited")
	ErrNoProvider      = errors.New("llm: no provider available")
)

type RateLimitError struct {
	Provider   string
	RetryAfter time.Duration
	Message    string
}

func (e *RateLimitError) Error() string {
	if e.Message != "" {
		return "llm: " + e.Provider + " rate limited: " + e.Message
	}
	return "llm: " + e.Provider + " rate limited"
}

func (e *RateLimitError) Is(target error) bool {
	return target == ErrRateLimited
}

type ProviderConfig struct {
	Name         string
	BaseURL      string
	APIKeys      []string
	Tier         Tier
	DefaultModel string
	RPM          int
	TPM          int
	RPD          int
	TPD          int
	JSONMode     bool
}

type Budget struct {
	DailyTokens int
	DailyCalls  int
}

func BudgetsFromConfigs(cfgs []ProviderConfig) map[string]Budget {
	out := make(map[string]Budget, len(cfgs))
	for _, c := range cfgs {
		out[c.Name] = Budget{DailyTokens: c.TPD, DailyCalls: c.RPD}
	}
	return out
}

type CallOptions struct {
	Stakes    Stakes
	EstTokens int
}
