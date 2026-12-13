package store

import (
	"path/filepath"
	"testing"
)

func TestTokenLedgerAccumulates(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	day := "2026-12-13"
	for _, row := range []struct {
		model string
		in    int
		out   int
		calls int
		hit   bool
	}{
		{"gpt-oss-20b", 100, 20, 1, false},
		{"gpt-oss-20b", 200, 30, 1, false},
		{"qwen3-27b", 50, 10, 1, false},
		{"gpt-oss-20b", 0, 0, 0, true},
	} {
		if err := st.AddTokenUsage("groq", row.model, day, row.in, row.out, row.calls, row.hit); err != nil {
			t.Fatalf("add: %v", err)
		}
	}

	in, out, calls, hits, err := st.TokenUsage("groq", day)
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if in != 350 || out != 60 || calls != 3 || hits != 1 {
		t.Fatalf("ledger = in:%d out:%d calls:%d hits:%d", in, out, calls, hits)
	}

	byModel, err := st.TokenUsageByModel(day)
	if err != nil {
		t.Fatalf("by model: %v", err)
	}
	if got := byModel["groq/gpt-oss-20b"]; got != [4]int{300, 50, 2, 1} {
		t.Fatalf("gpt-oss-20b row = %v", got)
	}
	if got := byModel["groq/qwen3-27b"]; got != [4]int{50, 10, 1, 0} {
		t.Fatalf("qwen3-27b row = %v", got)
	}

	if in, _, _, _, err := st.TokenUsage("groq", "2026-12-14"); err != nil || in != 0 {
		t.Fatalf("new day should be empty, got in=%d err=%v", in, err)
	}
}
