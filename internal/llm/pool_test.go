package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
)

const okBody = `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`

func chatServer(t *testing.T, fn func(call int32, w http.ResponseWriter)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		fn(n, w)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func okServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	return chatServer(t, func(_ int32, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, okBody)
	})
}

func testRequest() Request {
	return Request{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 32,
	}
}

func TestPoolFallsBackOn429(t *testing.T) {
	primary, primaryCalls := chatServer(t, func(_ int32, w http.ResponseWriter) {
		w.Header().Set("retry-after", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"message":"slow down"}}`)
	})
	burst, burstCalls := okServer(t)

	ledger := newFakeLedger()
	gov := NewGovernor(ledger, map[string]Budget{"primary": {}, "burst": {}}, nil)
	p := NewPool([]ProviderConfig{
		{Name: "primary", BaseURL: primary.URL, Tier: TierPrimary, DefaultModel: "m"},
		{Name: "burst", BaseURL: burst.URL, Tier: TierBurst, DefaultModel: "m"},
	}, gov, nil, DefaultOptions())

	resp, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh, EstTokens: 100})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if resp.Provider != "burst" {
		t.Fatalf("provider = %q, want burst", resp.Provider)
	}
	if primaryCalls.Load() != 1 || burstCalls.Load() != 1 {
		t.Fatalf("calls primary=%d burst=%d, want 1/1", primaryCalls.Load(), burstCalls.Load())
	}
	if got := gov.Usage("burst"); got.Calls != 1 || got.InputTokens != 10 || got.OutputTokens != 5 {
		t.Fatalf("burst usage = %+v", got)
	}
	if got := gov.Usage("primary"); got.LimitHits != 1 || got.Calls != 0 {
		t.Fatalf("primary usage = %+v, want one limit hit and no calls", got)
	}
}

func TestPoolTierPreferenceByStakes(t *testing.T) {
	local, localCalls := okServer(t)
	cloud, cloudCalls := okServer(t)

	p := NewPool([]ProviderConfig{
		{Name: "cloud", BaseURL: cloud.URL, Tier: TierPrimary, DefaultModel: "m"},
		{Name: "local", BaseURL: local.URL, Tier: TierLocal, DefaultModel: "m"},
	}, nil, nil, DefaultOptions())

	low, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesLow})
	if err != nil {
		t.Fatalf("low stakes: %v", err)
	}
	if low.Provider != "local" {
		t.Fatalf("low stakes provider = %q, want local", low.Provider)
	}

	high, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh})
	if err != nil {
		t.Fatalf("high stakes: %v", err)
	}
	if high.Provider != "cloud" {
		t.Fatalf("high stakes provider = %q, want cloud", high.Provider)
	}
	if localCalls.Load() != 1 || cloudCalls.Load() != 1 {
		t.Fatalf("calls local=%d cloud=%d", localCalls.Load(), cloudCalls.Load())
	}
}

func TestPoolSkipsProviderWithoutBudget(t *testing.T) {
	cloud, cloudCalls := okServer(t)
	local, localCalls := okServer(t)

	gov := NewGovernor(nil, map[string]Budget{
		"cloud": {DailyTokens: 100},
		"local": {},
	}, nil)
	_ = gov.Record("cloud", "m", Usage{InputTokens: 90, OutputTokens: 10}, false)

	p := NewPool([]ProviderConfig{
		{Name: "cloud", BaseURL: cloud.URL, Tier: TierPrimary, DefaultModel: "m"},
		{Name: "local", BaseURL: local.URL, Tier: TierLocal, DefaultModel: "m"},
	}, gov, nil, DefaultOptions())

	resp, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh, EstTokens: 50})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if resp.Provider != "local" {
		t.Fatalf("provider = %q, want local after cloud budget exhausted", resp.Provider)
	}
	if cloudCalls.Load() != 0 {
		t.Fatalf("cloud should not be called, got %d calls", cloudCalls.Load())
	}
	if localCalls.Load() != 1 {
		t.Fatalf("local calls = %d", localCalls.Load())
	}
}

func TestPoolReturnsBudgetErrorWhenNoAlternative(t *testing.T) {
	cloud, cloudCalls := okServer(t)
	gov := NewGovernor(nil, map[string]Budget{"cloud": {DailyTokens: 10}}, nil)
	_ = gov.Record("cloud", "m", Usage{InputTokens: 10}, false)

	p := NewPool([]ProviderConfig{
		{Name: "cloud", BaseURL: cloud.URL, Tier: TierPrimary, DefaultModel: "m"},
	}, gov, nil, DefaultOptions())

	_, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh, EstTokens: 5})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("err = %v, want ErrBudgetExhausted", err)
	}
	if cloudCalls.Load() != 0 {
		t.Fatalf("cloud calls = %d, want 0", cloudCalls.Load())
	}
}

func TestPoolRotatesKeysWithinProvider(t *testing.T) {
	srv, calls := chatServer(t, func(call int32, w http.ResponseWriter) {
		if call == 1 {
			w.Header().Set("retry-after", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, okBody)
	})

	p := NewPool([]ProviderConfig{{
		Name:         "groq",
		BaseURL:      srv.URL,
		Tier:         TierPrimary,
		DefaultModel: "m",
		APIKeys:      []string{"key-1", "key-2"},
	}}, nil, nil, DefaultOptions())

	resp, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if resp.Provider != "groq" {
		t.Fatalf("provider = %q", resp.Provider)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (first key 429, second key ok)", calls.Load())
	}
}

func TestPoolRespectsLocalRequestLimit(t *testing.T) {
	srv, calls := okServer(t)
	p := NewPool([]ProviderConfig{{
		Name:         "groq",
		BaseURL:      srv.URL,
		Tier:         TierPrimary,
		DefaultModel: "m",
		RPM:          1,
	}}, nil, nil, DefaultOptions())

	if _, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh}); err != nil {
		t.Fatalf("first call: %v", err)
	}
	_, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited from local window", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestBreakerOpensAndStopsCalls(t *testing.T) {
	srv, calls := chatServer(t, func(_ int32, w http.ResponseWriter) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "boom")
	})
	p := NewPool([]ProviderConfig{{
		Name: "flaky", BaseURL: srv.URL, Tier: TierPrimary, DefaultModel: "m",
	}}, nil, nil, Options{
		MaxAttempts:      1,
		BreakerThreshold: 2,
		BreakerTimeout:   time.Minute,
		BreakerInterval:  time.Minute,
	})

	for i := 0; i < 2; i++ {
		if _, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh}); err == nil {
			t.Fatalf("call %d: expected failure", i)
		}
	}
	if got := p.BreakerStates()["flaky#0"]; got != gobreaker.StateOpen {
		t.Fatalf("breaker state = %v, want open", got)
	}

	before := calls.Load()
	if _, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh}); err == nil {
		t.Fatal("expected failure while breaker open")
	}
	if calls.Load() != before {
		t.Fatalf("open breaker still hit the provider: %d -> %d", before, calls.Load())
	}
}

func TestPoolWithoutProviders(t *testing.T) {
	p := NewPool(nil, nil, nil, DefaultOptions())
	_, err := p.Complete(context.Background(), testRequest(), CallOptions{Stakes: StakesHigh})
	if !errors.Is(err, ErrNoProvider) {
		t.Fatalf("err = %v, want ErrNoProvider", err)
	}
}

func TestPoolPropagatesContextCancellation(t *testing.T) {
	srv, _ := okServer(t)
	p := NewPool([]ProviderConfig{{
		Name: "groq", BaseURL: srv.URL, Tier: TierPrimary, DefaultModel: "m",
	}}, nil, nil, DefaultOptions())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Complete(ctx, testRequest(), CallOptions{Stakes: StakesHigh}); err == nil {
		t.Fatal("expected context error")
	}
}
