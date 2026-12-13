package sim

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/store"
)

var postIDPattern = regexp.MustCompile(`\[(p_[0-9a-f]+)\]`)

type chainCompleter struct {
	mu    sync.Mutex
	calls int
}

func (c *chainCompleter) Complete(_ context.Context, req llm.Request, _ llm.CallOptions) (llm.Response, error) {
	c.mu.Lock()
	c.calls++
	n := c.calls
	c.mu.Unlock()

	prompt := req.Messages[len(req.Messages)-1].Content
	m := postIDPattern.FindStringSubmatch(prompt)
	if len(m) < 2 {
		return llm.Response{
			Text:  `{"mood":"bored","actions":[{"type":"DO_NOTHING"}]}`,
			Usage: llm.Usage{InputTokens: 100, OutputTokens: 10},
		}, nil
	}
	text := fmt.Sprintf(`{"mood":"chatty","actions":[{"type":"CREATE_COMMENT","post_id":%q,"text":"reply %d"}]}`, m[1], n)
	return llm.Response{
		Text:  text,
		Usage: llm.Usage{InputTokens: 100, OutputTokens: 10},
	}, nil
}

func newEngineFixture(t *testing.T, agentCount int, c Completer, seed int64, maxActions int) (*store.Store, *Engine) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "engine.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}

	existing, err := st.AgentSpecs()
	if err != nil {
		t.Fatalf("agents: %v", err)
	}
	for i := len(existing); i < agentCount; i++ {
		a := domain.Account{
			ID:          domain.NewID("a"),
			Handle:      fmt.Sprintf("extra%02d", i),
			DisplayName: fmt.Sprintf("Extra %d", i),
			Kind:        domain.KindAgent,
			CreatedAt:   time.Now(),
		}
		if err := st.CreateAccount(a); err != nil {
			t.Fatalf("create agent: %v", err)
		}
		if err := st.UpsertPersona(domain.Persona{
			AccountID:       a.ID,
			Traits:          domain.Traits{Extraversion: 0.5},
			Temperature:     0.9,
			BaseIntervalMin: 1,
		}); err != nil {
			t.Fatalf("persona: %v", err)
		}
	}

	engine, err := NewEngine(st, &Deps{
		Store:    st,
		LLM:      c,
		Embedder: embed.NewHash(32),
	}, EngineOptions{
		Seed:                seed,
		TickDuration:        time.Millisecond,
		BaseIntervalTicks:   1,
		MaxActionsPerTick:   maxActions,
		TargetCooldownTicks: 1,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	return st, engine
}

func TestEngineTwentyFiveAgentsThirtyTicks(t *testing.T) {
	st, engine := newEngineFixture(t, 25, &chainCompleter{}, 11, 12)

	var turns, actions int
	for i := 0; i < 30; i++ {
		res, err := engine.Step(context.Background())
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		turns += res.Turns
		actions += res.Actions
	}
	if turns == 0 {
		t.Fatal("no agent turns ran")
	}
	if actions == 0 {
		t.Fatal("no actions applied")
	}
	if actions > 30*12 {
		t.Fatalf("action budget exceeded: %d actions over 30 ticks with budget 12", actions)
	}

	posts, err := st.Timeline(5000)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}

	maxDepth := 0
	pairs := map[string]int{}
	for _, p := range posts {
		if p.ParentID == "" {
			continue
		}
		depth, err := st.ReplyDepth(p.ID)
		if err != nil {
			t.Fatalf("depth: %v", err)
		}
		if depth > maxDepth {
			maxDepth = depth
		}
		pairs[p.AuthorID+"|"+p.ParentID]++
	}
	if maxDepth > 4 {
		t.Fatalf("reply chain depth = %d, rail is 4", maxDepth)
	}
	for pair, n := range pairs {
		if n > 1 {
			t.Fatalf("agent replied twice to the same post: %s (%d times)", pair, n)
		}
	}
}

func TestEngineStepIsDeterministic(t *testing.T) {
	run := func() []StepResult {
		_, engine := newEngineFixture(t, 8, &chainCompleter{}, 99, 12)
		out := make([]StepResult, 0, 20)
		for i := 0; i < 20; i++ {
			res, err := engine.Step(context.Background())
			if err != nil {
				t.Fatalf("step: %v", err)
			}
			out = append(out, res)
		}
		return out
	}

	first := run()
	second := run()
	if len(first) != len(second) {
		t.Fatalf("lengths differ")
	}
	for i := range first {
		if first[i].Due != second[i].Due ||
			first[i].Turns != second[i].Turns ||
			first[i].Actions != second[i].Actions ||
			first[i].Skipped != second[i].Skipped {
			t.Fatalf("tick %d diverged: %+v vs %+v", i, first[i], second[i])
		}
	}
}

type burstCompleter struct {
	mu sync.Mutex
	n  int
}

func (b *burstCompleter) Complete(_ context.Context, _ llm.Request, _ llm.CallOptions) (llm.Response, error) {
	b.mu.Lock()
	b.n++
	n := b.n
	b.mu.Unlock()
	text := fmt.Sprintf(`{"mood":"loud","actions":[
		{"type":"CREATE_POST","text":"burst %d a"},
		{"type":"CREATE_POST","text":"burst %d b"},
		{"type":"CREATE_POST","text":"burst %d c"}
	]}`, n, n, n)
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: 50, OutputTokens: 20}}, nil
}

func TestEngineRespectsTickActionBudget(t *testing.T) {
	_, engine := newEngineFixture(t, 6, &burstCompleter{}, 3, 1)
	res, err := engine.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if res.Actions > 1 {
		t.Fatalf("actions = %d, budget was 1", res.Actions)
	}
	if res.Actions == 0 {
		t.Fatal("expected the single budgeted action to apply")
	}
}

func TestEnginePauseResume(t *testing.T) {
	_, engine := newEngineFixture(t, 3, &chainCompleter{}, 4, 12)

	engine.Pause()
	before := engine.Tick()
	res, err := engine.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if !res.Paused || engine.Tick() != before {
		t.Fatal("paused engine should not advance")
	}

	engine.Resume()
	res, err = engine.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if res.Paused || engine.Tick() != before+1 {
		t.Fatal("resumed engine should advance one tick")
	}
}

func TestEngineRunStopsCleanly(t *testing.T) {
	st, engine := newEngineFixture(t, 2, &chainCompleter{}, 5, 12)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- engine.Run(ctx, nil) }()

	time.Sleep(40 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("engine did not stop after cancel")
	}

	if engine.Tick() == 0 {
		t.Fatal("engine never advanced")
	}

	_ = st.Close()
	goleak.VerifyNone(t)
}

func TestEngineSpeedAndAgents(t *testing.T) {
	_, engine := newEngineFixture(t, 8, &chainCompleter{}, 6, 12)
	if engine.Agents() != 8 {
		t.Fatalf("agents = %d, want 8", engine.Agents())
	}
	engine.SetSpeed(4)
	if got := engine.Speed(); got != 4 {
		t.Fatalf("speed = %v", got)
	}
	engine.SetSpeed(0)
	if got := engine.Speed(); got != 1 {
		t.Fatalf("speed should clamp to 1, got %v", got)
	}
}
