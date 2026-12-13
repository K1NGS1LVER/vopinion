package llm

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeLedger struct {
	mu   sync.Mutex
	rows map[string][4]int
	err  error
}

func newFakeLedger() *fakeLedger {
	return &fakeLedger{rows: map[string][4]int{}}
}

func (f *fakeLedger) key(provider, day string) string { return provider + "|" + day }

func (f *fakeLedger) AddTokenUsage(provider, model, day string, in, out, calls int, limitHit bool) error {
	if f.err != nil {
		return f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cur := f.rows[f.key(provider, day)]
	cur[0] += in
	cur[1] += out
	cur[2] += calls
	if limitHit {
		cur[3]++
	}
	f.rows[f.key(provider, day)] = cur
	return nil
}

func (f *fakeLedger) TokenUsage(provider, day string) (int, int, int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur := f.rows[f.key(provider, day)]
	return cur[0], cur[1], cur[2], cur[3], nil
}

func TestGovernorLedgerArithmetic(t *testing.T) {
	ledger := newFakeLedger()
	gov := NewGovernor(ledger, map[string]Budget{"groq": {DailyTokens: 1000}}, nil)

	if !gov.Allow("groq", 100) {
		t.Fatal("should allow within budget")
	}
	if err := gov.Record("groq", "m", Usage{InputTokens: 100, OutputTokens: 20}, false); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := gov.Record("groq", "m", Usage{InputTokens: 200, OutputTokens: 30}, false); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := gov.Record("groq", "m", Usage{}, true); err != nil {
		t.Fatalf("record limit hit: %v", err)
	}

	u := gov.Usage("groq")
	if u.InputTokens != 300 || u.OutputTokens != 50 || u.Calls != 2 || u.LimitHits != 1 {
		t.Fatalf("usage = %+v", u)
	}
	if got := gov.Remaining("groq"); got != 650 {
		t.Fatalf("remaining = %d, want 650", got)
	}

	in, out, calls, hits, err := ledger.TokenUsage("groq", gov.Day())
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if in != 300 || out != 50 || calls != 2 || hits != 1 {
		t.Fatalf("ledger = %d/%d/%d/%d", in, out, calls, hits)
	}
}

func TestGovernorBlocksPastBudget(t *testing.T) {
	ledger := newFakeLedger()
	gov := NewGovernor(ledger, map[string]Budget{"groq": {DailyTokens: 100, DailyCalls: 2}}, nil)

	if !gov.Allow("groq", 50) {
		t.Fatal("first call should pass")
	}
	_ = gov.Record("groq", "m", Usage{InputTokens: 50, OutputTokens: 10}, false)

	if gov.Allow("groq", 60) {
		t.Fatal("should block: 60 would exceed 100 remaining 40")
	}
	if !gov.Allow("groq", 40) {
		t.Fatal("should allow exactly the remaining 40")
	}
	_ = gov.Record("groq", "m", Usage{InputTokens: 40}, false)

	if gov.Allow("groq", 1) {
		t.Fatal("should block after 2 calls (DailyCalls=2)")
	}
}

func TestGovernorUnlimitedProvider(t *testing.T) {
	gov := NewGovernor(nil, nil, nil)
	if !gov.Allow("anything", 1_000_000) {
		t.Fatal("provider without budget should be unlimited")
	}
	if gov.Remaining("anything") != -1 {
		t.Fatal("unlimited provider should report -1 remaining")
	}
}

func TestGovernorDayRollover(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	ledger := newFakeLedger()
	gov := NewGovernor(ledger, map[string]Budget{"groq": {DailyTokens: 100}}, clock)

	_ = gov.Record("groq", "m", Usage{InputTokens: 80}, false)
	if gov.Allow("groq", 30) {
		t.Fatal("should be blocked on day 1")
	}

	now = now.Add(24 * time.Hour)
	if !gov.Allow("groq", 30) {
		t.Fatal("budget should reset on a new day")
	}
	if gov.Usage("groq").Total() != 0 {
		t.Fatalf("usage should reset, got %+v", gov.Usage("groq"))
	}
	if gov.Day() != "2026-12-14" {
		t.Fatalf("day = %s", gov.Day())
	}
}

func TestGovernorSuggestTurnsPerHour(t *testing.T) {
	gov := NewGovernor(nil, map[string]Budget{"groq": {DailyTokens: 2400}}, nil)
	got := gov.SuggestTurnsPerHour("groq", 100)
	if got != 1 {
		t.Fatalf("suggested = %v, want 1 turn/hour", got)
	}
	if v := gov.SuggestTurnsPerHour("unknown", 100); v <= 0 {
		t.Fatalf("unlimited provider should suggest a positive rate, got %v", v)
	}
}

func TestGovernorSurfacesLedgerError(t *testing.T) {
	ledger := newFakeLedger()
	ledger.err = errors.New("disk full")
	gov := NewGovernor(ledger, map[string]Budget{"groq": {}}, nil)
	if err := gov.Record("groq", "m", Usage{InputTokens: 1}, false); err == nil {
		t.Fatal("expected ledger error to surface")
	}
}
