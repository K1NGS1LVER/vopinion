package sim

import (
	"context"
	"path/filepath"
	"testing"

	"vopinion/internal/embed"
	"vopinion/internal/store"
)

func TestReplayMatchesRecordedRun(t *testing.T) {
	src, engine := newEngineFixture(t, 6, &chainCompleter{}, 21, 12)

	for i := 0; i < 15; i++ {
		if _, err := engine.Step(context.Background()); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}

	recorded, err := LoadDecisions(src, 10000)
	if err != nil {
		t.Fatalf("load decisions: %v", err)
	}
	if len(recorded) == 0 {
		t.Fatal("no decision events recorded")
	}
	if len(FlattenDecisions(recorded)) == 0 {
		t.Fatal("no applied actions recorded")
	}

	target, err := store.Open(filepath.Join(t.TempDir(), "replay.db"))
	if err != nil {
		t.Fatalf("open target: %v", err)
	}
	defer target.Close()
	if err := store.Seed(target); err != nil {
		t.Fatalf("seed target: %v", err)
	}

	deps := &Deps{Store: target, Embedder: embed.NewHash(32)}
	replayed, err := Replay(context.Background(), src, target, deps)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}

	if err := CompareDecisions(recorded, replayed); err != nil {
		t.Fatalf("%v", err)
	}
	if len(FlattenDecisions(replayed)) == 0 {
		t.Fatal("replay produced no actions")
	}
}

func TestReplayIsRepeatable(t *testing.T) {
	src, engine := newEngineFixture(t, 5, &chainCompleter{}, 33, 12)
	for i := 0; i < 10; i++ {
		if _, err := engine.Step(context.Background()); err != nil {
			t.Fatalf("step: %v", err)
		}
	}

	runOnce := func() []DecisionEvent {
		target, err := store.Open(filepath.Join(t.TempDir(), "replay.db"))
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		defer target.Close()
		if err := store.Seed(target); err != nil {
			t.Fatalf("seed: %v", err)
		}
		deps := &Deps{Store: target, Embedder: embed.NewHash(32)}
		events, err := Replay(context.Background(), src, target, deps)
		if err != nil {
			t.Fatalf("replay: %v", err)
		}
		return events
	}

	first := runOnce()
	second := runOnce()
	if err := CompareDecisions(first, second); err != nil {
		t.Fatalf("replay is not deterministic: %v", err)
	}
}

func TestEventsRecordedPerTurn(t *testing.T) {
	st, engine := newEngineFixture(t, 3, &chainCompleter{}, 44, 12)
	for i := 0; i < 6; i++ {
		if _, err := engine.Step(context.Background()); err != nil {
			t.Fatalf("step: %v", err)
		}
	}
	n, err := st.CountEvents("decision")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n == 0 {
		t.Fatal("no decision events")
	}
}
