package eval_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
	"vopinion/internal/eval"
	"vopinion/internal/llm"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

type postCompleter struct {
	mu sync.Mutex
	n  int
}

func (p *postCompleter) Complete(context.Context, llm.Request, llm.CallOptions) (llm.Response, error) {
	p.mu.Lock()
	p.n++
	n := p.n
	p.mu.Unlock()
	return llm.Response{
		Text: fmt.Sprintf(
			`{"mood":"lively","actions":[{"type":"CREATE_POST","text":"observation number %d about queues"}]}`, n),
		Usage: llm.Usage{InputTokens: 500, OutputTokens: 20},
	}, nil
}

type garbageCompleter struct{}

func (garbageCompleter) Complete(context.Context, llm.Request, llm.CallOptions) (llm.Response, error) {
	return llm.Response{
		Text:  "I think I will just vibe instead of following the format.",
		Usage: llm.Usage{InputTokens: 500, OutputTokens: 20},
	}, nil
}

func setup(t *testing.T, c sim.Completer) (*store.Store, *sim.Engine, *eval.Recorder) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "eval.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rec := eval.NewRecorder(c)
	engine, err := sim.NewEngine(st, &sim.Deps{
		Store:    st,
		LLM:      rec,
		Embedder: embed.NewHash(32),
		Now:      time.Now,
	}, sim.EngineOptions{
		Seed:                3,
		TickDuration:        time.Millisecond,
		BaseIntervalTicks:   1,
		MaxActionsPerTick:   12,
		TargetCooldownTicks: 0,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	return st, engine, rec
}

func TestEvalPassesOnHealthyBehavior(t *testing.T) {
	st, engine, rec := setup(t, &postCompleter{})
	report, err := eval.Run(context.Background(), st, engine, rec, 12)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if report.Metrics.Calls == 0 {
		t.Fatal("no model calls recorded")
	}
	if report.Metrics.Posts == 0 {
		t.Fatal("no posts created")
	}
	if report.Metrics.JSONValidity != 1 {
		t.Fatalf("json validity = %v", report.Metrics.JSONValidity)
	}
	if report.Metrics.ActionSuccess != 1 {
		t.Fatalf("action success = %v", report.Metrics.ActionSuccess)
	}
	if report.Metrics.TextDiversity < 0.9 {
		t.Fatalf("diversity = %v", report.Metrics.TextDiversity)
	}
	if report.Metrics.TokensPerTurn <= 0 {
		t.Fatal("tokens per turn not computed")
	}
	if !report.Pass {
		t.Fatalf("report should pass:\n%s", report.Table())
	}
	if report.Failed() != 0 {
		t.Fatalf("failed checks = %d", report.Failed())
	}
}

func TestEvalFailsOnGarbageOutput(t *testing.T) {
	st, engine, rec := setup(t, garbageCompleter{})
	report, err := eval.Run(context.Background(), st, engine, rec, 8)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if report.Metrics.JSONErrors == 0 {
		t.Fatal("expected json errors")
	}
	if report.Metrics.JSONValidity >= 0.95 {
		t.Fatalf("json validity should fail, got %v", report.Metrics.JSONValidity)
	}
	if report.Pass {
		t.Fatal("report should fail on unparseable output")
	}

	var found bool
	for _, c := range report.Checks {
		if c.Name == "json_validity" && !c.Pass {
			found = true
		}
	}
	if !found {
		t.Fatalf("json_validity check missing or passing:\n%s", report.Table())
	}
}

func TestEvalReportSerialises(t *testing.T) {
	st, engine, rec := setup(t, &postCompleter{})
	report, err := eval.Run(context.Background(), st, engine, rec, 4)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	blob, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back eval.Report
	if err := json.Unmarshal(blob, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Metrics.Ticks != report.Metrics.Ticks {
		t.Fatalf("round trip lost ticks")
	}
	if len(back.Checks) != len(report.Checks) {
		t.Fatalf("round trip lost checks")
	}
}

func TestEvalFlagsMetaLanguageAndMeasuresStances(t *testing.T) {
	st, _, rec := setup(t, &postCompleter{})

	acct, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  acct.ID,
		Kind:      domain.PostPost,
		Text:      "As an AI language model, I cannot comment on that.",
		CreatedAt: time.Now(),
	}
	post.RootID = post.ID
	if err := st.CreateSignedPost(post); err != nil {
		t.Fatalf("post: %v", err)
	}

	report, err := eval.Run(context.Background(), st, nil, rec, 0)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if report.Metrics.MetaLanguage != 1 {
		t.Fatalf("meta violations = %d, want 1", report.Metrics.MetaLanguage)
	}
	if report.Metrics.StanceDiversity <= 0.2 {
		t.Fatalf("stance diversity = %v, want > 0.2", report.Metrics.StanceDiversity)
	}

	var metaFailed, stancePassed bool
	for _, c := range report.Checks {
		if c.Name == "meta_language" && !c.Pass {
			metaFailed = true
		}
		if c.Name == "stance_diversity" && c.Pass {
			stancePassed = true
		}
	}
	if !metaFailed {
		t.Fatalf("meta_language check should fail:\n%s", report.Table())
	}
	if !stancePassed {
		t.Fatalf("stance_diversity check should pass:\n%s", report.Table())
	}
}

func TestEvalMeasuresRailViolations(t *testing.T) {
	st, _, rec := setup(t, &postCompleter{})

	p, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	root := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  p.ID,
		Kind:      domain.PostPost,
		Text:      "root",
		CreatedAt: time.Now(),
	}
	root.RootID = root.ID
	if err := st.CreatePost(root); err != nil {
		t.Fatalf("post: %v", err)
	}
	reply := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  p.ID,
		ParentID:  root.ID,
		RootID:    root.ID,
		Kind:      domain.PostReply,
		Text:      "self reply",
		CreatedAt: time.Now(),
	}
	if err := st.CreatePost(reply); err != nil {
		t.Fatalf("reply: %v", err)
	}

	report, err := eval.Run(context.Background(), st, nil, rec, 0)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Metrics.SelfReplies != 1 {
		t.Fatalf("self replies = %d, want 1", report.Metrics.SelfReplies)
	}
	if report.Pass {
		t.Fatal("a self-reply should fail the eval")
	}
	var found bool
	for _, c := range report.Checks {
		if c.Name == "self_replies" && !c.Pass {
			found = true
		}
	}
	if !found {
		t.Fatalf("self_replies check missing:\n%s", report.Table())
	}
}
