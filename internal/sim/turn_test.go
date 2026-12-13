package sim

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/store"
)

type fakeCompleter struct {
	mu        sync.Mutex
	responses []string
	errs      []error
	calls     int
	lastReq   llm.Request
	lastOpts  llm.CallOptions
}

func (f *fakeCompleter) Complete(_ context.Context, req llm.Request, opts llm.CallOptions) (llm.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastReq = req
	f.lastOpts = opts

	i := f.calls - 1
	if i < len(f.errs) && f.errs[i] != nil {
		return llm.Response{}, f.errs[i]
	}

	text := `{"mood":"neutral","actions":[{"type":"DO_NOTHING"}]}`
	if i < len(f.responses) {
		text = f.responses[i]
	} else if len(f.responses) > 0 {
		text = f.responses[len(f.responses)-1]
	}
	return llm.Response{
		Text:     text,
		Usage:    llm.Usage{InputTokens: 1200, OutputTokens: 60},
		Provider: "fake",
		Model:    "fake-1",
	}, nil
}

func testDeps(t *testing.T) (*store.Store, *Deps, *fakeCompleter, domain.Account) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "sim.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	acct, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	fc := &fakeCompleter{}
	d := &Deps{
		Store:    st,
		LLM:      fc,
		Embedder: embed.NewHash(64),
		Now:      func() time.Time { return time.Now() },
	}
	return st, d, fc, acct
}

func otherPost(t *testing.T, st *store.Store, accountID string) domain.PostView {
	t.Helper()
	posts, err := st.Timeline(20)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	for _, p := range posts {
		if p.AuthorID != accountID {
			return p
		}
	}
	t.Fatal("no post by another author")
	return domain.PostView{}
}

func TestRunTurnRepliesToPost(t *testing.T) {
	st, d, fc, acct := testDeps(t)
	target := otherPost(t, st, acct.ID)

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"annoyed","actions":[{"type":"CREATE_COMMENT","post_id":%q,"text":"that is not how queues work"}],"note":"he is wrong"}`,
		target.ID)}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if len(res.Applied) != 1 {
		t.Fatalf("applied = %d", len(res.Applied))
	}
	if res.Applied[0].Skipped {
		t.Fatalf("action skipped: %s", res.Applied[0].Reason)
	}

	reply, err := st.PostByID(res.Applied[0].PostID)
	if err != nil {
		t.Fatalf("load reply: %v", err)
	}
	if reply.Kind != domain.PostReply || reply.ParentID != target.ID {
		t.Fatalf("reply = %+v", reply)
	}
	if reply.AuthorID != acct.ID {
		t.Fatalf("reply author = %s", reply.AuthorID)
	}
	if reply.Text == "" {
		t.Fatal("empty reply text")
	}

	parent, err := st.PostByID(target.ID)
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	if parent.ReplyCount != 1 {
		t.Fatalf("parent reply_count = %d, want 1", parent.ReplyCount)
	}

	memories, err := st.CountMemories(acct.ID)
	if err != nil {
		t.Fatalf("memories: %v", err)
	}
	if memories < 2 {
		t.Fatalf("memories = %d, want observation + action", memories)
	}

	if res.Usage.InputTokens != 1200 || res.Usage.OutputTokens != 60 {
		t.Fatalf("usage = %+v", res.Usage)
	}
	if fc.lastOpts.Stakes != llm.StakesHigh {
		t.Fatalf("stakes = %q, want high", fc.lastOpts.Stakes)
	}
	if !fc.lastReq.JSON {
		t.Fatal("decision request should ask for JSON")
	}
	if res.TokensEst <= 0 {
		t.Fatal("expected a token estimate")
	}
	if len(res.Perceived) == 0 || res.Digest == "" {
		t.Fatal("expected perception and digest")
	}
}

func TestRunTurnSurvivesGarbageOutput(t *testing.T) {
	_, d, fc, acct := testDeps(t)
	fc.responses = []string{"Sure! I would post something but I forgot the format."}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn should not fail on unparseable output: %v", err)
	}
	if res.Warning == "" {
		t.Fatal("expected a warning for unparseable output")
	}
	if len(res.Decision.Actions) != 1 || res.Decision.Actions[0].Type != domain.ActionDoNothing {
		t.Fatalf("decision = %+v", res.Decision)
	}
	for _, a := range res.Applied {
		if !a.Skipped {
			t.Fatal("nothing should have been applied")
		}
	}
}

func TestRunTurnDropsUnknownPostID(t *testing.T) {
	_, d, fc, acct := testDeps(t)
	fc.responses = []string{`{"mood":"eager","actions":[{"type":"CREATE_COMMENT","post_id":"p_does_not_exist","text":"hi"}]}`}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if len(res.Applied) != 1 || !res.Applied[0].Skipped {
		t.Fatalf("applied = %+v", res.Applied)
	}
	if !strings.Contains(res.Applied[0].Reason, "unknown post_id") {
		t.Fatalf("reason = %q", res.Applied[0].Reason)
	}
}

func TestRunTurnRefusesSelfReply(t *testing.T) {
	st, d, fc, acct := testDeps(t)

	own := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  acct.ID,
		Kind:      domain.PostPost,
		Text:      "my own thought",
		CreatedAt: time.Now(),
	}
	own.RootID = own.ID
	if err := st.CreatePost(own); err != nil {
		t.Fatalf("create own post: %v", err)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"talkative","actions":[{"type":"CREATE_COMMENT","post_id":%q,"text":"replying to myself"}]}`,
		own.ID)}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if !res.Applied[0].Skipped || !strings.Contains(res.Applied[0].Reason, "reply to self") {
		t.Fatalf("applied = %+v", res.Applied)
	}
	parent, _ := st.PostByID(own.ID)
	if parent.ReplyCount != 0 {
		t.Fatalf("self-reply incremented count to %d", parent.ReplyCount)
	}
}

