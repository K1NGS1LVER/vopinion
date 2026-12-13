package llm

import (
	"errors"
	"testing"
	"time"
)

func TestLimiterEnforcesRPM(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, 0)

	if !l.Allow(1, now) {
		t.Fatal("first request should pass")
	}
	l.Record(10, now)
	if !l.Allow(1, now) {
		t.Fatal("second request should pass")
	}
	l.Record(10, now)
	if l.Allow(1, now) {
		t.Fatal("third request should be blocked (rpm=2)")
	}
	if got := l.RemainingRequests(now); got != 0 {
		t.Fatalf("remaining requests = %d", got)
	}

	now = now.Add(time.Minute)
	if !l.Allow(1, now) {
		t.Fatal("window should reset after a minute")
	}
}

func TestLimiterEnforcesTPM(t *testing.T) {
	now := time.Unix(2000, 0)
	l := NewLimiter(0, 100)

	l.Record(70, now)
	if l.Allow(40, now) {
		t.Fatal("40 more tokens should exceed the 100 TPM window")
	}
	if !l.Allow(30, now) {
		t.Fatal("30 more tokens should fit exactly")
	}
	if got := l.RemainingTokens(now); got != 30 {
		t.Fatalf("remaining tokens = %d", got)
	}
}

func TestLimiterUnlimited(t *testing.T) {
	now := time.Unix(3000, 0)
	l := NewLimiter(0, 0)
	for i := 0; i < 100; i++ {
		if !l.Allow(1_000_000, now) {
			t.Fatal("unlimited limiter should always allow")
		}
		l.Record(1_000_000, now)
	}
	if l.RemainingRequests(now) != -1 || l.RemainingTokens(now) != -1 {
		t.Fatal("unlimited limiter should report -1")
	}
}

func TestRateLimitErrorIsSentinel(t *testing.T) {
	err := &RateLimitError{Provider: "groq"}
	if !errors.Is(err, ErrRateLimited) {
		t.Fatal("RateLimitError should match ErrRateLimited")
	}
	if err.Error() == "" {
		t.Fatal("empty error message")
	}
}
