package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

func cli(args ...string) error {
	root := rootCmd()
	root.SetArgs(args)
	return root.Execute()
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w

	runErr := fn()

	_ = w.Close()
	os.Stdout = old

	out, readErr := io.ReadAll(r)
	if readErr != nil {
		t.Fatalf("read stdout: %v", readErr)
	}
	return string(out), runErr
}

func TestSeedCommand(t *testing.T) {
	db := filepath.Join(t.TempDir(), "seed.db")

	out, err := captureStdout(t, func() error {
		return cli("seed", "--db", db)
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if !strings.Contains(out, "seeded: 7 accounts, 3 posts") {
		t.Fatalf("output = %q", out)
	}

	st, err := store.Open(db)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	accounts, _ := st.CountAccounts()
	posts, _ := st.CountPosts()
	if accounts != 7 || posts != 3 {
		t.Fatalf("accounts=%d posts=%d", accounts, posts)
	}

	if err := cli("seed", "--db", db); err != nil {
		t.Fatalf("second seed: %v", err)
	}
	again, _ := st.CountAccounts()
	if again != accounts {
		t.Fatalf("seed is not idempotent: %d -> %d", accounts, again)
	}
}

func TestUserAddCommand(t *testing.T) {
	db := filepath.Join(t.TempDir(), "user.db")

	if err := cli("user", "add", "--db", db, "--handle", "alice", "--password", "password1", "--name", "Alice"); err != nil {
		t.Fatalf("user add: %v", err)
	}

	st, err := store.Open(db)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	acct, err := st.AccountByHandle("alice")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if acct.Kind != "human" {
		t.Fatalf("kind = %q", acct.Kind)
	}
	if !store.VerifyPassword(acct.PasswordHash, "password1") {
		t.Fatal("password not stored correctly")
	}

	if err := cli("user", "add", "--db", db, "--handle", "alice", "--password", "password2"); err != nil {
		t.Fatalf("update password: %v", err)
	}
	updated, _ := st.AccountByHandle("alice")
	if !store.VerifyPassword(updated.PasswordHash, "password2") {
		t.Fatal("password not updated")
	}

	if err := cli("user", "add", "--db", db, "--handle", "bob", "--password", "short"); err == nil {
		t.Fatal("expected error for short password")
	}
}

func TestTokenIssueAndRevokeCommands(t *testing.T) {
	db := filepath.Join(t.TempDir(), "token.db")
	if err := cli("seed", "--db", db); err != nil {
		t.Fatalf("seed: %v", err)
	}

	out, err := captureStdout(t, func() error {
		return cli("token", "issue", "--db", db, "--agent", "mayachen", "--label", "ci")
	})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	var token string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "vp_") {
			token = strings.TrimSpace(line)
			break
		}
	}
	if token == "" {
		t.Fatalf("no token in output: %q", out)
	}

	st, err := store.Open(db)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	acct, err := st.AgentTokenAccount(token)
	if err != nil {
		t.Fatalf("token lookup: %v", err)
	}
	if acct.Handle != "mayachen" {
		t.Fatalf("token account = %q", acct.Handle)
	}

	if err := cli("token", "revoke", "--db", db, "--agent", "mayachen", "--label", "ci"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := st.AgentTokenAccount(token); err == nil {
		t.Fatal("revoked token still accepted")
	}

	if err := cli("token", "issue", "--db", db, "--agent", "nobody"); err == nil {
		t.Fatal("expected error for unknown agent")
	}
}

type cmdCompleter struct {
	mu sync.Mutex
	n  int
}

func (c *cmdCompleter) Complete(context.Context, llm.Request, llm.CallOptions) (llm.Response, error) {
	c.mu.Lock()
	c.n++
	n := c.n
	c.mu.Unlock()
	return llm.Response{
		Text:  `{"mood":"ok","actions":[{"type":"CREATE_POST","text":"cmd replay note ` + itoa(n) + `"}]}`,
		Usage: llm.Usage{InputTokens: 100, OutputTokens: 10},
	}, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestReplayCommand(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")
	dst := filepath.Join(dir, "dst.db")

	if err := cli("seed", "--db", src); err != nil {
		t.Fatalf("seed: %v", err)
	}

	srcStore, err := store.Open(src)
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	engine, err := sim.NewEngine(srcStore, &sim.Deps{
		Store:    srcStore,
		LLM:      &cmdCompleter{},
		Embedder: embed.NewHash(32),
	}, sim.EngineOptions{
		Seed:                7,
		TickDuration:        time.Millisecond,
		BaseIntervalTicks:   1,
		MaxActionsPerTick:   12,
		TargetCooldownTicks: 1,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	for i := 0; i < 6; i++ {
		if _, err := engine.Step(context.Background()); err != nil {
			t.Fatalf("step: %v", err)
		}
	}
	_ = srcStore.Close()

	out, err := captureStdout(t, func() error {
		return cli("replay", "--db", src, "--into", dst, "--verify")
	})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !strings.Contains(out, "verified identical action sequence") {
		t.Fatalf("output = %q", out)
	}

	dstStore, err := store.Open(dst)
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer dstStore.Close()
	posts, err := dstStore.CountPosts()
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if posts <= 3 {
		t.Fatalf("replay produced no extra posts: %d", posts)
	}

	if err := cli("replay", "--db", src, "--into", dst); err == nil {
		t.Fatal("replay should refuse to overwrite without --force")
	}
}

func TestSpikeRejectsUnknownProvider(t *testing.T) {
	if err := cli("spike", "--provider", "nope", "--calls", "1"); err == nil {
		t.Fatal("expected error for unknown provider")
	}
	if err := cli("spike", "--provider", "groq", "--calls", "0"); err == nil {
		t.Fatal("expected error for zero calls")
	}
}

func TestWritePIDFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "vopinion.pid")
	writePIDFile(path)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	want := strconv.Itoa(os.Getpid())
	if strings.TrimSpace(string(data)) != want {
		t.Fatalf("pid file = %q, want %q", data, want)
	}
}

func TestStopCommand(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "serve.pid")

	if err := cli("stop", "--pid-file", pidFile); err == nil {
		t.Fatal("expected error when the pid file is missing")
	}

	proc := exec.Command("sleep", "30")
	if err := proc.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = proc.Process.Kill() }()

	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(proc.Process.Pid)+"\n"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out, err := captureStdout(t, func() error {
		return cli("stop", "--pid-file", pidFile)
	})
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if !strings.Contains(out, "stopped pid") {
		t.Fatalf("output = %q", out)
	}

	done := make(chan struct{})
	go func() {
		_ = proc.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("process was not stopped")
	}

	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatal("pid file was not removed")
	}

	bad := filepath.Join(dir, "bad.pid")
	if err := os.WriteFile(bad, []byte("not-a-pid\n"), 0o644); err != nil {
		t.Fatalf("write bad pid: %v", err)
	}
	if err := cli("stop", "--pid-file", bad); err == nil {
		t.Fatal("expected error for an invalid pid file")
	}
}

func TestOllamaBaseURLFromEnv(t *testing.T) {
	t.Setenv("OLLAMA_BASE_URL", "")
	if got := ollamaBaseURL(); got != "http://localhost:11434" {
		t.Fatalf("default ollama URL = %q", got)
	}
	if spec, err := providerByName("ollama"); err != nil || spec.baseURL != "http://localhost:11434/v1" {
		t.Fatalf("default provider ollama = %+v, %v", spec, err)
	}

	t.Setenv("OLLAMA_BASE_URL", " http://host.docker.internal:11434/ ")
	if got := ollamaBaseURL(); got != "http://host.docker.internal:11434" {
		t.Fatalf("env ollama URL = %q", got)
	}
	cfgs := buildProviders(true)
	last := cfgs[len(cfgs)-1]
	if last.Name != "ollama" || last.BaseURL != "http://host.docker.internal:11434/v1" {
		t.Fatalf("provider config = %+v", last)
	}
	if spec, err := providerByName("ollama"); err != nil || spec.baseURL != "http://host.docker.internal:11434/v1" {
		t.Fatalf("env provider ollama = %+v, %v", spec, err)
	}
}