func TestRunTurnCapsActions(t *testing.T) {
	st, d, fc, acct := testDeps(t)
	before, _ := st.CountPosts()

	fc.responses = []string{`{"mood":"chatty","actions":[
		{"type":"CREATE_POST","text":"one"},
		{"type":"CREATE_POST","text":"two"},
		{"type":"CREATE_POST","text":"three"},
		{"type":"CREATE_POST","text":"four"},
		{"type":"CREATE_POST","text":"five"}
	]}`}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if len(res.Applied) != 3 {
		t.Fatalf("applied = %d, want cap of 3", len(res.Applied))
	}
	after, _ := st.CountPosts()
	if after-before != 3 {
		t.Fatalf("posts delta = %d, want 3", after-before)
	}
}

func TestRunTurnLikeIsIdempotent(t *testing.T) {
	st, d, fc, acct := testDeps(t)
	target := otherPost(t, st, acct.ID)

	fc.responses = []string{fmt.Sprintf(`{"mood":"supportive","actions":[
		{"type":"LIKE_POST","post_id":%q},
		{"type":"LIKE_POST","post_id":%q}
	]}`, target.ID, target.ID)}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if res.Applied[0].Skipped {
		t.Fatalf("first like skipped: %s", res.Applied[0].Reason)
	}
	if !res.Applied[1].Skipped || !strings.Contains(res.Applied[1].Reason, "already liked") {
		t.Fatalf("second like = %+v", res.Applied[1])
	}
	parent, _ := st.PostByID(target.ID)
	if parent.LikeCount != 1 {
		t.Fatalf("like_count = %d", parent.LikeCount)
	}
}

func TestRunTurnFollowsTarget(t *testing.T) {
	st, d, fc, acct := testDeps(t)
	target := otherPost(t, st, acct.ID)

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"curious","actions":[{"type":"FOLLOW","target_id":%q}]}`, target.AuthorID)}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if res.Applied[0].Skipped {
		t.Fatalf("follow skipped: %s", res.Applied[0].Reason)
	}
	ok, err := st.IsFollowing(acct.ID, target.AuthorID)
	if err != nil || !ok {
		t.Fatalf("not following: ok=%v err=%v", ok, err)
	}
}

func TestRunTurnEmptyPostSkipped(t *testing.T) {
	_, d, fc, acct := testDeps(t)
	fc.responses = []string{`{"mood":"blank","actions":[{"type":"CREATE_POST","text":"   "}]}`}

	res, err := d.RunTurn(context.Background(), acct.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if !res.Applied[0].Skipped || !strings.Contains(res.Applied[0].Reason, "empty") {
		t.Fatalf("applied = %+v", res.Applied)
	}
}

func TestRunTurnPropagatesLLMError(t *testing.T) {
	_, d, fc, acct := testDeps(t)
	fc.errs = []error{errors.New("provider exploded")}

	if _, err := d.RunTurn(context.Background(), acct.ID); err == nil {
		t.Fatal("expected llm error to propagate")
	}
}

type spyEmbedder struct {
	mu          sync.Mutex
	calls       int
	sawCanceled bool
}

func (s *spyEmbedder) Embed(ctx context.Context, _ string) ([]float32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if ctx.Err() != nil {
		s.sawCanceled = true
	}
	return []float32{1}, nil
}

func TestRunTurnPropagatesCancellationToEmbeddings(t *testing.T) {
	_, d, _, acct := testDeps(t)
	spy := &spyEmbedder{}
	d.Embedder = spy

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := d.RunTurn(ctx, acct.ID); err != nil {
		t.Fatalf("turn: %v", err)
	}
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if spy.calls == 0 {
		t.Fatal("embedder was never called")
	}
	if !spy.sawCanceled {
		t.Fatal("embedding used a live context after cancellation")
	}
}

type blockingEmbedder struct {
	started chan struct{}
}

func (b *blockingEmbedder) Embed(ctx context.Context, _ string) ([]float32, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunTurnUnblocksOnCancel(t *testing.T) {
	_, d, _, acct := testDeps(t)
	emb := &blockingEmbedder{started: make(chan struct{}, 4)}
	d.Embedder = emb

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := d.RunTurn(ctx, acct.ID)
		done <- err
	}()

	select {
	case <-emb.started:
	case <-time.After(2 * time.Second):
		t.Fatal("embedder never started")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("turn: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RunTurn did not return after cancellation; embedding is not cancellable")
	}
}

func TestRunTurnWritesObservationMemory(t *testing.T) {
	st, d, _, acct := testDeps(t)
	if _, err := d.RunTurn(context.Background(), acct.ID); err != nil {
		t.Fatalf("turn: %v", err)
	}
	memories, err := st.MemoriesFor(acct.ID, 10)
	if err != nil {
		t.Fatalf("memories: %v", err)
	}
	if len(memories) == 0 {
		t.Fatal("no memories written")
	}
	if memories[0].Embedding == nil {
		t.Fatal("memory missing embedding")
	}
	if memories[0].Kind != domain.MemoryObservation {
		t.Fatalf("kind = %q", memories[0].Kind)
	}
}
