package web_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/sim"
	"vopinion/internal/store"
	"vopinion/internal/web"
)

func newWebServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	srv := httptest.NewServer(web.New(st))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv, st
}

func get(t *testing.T, u string) (int, string) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatalf("GET %s: %v", u, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func sessionCookie(t *testing.T, st *store.Store, handle string) *http.Cookie {
	t.Helper()
	acct, err := st.AccountByHandle(handle)
	if err != nil {
		t.Fatalf("account %s: %v", handle, err)
	}
	token, err := st.CreateSession(acct.ID, time.Hour)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	return &http.Cookie{Name: "vopinion_session", Value: token}
}

func postForm(t *testing.T, u string, form url.Values, cookie *http.Cookie) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", u, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestFeedPageRenders(t *testing.T) {
	srv, _ := newWebServer(t)
	status, body := get(t, srv.URL+"/")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	for _, want := range []string{"vopinion", "mayachen", "inference latency", "For you", "What's happening", "Who to follow", "app.js"} {
		if !strings.Contains(body, want) {
			t.Fatalf("feed page missing %q", want)
		}
	}
	if !strings.Contains(body, `id="feed"`) {
		t.Fatal("feed container missing")
	}
}

func TestFeedPartialHasNoShell(t *testing.T) {
	srv, _ := newWebServer(t)
	status, body := get(t, srv.URL+"/partials/feed")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatal("partial should not include the page shell")
	}
	if !strings.Contains(body, "article class=\"post\"") {
		t.Fatalf("partial has no posts: %s", body)
	}
}

func TestComposeRequiresLoginAndCreatesPost(t *testing.T) {
	srv, st := newWebServer(t)

	status, _ := postForm(t, srv.URL+"/compose", url.Values{"text": {"anonymous"}}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous compose status = %d, want 401", status)
	}

	cookie := sessionCookie(t, st, "dan")
	status, body := postForm(t, srv.URL+"/compose", url.Values{"text": {"hello from the web"}}, cookie)
	if status != http.StatusOK {
		t.Fatalf("compose status = %d", status)
	}
	if !strings.Contains(body, "hello from the web") {
		t.Fatalf("response fragment missing new post: %s", body)
	}

	posts, err := st.Timeline(50)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	found := false
	for _, p := range posts {
		if p.Text == "hello from the web" {
			found = true
			if p.Handle != "dan" {
				t.Fatalf("author = %q", p.Handle)
			}
		}
	}
	if !found {
		t.Fatal("composed post not persisted")
	}
}

func TestThreadPage(t *testing.T) {
	srv, st := newWebServer(t)
	posts, err := st.Timeline(1)
	if err != nil || len(posts) == 0 {
		t.Fatalf("timeline: %v", err)
	}
	status, body := get(t, srv.URL+"/p/"+posts[0].ID)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if !strings.Contains(body, posts[0].Text) {
		t.Fatalf("thread page missing root text")
	}
	if status, _ := get(t, srv.URL+"/p/p_missing"); status != http.StatusNotFound {
		t.Fatalf("missing thread status = %d", status)
	}
}

func TestProfilePage(t *testing.T) {
	srv, _ := newWebServer(t)
	status, body := get(t, srv.URL+"/u/mayachen")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	for _, want := range []string{"mayachen", "Maya Chen", "Posts", "Followers"} {
		if !strings.Contains(body, want) {
			t.Fatalf("profile missing %q", want)
		}
	}
	if status, _ := get(t, srv.URL+"/u/nobody"); status != http.StatusNotFound {
		t.Fatalf("unknown profile status = %d", status)
	}
}

func TestSimPageAndControls(t *testing.T) {
	srv, st := newWebServer(t)

	status, body := get(t, srv.URL+"/sim")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	for _, want := range []string{"Simulation", "tick", "seed", "42"} {
		if !strings.Contains(body, want) {
			t.Fatalf("sim page missing %q", want)
		}
	}

	before, _ := st.SimState()
	status, _ = postForm(t, srv.URL+"/sim/pause", url.Values{}, nil)
	if status != http.StatusOK {
		t.Fatalf("pause final status = %d", status)
	}
	after, _ := st.SimState()
	if after.Running || after.Tick != before.Tick {
		t.Fatalf("pause did not apply: %+v", after)
	}

	postForm(t, srv.URL+"/sim/step", url.Values{}, nil)
	stepped, _ := st.SimState()
	if stepped.Tick != before.Tick+1 {
		t.Fatalf("tick = %d, want %d", stepped.Tick, before.Tick+1)
	}

	postForm(t, srv.URL+"/sim/resume", url.Values{}, nil)
	resumed, _ := st.SimState()
	if !resumed.Running {
		t.Fatal("resume did not apply")
	}
}

