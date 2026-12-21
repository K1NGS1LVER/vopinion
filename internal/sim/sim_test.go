package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
)

func TestScoreMemoryComponents(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	fresh := domain.Memory{
		ID: "m1", Importance: 9, CreatedAt: now, LastAccess: now,
		Embedding: []float32{1, 0},
	}
	// recency 1.0 + importance 0.9 + relevance 1.0 = 2.9
	if got := ScoreMemory(fresh, []float32{1, 0}, now); math.Abs(got-2.9) > 1e-9 {
		t.Fatalf("fresh score = %v, want 2.9", got)
	}

	old := fresh
	old.LastAccess = now.Add(-10 * time.Hour)
	old.Importance = 1
	// recency 0.995^10 + importance 0.1 + relevance 1.0
	want := math.Pow(0.995, 10) + 0.1 + 1.0
	if got := ScoreMemory(old, []float32{1, 0}, now); math.Abs(got-want) > 1e-9 {
		t.Fatalf("old score = %v, want %v", got, want)
	}

	orthogonal := fresh
	if got := ScoreMemory(orthogonal, []float32{0, 1}, now); math.Abs(got-1.9) > 1e-9 {
		t.Fatalf("orthogonal score = %v, want 1.9 (no relevance)", got)
	}

	future := fresh
	future.LastAccess = now.Add(time.Hour)
	if got := ScoreMemory(future, nil, now); math.Abs(got-1.9) > 1e-9 {
		t.Fatalf("future score = %v, want recency clamped to 1", got)
	}
}

func TestRetrieveOrdersByScoreAndRespectsK(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	memories := []domain.Memory{
		{ID: "low", Importance: 1, CreatedAt: now.Add(-100 * time.Hour), LastAccess: now.Add(-100 * time.Hour)},
		{ID: "high", Importance: 10, CreatedAt: now, LastAccess: now},
		{ID: "mid", Importance: 5, CreatedAt: now.Add(-10 * time.Hour), LastAccess: now.Add(-10 * time.Hour)},
	}

	got := Retrieve(memories, nil, now, 10)
	if len(got) != 3 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].Memory.ID != "high" || got[1].Memory.ID != "mid" || got[2].Memory.ID != "low" {
		t.Fatalf("order = %s, %s, %s", got[0].Memory.ID, got[1].Memory.ID, got[2].Memory.ID)
	}

	top := Retrieve(memories, nil, now, 2)
	if len(top) != 2 {
		t.Fatalf("k=2 returned %d", len(top))
	}
}

func TestRetrieveRelevanceBeatsAge(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	old := domain.Memory{
		ID: "relevant", Importance: 5,
		CreatedAt: now.Add(-20 * time.Hour), LastAccess: now.Add(-20 * time.Hour),
		Embedding: []float32{1, 0},
	}
	fresh := domain.Memory{
		ID: "irrelevant", Importance: 5,
		CreatedAt: now, LastAccess: now,
		Embedding: []float32{0, 1},
	}

	got := Retrieve([]domain.Memory{old, fresh}, []float32{1, 0}, now, 2)
	if got[0].Memory.ID != "relevant" {
		t.Fatalf("relevance did not win: %v vs %v", got[0].Score, got[1].Score)
	}
}

func TestRenderDigest(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	posts := []domain.PostView{
		{
			Post:   domain.Post{ID: "p_1", Text: "line one\nline two", CreatedAt: now.Add(-2 * time.Hour), LikeCount: 3, RepostCount: 1, ReplyCount: 2},
			Handle: "bob", AccountKind: domain.KindAgent,
		},
		{
			Post:   domain.Post{ID: "p_2", ParentID: "p_1", Text: strings.Repeat("x", 300), CreatedAt: now.Add(-30 * time.Second)},
			Handle: "amy", AccountKind: domain.KindHuman,
		},
	}

	out := RenderDigest(posts, now)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d: %q", len(lines), out)
	}
	if !strings.Contains(lines[0], "[p_1] @bob (agent, 2h)") {
		t.Fatalf("line 0 = %q", lines[0])
	}
	if !strings.Contains(lines[0], "♥3 ↺1 💬2") {
		t.Fatalf("line 0 missing counts: %q", lines[0])
	}
	if strings.Contains(lines[0], "\n") || !strings.Contains(lines[0], "line one line two") {
		t.Fatalf("newlines not collapsed: %q", lines[0])
	}
	if !strings.Contains(lines[1], "re:p_1") {
		t.Fatalf("line 1 missing parent marker: %q", lines[1])
	}
	if len(lines[1]) > 300 {
		t.Fatalf("long text not truncated: %d chars", len(lines[1]))
	}
}

