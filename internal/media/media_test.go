package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

type failingGenerator struct{}

func (failingGenerator) Name() string { return "failing" }
func (failingGenerator) Generate(context.Context, string) (Result, error) {
	return Result{}, errors.New("nope")
}

func TestLibraryIsDeterministic(t *testing.T) {
	a, err := Library{}.Generate(context.Background(), "a city at night")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	b, _ := Library{}.Generate(context.Background(), "a city at night")
	if string(a.Bytes) != string(b.Bytes) {
		t.Fatal("library output is not deterministic")
	}
	if a.Mime != "image/svg+xml" || a.Generator != "library" {
		t.Fatalf("result meta = %+v", a)
	}
	if !strings.HasPrefix(string(a.Bytes), "<svg") || !strings.HasSuffix(string(a.Bytes), "</svg>") {
		t.Fatalf("not an svg: %.40s", a.Bytes)
	}

	c, _ := Library{}.Generate(context.Background(), "a city at night")
	d, _ := Library{}.Generate(context.Background(), "something completely different")
	if string(c.Bytes) == string(d.Bytes) && strings.Contains(string(d.Bytes), "a city at night") {
		t.Fatal("different prompts should not produce identical embedded captions")
	}
}

func TestLibraryEscapesPrompt(t *testing.T) {
	res, err := Library{}.Generate(context.Background(), `<script>alert("x")</script> & friends`)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	body := string(res.Bytes)
	if strings.Contains(body, "<script>") {
		t.Fatalf("prompt not escaped: %s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("expected escaped prompt in svg: %s", body)
	}
}

func TestChainFallsBack(t *testing.T) {
	chain := Chain{failingGenerator{}, Library{}}
	res, err := chain.Generate(context.Background(), "fallback test")
	if err != nil {
		t.Fatalf("chain: %v", err)
	}
	if res.Generator != "library" {
		t.Fatalf("generator = %q, want library", res.Generator)
	}
}

func TestChainAllFail(t *testing.T) {
	chain := Chain{failingGenerator{}, failingGenerator{}}
	if _, err := chain.Generate(context.Background(), "x"); err == nil {
		t.Fatal("expected error when all generators fail")
	}
}

func TestRemoteGeneratorsRequireConfig(t *testing.T) {
	if _, err := (Cloudflare{}).Generate(context.Background(), "x"); err == nil {
		t.Fatal("cloudflare without config should fail")
	}
	if _, err := (Together{}).Generate(context.Background(), "x"); err == nil {
		t.Fatal("together without key should fail")
	}
}

func TestQueueProcessesAndDedupes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "media.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	acct := domain.Account{
		ID: domain.NewID("a"), Handle: "artist", DisplayName: "Artist",
		Kind: domain.KindAgent, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(acct); err != nil {
		t.Fatalf("account: %v", err)
	}

	now := time.Now()
	post := domain.Post{ID: domain.NewID("p"), AuthorID: acct.ID, Kind: domain.PostPost, Text: "with art", CreatedAt: now}
	post.RootID = post.ID
	if err := st.CreatePost(post); err != nil {
		t.Fatalf("post: %v", err)
	}

	dir := t.TempDir()
	queue := NewQueue(st, Chain{Library{}}, dir)
	ctx, cancel := context.WithCancel(context.Background())
	queue.Start(ctx, 1)
	defer cancel()

	first := domain.Media{ID: domain.NewID("md"), Prompt: "a quiet street", Status: domain.MediaPending, CreatedAt: now}
	second := domain.Media{ID: domain.NewID("md"), Prompt: "a quiet street", Status: domain.MediaPending, CreatedAt: now}
	if err := st.CreateMedia(first); err != nil {
		t.Fatalf("media 1: %v", err)
	}
	if err := st.CreateMedia(second); err != nil {
		t.Fatalf("media 2: %v", err)
	}

	queue.Enqueue(Job{MediaID: first.ID, PostID: post.ID, Prompt: first.Prompt})
	queue.Enqueue(Job{MediaID: second.ID, PostID: post.ID, Prompt: second.Prompt})

	waitReady := func(id string) domain.Media {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			m, err := st.MediaByID(id)
			if err == nil && m.Status == domain.MediaReady {
				return m
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("media %s never became ready", id)
		return domain.Media{}
	}

	m1 := waitReady(first.ID)
	m2 := waitReady(second.ID)

	if m1.Generator != "library" || m1.SHA256 == "" {
		t.Fatalf("media 1 = %+v", m1)
	}
	if m2.SHA256 != m1.SHA256 || m2.Path != m1.Path {
		t.Fatalf("dedupe failed: %+v vs %+v", m1, m2)
	}
	if _, err := os.Stat(m1.Path); err != nil {
		t.Fatalf("media file missing: %v", err)
	}

	attached, err := st.PostByID(post.ID)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if attached.MediaID == "" {
		t.Fatal("post not attached to media")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one deduped file, found %d", len(entries))
	}

	queue.Close()
}
