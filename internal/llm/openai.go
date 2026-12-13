package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type openAIClient struct {
	cfg    ProviderConfig
	apiKey string
	http   *http.Client
	keyIdx atomic.Uint32
}

func newOpenAIClient(cfg ProviderConfig, apiKey string, hc *http.Client) *openAIClient {
	if hc == nil {
		hc = &http.Client{Timeout: 120 * time.Second}
	}
	return &openAIClient{cfg: cfg, apiKey: apiKey, http: hc}
}

func (c *openAIClient) Provider() string { return c.cfg.Name }

type openAIRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	Temperature    float64         `json:"temperature,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type openAIResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (c *openAIClient) Complete(ctx context.Context, req Request) (Response, error) {
	model := req.Model
	if model == "" {
		model = c.cfg.DefaultModel
	}
	if model == "" {
		return Response{}, fmt.Errorf("llm: %s: no model specified", c.cfg.Name)
	}

	body := openAIRequest{
		Model:       model,
		Messages:    req.Messages,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	}
	if req.JSON && c.cfg.JSONMode {
		body.ResponseFormat = &responseFormat{Type: "json_object"}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return Response{}, fmt.Errorf("llm: marshal request: %w", err)
	}

	endpoint := strings.TrimSuffix(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Response{}, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	start := time.Now()
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("llm: %s: request failed: %w", c.cfg.Name, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Response{}, fmt.Errorf("llm: %s: read body: %w", c.cfg.Name, err)
	}
	latency := time.Since(start)
	info := parseRateLimitHeaders(resp.Header)

	var parsed openAIResponse
	_ = json.Unmarshal(raw, &parsed)
	errMessage := strings.TrimSpace(string(raw))
	if parsed.Error != nil && parsed.Error.Message != "" {
		errMessage = parsed.Error.Message
	}

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return Response{}, &RateLimitError{
			Provider:   c.cfg.Name,
			RetryAfter: info.RetryAfter,
			Message:    truncate(errMessage, 200),
		}
	case resp.StatusCode >= 400:
		return Response{}, fmt.Errorf("llm: %s: status %d: %s",
			c.cfg.Name, resp.StatusCode, truncate(errMessage, 300))
	case len(parsed.Choices) == 0:
		return Response{}, fmt.Errorf("llm: %s: empty response: %s", c.cfg.Name, truncate(errMessage, 300))
	}

	return Response{
		Text:      parsed.Choices[0].Message.Content,
		Usage:     Usage{InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens},
		Provider:  c.cfg.Name,
		Model:     model,
		Latency:   latency,
		RateLimit: info,
	}, nil
}

func parseRateLimitHeaders(h http.Header) RateLimitInfo {
	info := RateLimitInfo{
		LimitRequests:     atoiHeader(h, "x-ratelimit-limit-requests"),
		RemainingRequests: atoiHeader(h, "x-ratelimit-remaining-requests"),
		LimitTokens:       atoiHeader(h, "x-ratelimit-limit-tokens"),
		RemainingTokens:   atoiHeader(h, "x-ratelimit-remaining-tokens"),
		ResetTokens:       durHeader(h, "x-ratelimit-reset-tokens"),
	}
	if v := h.Get("retry-after"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			info.RetryAfter = time.Duration(n) * time.Second
		}
	}
	if info.RetryAfter == 0 {
		info.RetryAfter = info.ResetTokens
	}
	return info
}

func atoiHeader(h http.Header, name string) int {
	v := strings.TrimSpace(h.Get(name))
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

func durHeader(h http.Header, name string) time.Duration {
	v := strings.TrimSpace(h.Get(name))
	if v == "" {
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0
	}
	return d
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