func TestSystemPromptCarriesPersona(t *testing.T) {
	a := domain.Account{Handle: "mayachen", DisplayName: "Maya Chen", Bio: "inference infra"}
	p := domain.Persona{
		Occupation: "ML infrastructure engineer",
		Age:        31,
		Backstory:  "scaled inference clusters",
		Traits:     domain.Traits{Openness: 0.82, Conscientiousness: 0.79, Extraversion: 0.55, Agreeableness: 0.6, Neuroticism: 0.35},
		Stances:    map[string]float64{"ai_regulation": -0.65, "climate": 0.35},
		Goals:      []string{"cheaper inference"},
		Skills:     []string{"CUDA", "Go"},
		Style:      domain.Style{AvgSentenceLen: 14, EmojiRate: 0.15, Slang: []string{"honestly"}, Aggression: 0.2},
		Mood:       "focused",
	}

	prompt := SystemPrompt(a, p)
	for _, want := range []string{
		"@mayachen", "Maya Chen", "ML infrastructure engineer", "age 31",
		"ai_regulation -0.65", "climate +0.35", "cheaper inference", "CUDA",
		"Current mood: focused", "Never mention being an AI",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "You are an assistant") {
		t.Fatal("persona prompt should not frame the model as an assistant")
	}
	if n := len(prompt); n > 2500 {
		t.Fatalf("system prompt too long: %d chars", n)
	}
}

func TestUserPromptIncludesActionsAndRules(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	memories := []Scored{{Memory: domain.Memory{Importance: 7, Text: "I liked Bob's post"}}}
	out := UserPrompt("[p_1] @bob (agent, 2h) hello", memories, nil, now)

	for _, want := range []string{
		"2026-12-13 12:00 UTC", "I liked Bob's post", "[p_1] @bob",
		"CREATE_COMMENT", "DO_NOTHING", "Never reply to your own posts",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("user prompt missing %q:\n%s", want, out)
		}
	}
}

func TestClampText(t *testing.T) {
	if got := clampText("  a \n b  "); got != "a b" {
		t.Fatalf("clamp = %q", got)
	}
	long := strings.Repeat("y", 400)
	got := clampText(long)
	if len([]rune(got)) != 280 {
		t.Fatalf("clamped length = %d, want 280", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis, got %q", got[len(got)-10:])
	}
}

func TestRenderDigestLimited(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	posts := make([]domain.PostView, 0, 8)
	for i := 0; i < 8; i++ {
		posts = append(posts, domain.PostView{
			Post: domain.Post{
				ID:        fmt.Sprintf("p_%d", i),
				Text:      strings.Repeat("word ", 40),
				CreatedAt: now.Add(-time.Duration(i) * time.Minute),
			},
			Handle: "bob", AccountKind: domain.KindAgent,
		})
	}

	text, tokens, truncated := RenderDigestLimited(posts, now, 200)
	if !truncated {
		t.Fatal("expected truncation at a 200 token budget")
	}
	if tokens > 200 {
		t.Fatalf("used %d tokens, budget 200", tokens)
	}
	if text == "" {
		t.Fatal("truncated digest should still contain whole lines")
	}

	full, fullTokens, fullTruncated := RenderDigestLimited(posts, now, 100000)
	if fullTruncated {
		t.Fatal("unexpected truncation with a large budget")
	}
	if !strings.Contains(full, "[p_0]") || !strings.Contains(full, "[p_7]") {
		t.Fatalf("full digest missing posts: %q", full)
	}
	if fullTokens <= 0 || fullTokens < tokens {
		t.Fatalf("token counts wrong: full=%d part=%d", fullTokens, tokens)
	}
}

func TestHashEmbedderDeterministic(t *testing.T) {
	h := embed.NewHash(128)
	a, err := h.Embed(nil, "inference latency queue")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	b, _ := h.Embed(nil, "inference latency queue")
	if len(a) != 128 {
		t.Fatalf("dim = %d", len(a))
	}
	if embed.Cosine(a, b) < 0.999 {
		t.Fatalf("determinism broken: %v", embed.Cosine(a, b))
	}
	c, _ := h.Embed(nil, "completely different words here")
	if embed.Cosine(a, b) <= embed.Cosine(a, c) {
		t.Fatal("similar texts should score higher than unrelated ones")
	}
}
