package llm

import (
	"math"
	"sync"
	"time"
)

type TokenUsage struct {
	InputTokens  int
	OutputTokens int
	Calls        int
	LimitHits    int
}

func (u TokenUsage) Total() int {
	return u.InputTokens + u.OutputTokens
}

type LedgerStore interface {
	AddTokenUsage(provider, model, day string, in, out, calls int, limitHit bool) error
	TokenUsage(provider, day string) (in, out, calls, hits int, err error)
}

type Governor struct {
	mu      sync.Mutex
	ledger  LedgerStore
	budgets map[string]Budget
	usage   map[string]TokenUsage
	now     func() time.Time
	day     string
}

func NewGovernor(ledger LedgerStore, budgets map[string]Budget, now func() time.Time) *Governor {
	if now == nil {
		now = time.Now
	}
	g := &Governor{
		ledger:  ledger,
		budgets: budgets,
		usage:   make(map[string]TokenUsage, len(budgets)),
		now:     now,
		day:     now().UTC().Format(dayFormat),
	}
	if ledger != nil {
		for provider := range budgets {
			in, out, calls, hits, err := ledger.TokenUsage(provider, g.day)
			if err == nil {
				g.usage[provider] = TokenUsage{
					InputTokens: in, OutputTokens: out, Calls: calls, LimitHits: hits,
				}
			}
		}
	}
	return g
}

const dayFormat = "2006-01-02"

func (g *Governor) roll() {
	today := g.now().UTC().Format(dayFormat)
	if today == g.day {
		return
	}
	g.day = today
	g.usage = make(map[string]TokenUsage, len(g.budgets))
	if g.ledger != nil {
		for provider := range g.budgets {
			in, out, calls, hits, err := g.ledger.TokenUsage(provider, g.day)
			if err == nil {
				g.usage[provider] = TokenUsage{
					InputTokens: in, OutputTokens: out, Calls: calls, LimitHits: hits,
				}
			}
		}
	}
}

func (g *Governor) Allow(provider string, estTokens int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()

	budget, ok := g.budgets[provider]
	if !ok {
		return true
	}
	used := g.usage[provider]
	if budget.DailyCalls > 0 && used.Calls >= budget.DailyCalls {
		return false
	}
	if budget.DailyTokens > 0 && used.Total()+estTokens > budget.DailyTokens {
		return false
	}
	return true
}

func (g *Governor) Record(provider, model string, u Usage, hitLimit bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()

	used := g.usage[provider]
	if hitLimit {
		used.LimitHits++
	} else {
		used.InputTokens += u.InputTokens
		used.OutputTokens += u.OutputTokens
		used.Calls++
	}
	g.usage[provider] = used

	if g.ledger == nil {
		return nil
	}
	return g.ledger.AddTokenUsage(provider, model, g.day, u.InputTokens, u.OutputTokens, boolToInt(!hitLimit), hitLimit)
}

func (g *Governor) Remaining(provider string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()

	budget, ok := g.budgets[provider]
	if !ok || budget.DailyTokens <= 0 {
		return -1
	}
	left := budget.DailyTokens - g.usage[provider].Total()
	if left < 0 {
		return 0
	}
	return left
}

func (g *Governor) Usage(provider string) TokenUsage {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()
	return g.usage[provider]
}

func (g *Governor) Snapshot() map[string]TokenUsage {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()
	out := make(map[string]TokenUsage, len(g.usage))
	for k, v := range g.usage {
		out[k] = v
	}
	return out
}

func (g *Governor) Day() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.roll()
	return g.day
}

func (g *Governor) SuggestTurnsPerHour(provider string, tokensPerTurn int) float64 {
	if tokensPerTurn <= 0 {
		return 0
	}
	left := g.Remaining(provider)
	if left < 0 {
		return math.Inf(1)
	}
	return float64(left) / float64(tokensPerTurn) / 24
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
