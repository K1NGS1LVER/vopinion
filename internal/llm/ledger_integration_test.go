package llm_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"vopinion/internal/llm"
	"vopinion/internal/store"
)

const okBody = `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`

func TestGovernorPersistsThroughSQLite(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gov.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, okBody)
	}))
	defer srv.Close()

	budgets := map[string]llm.Budget{"groq": {DailyTokens: 1000}}
	gov := llm.NewGovernor(st, budgets, nil)
	pool := llm.NewPool([]llm.ProviderConfig{{
		Name:         "groq",
		BaseURL:      srv.URL,
		Tier:         llm.TierPrimary,
		DefaultModel: "gpt-oss-20b",
	}}, gov, nil, llm.DefaultOptions())

	req := llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}}
	for i := 0; i < 2; i++ {
		if _, err := pool.Complete(context.Background(), req, llm.CallOptions{Stakes: llm.StakesHigh}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}

	in, out, calls, hits, err := st.TokenUsage("groq", gov.Day())
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if in != 20 || out != 10 || calls != 2 || hits != 0 {
		t.Fatalf("persisted = in:%d out:%d calls:%d hits:%d, want 20/10/2/0", in, out, calls, hits)
	}

	reloaded := llm.NewGovernor(st, budgets, nil)
	if got := reloaded.Usage("groq"); got.Calls != 2 || got.Total() != 30 {
		t.Fatalf("reloaded usage = %+v, want 2 calls / 30 tokens", got)
	}
	if got := reloaded.Remaining("groq"); got != 970 {
		t.Fatalf("remaining = %d, want 970", got)
	}
}
