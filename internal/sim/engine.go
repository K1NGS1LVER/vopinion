package sim

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

type EngineOptions struct {
	Seed                int64
	TickDuration        time.Duration
	BaseIntervalTicks   int
	MaxActionsPerTick   int
	TargetCooldownTicks int64
}

type Engine struct {
	Deps  *Deps
	Store *store.Store
	Sched *Scheduler
	Rails *Rails

	MaxActionsPerTick int
	TickDuration      time.Duration

	mu     sync.Mutex
	tick   int64
	paused bool
	speed  float64
}

type StepResult struct {
	Tick    int64
	Due     int
	Turns   int
	Actions int
	Skipped int
	Errors  int
	Paused  bool
	Elapsed time.Duration
}

func NewEngine(st *store.Store, deps *Deps, opts EngineOptions) (*Engine, error) {
	if st == nil {
		return nil, errors.New("sim: nil store")
	}
	if deps == nil {
		return nil, errors.New("sim: nil deps")
	}
	if opts.Seed == 0 {
		opts.Seed = 42
	}
	if opts.TickDuration <= 0 {
		opts.TickDuration = 2 * time.Second
	}
	if opts.BaseIntervalTicks <= 0 {
		opts.BaseIntervalTicks = 45
	}
	if opts.MaxActionsPerTick <= 0 {
		opts.MaxActionsPerTick = 12
	}
	if opts.TargetCooldownTicks <= 0 {
		opts.TargetCooldownTicks = 3
	}

	records, err := st.AgentSpecs()
	if err != nil {
		return nil, err
	}
	specs := make([]AgentSpec, 0, len(records))
	for _, r := range records {
		var traits domain.Traits
		_ = json.Unmarshal([]byte(r.TraitsJSON), &traits)
		extraversion := traits.Extraversion
		if extraversion == 0 {
			extraversion = 0.5
		}
		specs = append(specs, AgentSpec{ID: r.ID, Handle: r.Handle, Extraversion: extraversion})
	}

	state, err := st.SimState()
	if err != nil {
		return nil, err
	}

	e := &Engine{
		Deps:              deps,
		Store:             st,
		Sched:             NewScheduler(specs, opts.Seed, opts.BaseIntervalTicks),
		Rails:             NewRails(opts.TargetCooldownTicks),
		MaxActionsPerTick: opts.MaxActionsPerTick,
		TickDuration:      opts.TickDuration,
		tick:              state.Tick,
		speed:             1,
	}
	if state.Speed > 0 {
		e.speed = state.Speed
	}
	return e, nil
}

func (e *Engine) now() time.Time {
	if e.Deps.Now != nil {
		return e.Deps.Now()
	}
	return time.Now()
}

func (e *Engine) Step(ctx context.Context) (StepResult, error) {
	start := time.Now()

	e.mu.Lock()
	if e.paused {
		tick := e.tick
		e.mu.Unlock()
		return StepResult{Tick: tick, Paused: true}, nil
	}
	e.tick++
	tick := e.tick
	e.mu.Unlock()

	due := e.Sched.Due(tick)
	res := StepResult{Tick: tick, Due: len(due)}

	budget := e.MaxActionsPerTick
	now := e.now()

	for _, spec := range due {
		if ctx.Err() != nil {
			e.Sched.Reschedule(spec, tick, false)
			continue
		}
		if budget <= 0 {
			e.Sched.Reschedule(spec, tick, false)
			continue
		}

		acted := 0
		deps := *e.Deps
		deps.Now = func() time.Time { return now }
		deps.Allow = func(a domain.Action) (bool, string) {
			if a.Type == domain.ActionDoNothing {
				return true, ""
			}
			if budget <= 0 {
				return false, "tick action budget exhausted"
			}
			target := a.PostID
			if target == "" {
				target = a.TargetID
			}
			if ok, reason := e.Rails.Allow(target, tick); !ok {
				return false, reason
			}
			budget--
			e.Rails.Record(target, tick)
			return true, ""
		}

		result, err := deps.RunTurn(ctx, spec.ID)
		if err != nil {
			res.Errors++
			e.Sched.Reschedule(spec, tick, false)
			continue
		}

		for _, a := range result.Applied {
			if a.Skipped {
				res.Skipped++
				continue
			}
			acted++
		}
		res.Turns++
		res.Actions += acted
		if err := RecordDecision(e.Store, buildDecisionEvent(tick, spec.Handle, result)); err != nil {
			res.Errors++
		}
		e.Sched.Reschedule(spec, tick, acted > 0)
	}

	_ = e.Store.TouchSimTick(tick, true, e.Speed())
	res.Elapsed = time.Since(start)
	return res, nil
}

func (e *Engine) Run(ctx context.Context, onStep func(StepResult)) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		e.mu.Lock()
		paused := e.paused
		speed := e.speed
		e.mu.Unlock()

		if paused {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
				continue
			}
		}

		res, err := e.Step(ctx)
		if err != nil {
			return err
		}
		if onStep != nil {
			onStep(res)
		}

		wait := e.TickDuration
		if speed > 0 {
			wait = time.Duration(float64(e.TickDuration) / speed)
		}
		if wait < 10*time.Millisecond {
			wait = 10 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (e *Engine) Tick() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tick
}

func (e *Engine) Speed() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.speed <= 0 {
		return 1
	}
	return e.speed
}

func (e *Engine) SetSpeed(speed float64) {
	if speed <= 0 {
		speed = 1
	}
	e.mu.Lock()
	e.speed = speed
	e.mu.Unlock()
	_ = e.Store.TouchSimTick(e.Tick(), !e.Paused(), speed)
}

func (e *Engine) Paused() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.paused
}

func (e *Engine) State() domain.SimState {
	state := domain.SimState{
		Running: !e.Paused(),
		Speed:   e.Speed(),
		Tick:    e.Tick(),
	}
	if stored, err := e.Store.SimState(); err == nil {
		state.RNGSeed = stored.RNGSeed
	}
	return state
}

func (e *Engine) StepOnce(ctx context.Context) (StepResult, error) {
	e.mu.Lock()
	wasPaused := e.paused
	e.paused = false
	e.mu.Unlock()

	res, err := e.Step(ctx)

	e.mu.Lock()
	e.paused = wasPaused
	e.mu.Unlock()
	return res, err
}

func (e *Engine) Pause() {
	e.mu.Lock()
	e.paused = true
	tick := e.tick
	e.mu.Unlock()
	_ = e.Store.TouchSimTick(tick, false, e.Speed())
}

func (e *Engine) Resume() {
	e.mu.Lock()
	e.paused = false
	tick := e.tick
	e.mu.Unlock()
	_ = e.Store.TouchSimTick(tick, true, e.Speed())
}

func (e *Engine) Agents() int {
	return e.Sched.Pending()
}
