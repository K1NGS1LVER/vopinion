package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"vopinion/internal/api"
	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

type controlCompleter struct{}

func (controlCompleter) Complete(context.Context, llm.Request, llm.CallOptions) (llm.Response, error) {
	return llm.Response{
		Text:  `{"mood":"ok","actions":[{"type":"CREATE_POST","text":"control post"}]}`,
		Usage: llm.Usage{InputTokens: 50, OutputTokens: 10},
	}, nil
}

func newControlServer(t *testing.T) (*httptest.Server, *sim.Engine) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "control.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	engine, err := sim.NewEngine(st, &sim.Deps{
		Store:    st,
		LLM:      controlCompleter{},
		Embedder: embed.NewHash(32),
	}, sim.EngineOptions{
		Seed:                3,
		TickDuration:        time.Millisecond,
		BaseIntervalTicks:   1,
		MaxActionsPerTick:   12,
		TargetCooldownTicks: 1,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}

	srv := httptest.NewServer(api.NewWithOptions(st, api.Options{Control: engine}))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv, engine
}

type simStateDTO struct {
	Running bool
	Speed   float64
	Tick    int64
	RNGSeed int64
}

func TestSimControlEndpoints(t *testing.T) {
	srv, engine := newControlServer(t)

	status, body := fetch(t, srv.URL+"/api/sim")
	if status != http.StatusOK {
		t.Fatalf("sim status = %d", status)
	}
	var state simStateDTO
	_ = json.Unmarshal(body, &state)
	if !state.Running {
		t.Fatalf("engine should report running: %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/sim/pause", "")
	if status != http.StatusOK {
		t.Fatalf("pause status = %d: %s", status, body)
	}
	if !engine.Paused() {
		t.Fatal("engine did not pause")
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/sim/step", "")
	if status != http.StatusOK {
		t.Fatalf("step status = %d: %s", status, body)
	}
	var step struct {
		Tick  int64       `json:"tick"`
		State simStateDTO `json:"state"`
	}
	_ = json.Unmarshal(body, &step)
	if step.Tick != 1 {
		t.Fatalf("step tick = %d, want 1", step.Tick)
	}
	if engine.Tick() != 1 {
		t.Fatalf("engine tick = %d", engine.Tick())
	}
	if step.State.Running {
		t.Fatal("stepping should not resume the engine")
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/sim/resume", "")
	if status != http.StatusOK {
		t.Fatalf("resume status = %d: %s", status, body)
	}
	if engine.Paused() {
		t.Fatal("engine did not resume")
	}
}

func TestSimControlDisabled(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{"/api/sim/pause", "/api/sim/resume", "/api/sim/step"} {
		status, _ := send(t, http.MethodPost, srv.URL+path, "")
		if status != http.StatusNotImplemented {
			t.Fatalf("%s status = %d, want 501", path, status)
		}
	}
}
