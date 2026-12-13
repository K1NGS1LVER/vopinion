package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/sony/gobreaker/v2"
)

type Options struct {
	MaxAttempts      int
	BreakerThreshold uint32
	BreakerTimeout   time.Duration
	BreakerInterval  time.Duration
}

func DefaultOptions() Options {
	return Options{
		MaxAttempts:      6,
		BreakerThreshold: 3,
		BreakerTimeout:   30 * time.Second,
		BreakerInterval:  60 * time.Second,
	}
}

type poolClient struct {
	client   Client
	provider string
	tier     Tier
	id       string
	limiter  *Limiter
	breaker  *gobreaker.CircuitBreaker[Response]
}

type Pool struct {
	clients []*poolClient
	gov     *Governor
	opts    Options
	now     func() time.Time
	mu      sync.Mutex
	last    error
}

func NewPool(cfgs []ProviderConfig, gov *Governor, hc *http.Client, opts Options) *Pool {
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = DefaultOptions().MaxAttempts
	}
	if opts.BreakerThreshold == 0 {
		opts.BreakerThreshold = DefaultOptions().BreakerThreshold
	}
	if opts.BreakerTimeout <= 0 {
		opts.BreakerTimeout = DefaultOptions().BreakerTimeout
	}
	if opts.BreakerInterval <= 0 {
		opts.BreakerInterval = DefaultOptions().BreakerInterval
	}

	p := &Pool{gov: gov, opts: opts, now: time.Now}
	limiters := map[string]*Limiter{}

	for _, cfg := range cfgs {
		tier := cfg.Tier
		if tier == "" {
			tier = TierPrimary
		}
		keys := cfg.APIKeys
		if len(keys) == 0 {
			keys = []string{""}
		}
		lim, ok := limiters[cfg.Name]
		if !ok {
			lim = NewLimiter(cfg.RPM, cfg.TPM)
			limiters[cfg.Name] = lim
		}
		for i, key := range keys {
			id := fmt.Sprintf("%s#%d", cfg.Name, i)
			settings := gobreaker.Settings{
				Name:        id,
				MaxRequests: 1,
				Interval:    opts.BreakerInterval,
				Timeout:     opts.BreakerTimeout,
				ReadyToTrip: func(c gobreaker.Counts) bool {
					return c.ConsecutiveFailures >= opts.BreakerThreshold
				},
			}
			p.clients = append(p.clients, &poolClient{
				client:   newOpenAIClient(cfg, key, hc),
				provider: cfg.Name,
				tier:     tier,
				id:       id,
				limiter:  lim,
				breaker:  gobreaker.NewCircuitBreaker[Response](settings),
			})
		}
	}
	return p
}

func (p *Pool) order(stakes Stakes) []*poolClient {
	preference := []Tier{TierPrimary, TierBurst, TierLocal}
	if stakes == StakesLow {
		preference = []Tier{TierLocal, TierBurst, TierPrimary}
	}
	rank := func(t Tier) int {
		for i, pref := range preference {
			if t == pref {
				return i
			}
		}
		return len(preference)
	}
	out := make([]*poolClient, len(p.clients))
	copy(out, p.clients)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && rank(out[j].tier) < rank(out[j-1].tier); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (p *Pool) Complete(ctx context.Context, req Request, opts CallOptions) (Response, error) {
	est := opts.EstTokens
	if est <= 0 {
		est = 1
	}

	var (
		attempts int
		lastErr  error
	)

	for _, pc := range p.order(opts.Stakes) {
		if attempts >= p.opts.MaxAttempts {
			break
		}
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		if p.gov != nil && !p.gov.Allow(pc.provider, est) {
			lastErr = fmt.Errorf("%w: %s", ErrBudgetExhausted, pc.provider)
			continue
		}
		if !pc.limiter.Allow(est, p.now()) {
			lastErr = fmt.Errorf("%w: %s (local window)", ErrRateLimited, pc.provider)
			continue
		}

		attempts++
		resp, err := pc.breaker.Execute(func() (Response, error) {
			return pc.client.Complete(ctx, req)
		})
		if err != nil {
			if errors.Is(err, ErrRateLimited) {
				pc.limiter.Record(est, p.now())
				if p.gov != nil {
					_ = p.gov.Record(pc.provider, req.Model, Usage{}, true)
				}
			} else if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
				err = fmt.Errorf("%w: %s (breaker open)", ErrNoProvider, pc.provider)
			}
			lastErr = err
			continue
		}

		pc.limiter.Record(resp.Usage.Total(), p.now())
		if p.gov != nil {
			if err := p.gov.Record(pc.provider, resp.Model, resp.Usage, false); err != nil {
				return resp, fmt.Errorf("llm: record usage: %w", err)
			}
		}
		return resp, nil
	}

	p.mu.Lock()
	p.last = lastErr
	p.mu.Unlock()

	if lastErr == nil {
		lastErr = ErrNoProvider
	}
	return Response{}, lastErr
}

func (p *Pool) LastError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

func (p *Pool) Providers() []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range p.clients {
		if seen[c.provider] {
			continue
		}
		seen[c.provider] = true
		out = append(out, c.provider)
	}
	return out
}

func (p *Pool) BreakerStates() map[string]gobreaker.State {
	out := make(map[string]gobreaker.State, len(p.clients))
	for _, c := range p.clients {
		out[c.id] = c.breaker.State()
	}
	return out
}
