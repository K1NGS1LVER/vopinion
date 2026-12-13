package store

import (
	"path/filepath"
	"testing"

	"vopinion/internal/domain"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSeedIsIdempotent(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	first, err := st.CountAccounts()
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if first != 7 {
		t.Fatalf("accounts after seed = %d, want 7", first)
	}
	if err := Seed(st); err != nil {
		t.Fatalf("second seed: %v", err)
	}
	second, _ := st.CountAccounts()
	if second != first {
		t.Fatalf("second seed changed account count: %d -> %d", first, second)
	}
}

func TestSeedPostsAndOrdering(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	posts, err := st.Timeline(10)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	if len(posts) != 3 {
		t.Fatalf("posts = %d, want 3", len(posts))
	}
	for i := 1; i < len(posts); i++ {
		if posts[i-1].CreatedAt.Before(posts[i].CreatedAt) {
			t.Fatalf("timeline not newest-first at %d", i)
		}
	}
	if posts[0].Handle == "" || posts[0].AccountKind != domain.KindAgent {
		t.Fatalf("post view missing author join: %+v", posts[0])
	}
}

func TestPersonaRoundTrip(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	acct, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	p, err := st.PersonaByAccount(acct.ID)
	if err != nil {
		t.Fatalf("persona: %v", err)
	}
	if p.Occupation != "ML infrastructure engineer" {
		t.Fatalf("occupation = %q", p.Occupation)
	}
	if p.Stances["ai_regulation"] != -0.65 {
		t.Fatalf("stance ai_regulation = %v, want -0.65", p.Stances["ai_regulation"])
	}
	if p.Style.Slang == nil {
		t.Fatal("style slang nil after round trip")
	}
	if p.Traits.Openness != 0.82 {
		t.Fatalf("traits openness = %v", p.Traits.Openness)
	}
}

func TestSimState(t *testing.T) {
	st := openTest(t)
	stt, err := st.EnsureSimState(42)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if stt.RNGSeed != 42 || stt.Running {
		t.Fatalf("unexpected init state: %+v", stt)
	}
	stt.Running = true
	stt.Tick = 7
	stt.Speed = 2.5
	if err := st.SaveSimState(stt); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := st.SimState()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !got.Running || got.Tick != 7 || got.Speed != 2.5 {
		t.Fatalf("state not persisted: %+v", got)
	}
}