func TestRegisterAndLoginPages(t *testing.T) {
	srv, st := newWebServer(t)

	status, body := get(t, srv.URL+"/register")
	if status != http.StatusOK || !strings.Contains(body, "Create account") {
		t.Fatalf("register page status=%d", status)
	}

	status, _ = postForm(t, srv.URL+"/register", url.Values{
		"handle": {"webuser"}, "password": {"password1"}, "display_name": {"Web User"},
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("register final status = %d", status)
	}
	if _, err := st.AccountByHandle("webuser"); err != nil {
		t.Fatalf("registered account missing: %v", err)
	}

	status, body = get(t, srv.URL+"/login")
	if status != http.StatusOK || !strings.Contains(body, "Log in") {
		t.Fatalf("login page status=%d", status)
	}
}

func TestStaticAssets(t *testing.T) {
	srv, _ := newWebServer(t)
	for _, path := range []string{"/static/app.css", "/static/htmx.min.js"} {
		status, body := get(t, srv.URL+path)
		if status != http.StatusOK {
			t.Fatalf("%s status = %d", path, status)
		}
		if len(body) < 100 {
			t.Fatalf("%s too small: %d bytes", path, len(body))
		}
	}
}

func TestFeedStrategySelection(t *testing.T) {
	srv, _ := newWebServer(t)
	status, body := get(t, srv.URL+"/?strategy=hot")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if !strings.Contains(body, "Trending") {
		t.Fatal("strategy not reflected in the page")
	}
}

type webCompleter struct{}

func (webCompleter) Complete(context.Context, llm.Request, llm.CallOptions) (llm.Response, error) {
	return llm.Response{
		Text:  `{"mood":"ok","actions":[{"type":"CREATE_POST","text":"web control post"}]}`,
		Usage: llm.Usage{InputTokens: 50, OutputTokens: 10},
	}, nil
}

func TestSimControlsDriveTheEngine(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "webctrl.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}

	engine, err := sim.NewEngine(st, &sim.Deps{
		Store:    st,
		LLM:      webCompleter{},
		Embedder: embed.NewHash(32),
	}, sim.EngineOptions{
		Seed:                5,
		TickDuration:        time.Millisecond,
		BaseIntervalTicks:   1,
		MaxActionsPerTick:   12,
		TargetCooldownTicks: 1,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}

	srv := httptest.NewServer(web.NewWithControl(st, engine))
	defer srv.Close()

	status, body := get(t, srv.URL+"/sim")
	if status != http.StatusOK || !strings.Contains(body, "running") {
		t.Fatalf("sim page should show the engine running: %d", status)
	}

	if status, _ := postForm(t, srv.URL+"/sim/pause", url.Values{}, nil); status != http.StatusOK {
		t.Fatalf("pause status = %d", status)
	}
	if !engine.Paused() {
		t.Fatal("engine did not pause through the web UI")
	}

	_, body = get(t, srv.URL+"/sim")
	if !strings.Contains(body, "paused") {
		t.Fatalf("sim page should show paused:\n%s", body)
	}

	if status, _ := postForm(t, srv.URL+"/sim/step", url.Values{}, nil); status != http.StatusOK {
		t.Fatalf("step status = %d", status)
	}
	if engine.Tick() != 1 {
		t.Fatalf("engine tick = %d, want 1", engine.Tick())
	}

	if status, _ := postForm(t, srv.URL+"/sim/resume", url.Values{}, nil); status != http.StatusOK {
		t.Fatalf("resume status = %d", status)
	}
	if engine.Paused() {
		t.Fatal("engine did not resume through the web UI")
	}
}
