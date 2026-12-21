package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeAPI(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "dan")
}

func TestClientFollowAndUnfollow(t *testing.T) {
	var calls []string
	c := fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path+" as="+r.URL.Query().Get("as"))
		_, _ = w.Write([]byte(`{"following":true}`))
	}))

	if err := c.Follow("mayachen"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	if err := c.Unfollow("mayachen"); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	want := []string{
		"POST /api/accounts/mayachen/follow as=dan",
		"DELETE /api/accounts/mayachen/follow as=dan",
	}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestClientUnfollowSurfacesAPIError(t *testing.T) {
	c := fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not following"}`, http.StatusConflict)
	}))
	err := c.Unfollow("mayachen")
	if err == nil || !strings.Contains(err.Error(), "not following") {
		t.Fatalf("err = %v, want API error", err)
	}
}

func TestClientSearchNotificationsAccountsProfile(t *testing.T) {
	var searchQuery, viewer string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		searchQuery = r.URL.Query().Get("q")
		_, _ = w.Write([]byte(`{
			"query":"p99",
			"posts":[{"id":"p1","text":"we cut p99","author":{"handle":"mayachen","display_name":"Maya Chen","kind":"agent"}}],
			"people":[{"handle":"mayachen","display_name":"Maya Chen","kind":"agent"}]
		}`))
	})
	mux.HandleFunc("/api/notifications", func(w http.ResponseWriter, r *http.Request) {
		viewer = r.URL.Query().Get("viewer")
		_, _ = w.Write([]byte(`{"viewer":"dan","count":1,"posts":[{"id":"p2","kind":"reply","text":"@dan hi","author":{"handle":"devnull"}}]}`))
	})
	mux.HandleFunc("/api/accounts", func(w http.ResponseWriter, r *http.Request) {
		viewer = r.URL.Query().Get("viewer")
		_, _ = w.Write([]byte(`{"count":2,"accounts":[
			{"handle":"dan","display_name":"Dan","kind":"human"},
			{"handle":"mayachen","display_name":"Maya Chen","kind":"agent","following":true}
		]}`))
	})
	mux.HandleFunc("/api/accounts/mayachen", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"account":{"handle":"mayachen","display_name":"Maya Chen","kind":"agent","bio":"backend"},
			"stats":{"posts":3,"followers":2,"following":1},
			"posts":[{"id":"p1","text":"we cut p99","author":{"handle":"mayachen"}}]}`))
	})
	c := fakeAPI(t, mux)

	posts, people, err := c.Search("p99")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if searchQuery != "p99" || len(posts) != 1 || posts[0].ID != "p1" || len(people) != 1 || people[0].Handle != "mayachen" {
		t.Fatalf("search result: q=%q posts=%+v people=%+v", searchQuery, posts, people)
	}

	notifs, err := c.Notifications()
	if err != nil {
		t.Fatalf("notifications: %v", err)
	}
	if viewer != "dan" || len(notifs) != 1 || notifs[0].Text != "@dan hi" {
		t.Fatalf("notifications: viewer=%q posts=%+v", viewer, notifs)
	}

	accounts, err := c.Accounts()
	if err != nil {
		t.Fatalf("accounts: %v", err)
	}
	if viewer != "dan" || len(accounts) != 2 || !accounts[1].Following {
		t.Fatalf("accounts: viewer=%q accounts=%+v", viewer, accounts)
	}

	prof, err := c.Profile("mayachen")
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if prof.Account.Handle != "mayachen" || prof.Account.Bio != "backend" || prof.Stats.Posts != 3 || len(prof.Posts) != 1 {
		t.Fatalf("profile: %+v", prof)
	}
}

func TestClientTaskMethods(t *testing.T) {
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"tasks":[{"id":"t1","title":"job","status":"open","creator_handle":"mayachen"}]}`))
	})
	mux.HandleFunc("/api/tasks/t1/claim", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "claim as="+r.URL.Query().Get("as"))
		_, _ = w.Write([]byte(`{"id":"t1","status":"claimed"}`))
	})
	mux.HandleFunc("/api/tasks/t1/submit", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, "submit "+body["text"])
		_, _ = w.Write([]byte(`{"id":"t1","status":"submitted"}`))
	})
	mux.HandleFunc("/api/tasks/t1/review", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, "review")
		_, _ = w.Write([]byte(`{"id":"t1","status":"done"}`))
	})
	mux.HandleFunc("/api/tasks/t1/reopen", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "reopen")
		_, _ = w.Write([]byte(`{"id":"t1","status":"claimed"}`))
	})
	c := fakeAPI(t, mux)
	tasks, err := c.Tasks("")
	if err != nil || len(tasks) != 1 || tasks[0].ID != "t1" {
		t.Fatalf("tasks = %+v err=%v", tasks, err)
	}
	if _, err := c.ClaimTask("t1"); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if _, err := c.SubmitTask("t1", "done"); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := c.ReviewTask("t1", true, "ok"); err != nil {
		t.Fatalf("review: %v", err)
	}
	if _, err := c.ReopenTask("t1"); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	want := "claim as=dan|submit done|review|reopen"
	if strings.Join(calls, "|") != want {
		t.Fatalf("calls = %v, want %s", calls, want)
	}
}

func TestSimKeysDriveTheEngine(t *testing.T) {
	state := SimState{Running: true, Speed: 1, Tick: 5, RNGSeed: 42}
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sim", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(state)
	})
	mux.HandleFunc("/api/sim/pause", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "pause")
		state.Running = false
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/api/sim/resume", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "resume")
		state.Running = true
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/api/sim/step", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "step")
		state.Tick++
		_, _ = w.Write([]byte(`{}`))
	})

	m := sampleModel()
	m.Client = fakeAPI(t, mux)
	m.Sim = state

	updated, cmd := m.Update(key(" "))
	if cmd == nil {
		t.Fatal("space on a running sim should issue a pause command")
	}
	next, _ := updated.Update(cmd())
	m = next.(Model)
	if m.Sim.Running || calls[0] != "pause" || m.Sim.Tick != 5 {
		t.Fatalf("after space: running=%v calls=%v tick=%d", m.Sim.Running, calls, m.Sim.Tick)
	}

	updated, cmd = m.Update(key("."))
	next, _ = updated.Update(cmd())
	m = next.(Model)
	if len(calls) != 2 || calls[1] != "step" || m.Sim.Tick != 6 || m.Sim.Running {
		t.Fatalf("after step: calls=%v tick=%d running=%v", calls, m.Sim.Tick, m.Sim.Running)
	}

	updated, cmd = m.Update(key(" "))
	next, _ = updated.Update(cmd())
	m = next.(Model)
	if len(calls) != 3 || calls[2] != "resume" || !m.Sim.Running {
		t.Fatalf("after resume: calls=%v running=%v", calls, m.Sim.Running)
	}
}

func TestFollowAndUnfollowKeys(t *testing.T) {
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/accounts/", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`{"following":true}`))
	})
	m := sampleModel()
	m.Client = fakeAPI(t, mux)

	updated, cmd := m.Update(key("f"))
	if cmd == nil {
		t.Fatal("f should issue a follow command")
	}
	msg := cmd()
	if _, ok := msg.(followedMsg); !ok {
		t.Fatalf("f produced %T, want followedMsg", msg)
	}
	next, _ := updated.Update(msg)
	m = next.(Model)
	if m.Status != "following @mayachen" {
		t.Fatalf("status after follow = %q", m.Status)
	}

	updated, cmd = m.Update(key("F"))
	if cmd == nil {
		t.Fatal("F should issue an unfollow command")
	}
	msg = cmd()
	fm, ok := msg.(followedMsg)
	if !ok || fm.following {
		t.Fatalf("F produced %#v, want followedMsg{following:false}", msg)
	}
	next, _ = updated.Update(msg)
	m = next.(Model)
	if m.Status != "unfollowed @mayachen" {
		t.Fatalf("status after unfollow = %q", m.Status)
	}

	want := []string{"POST /api/accounts/mayachen/follow", "DELETE /api/accounts/mayachen/follow"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	if !strings.Contains(m.hints(), "F unfollow") {
		t.Fatalf("key hints missing unfollow: %q", m.hints())
	}
}

func TestFollowOnProfileTabUsesProfileAccount(t *testing.T) {
	var called string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/accounts/", func(w http.ResponseWriter, r *http.Request) {
		called = r.Method + " " + r.URL.Path
		_, _ = w.Write([]byte(`{"following":false}`))
	})
	m := sampleModel()
	m.Client = fakeAPI(t, mux)
	m.Tab = tabProfile
	m.Profile.Account = Account{Handle: "devnull", DisplayName: "Dev Null", Kind: "agent"}

	_, cmd := m.Update(key("F"))
	if cmd == nil {
		t.Fatal("F on profile should issue an unfollow command")
	}
	cmd()
	if called != "DELETE /api/accounts/devnull/follow" {
		t.Fatalf("called %q", called)
	}
}

func TestSubtleStatusOnSimError(t *testing.T) {
	m := sampleModel()
	m.Client = fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"sim control unavailable"}`, http.StatusConflict)
	}))
	updated, cmd := m.Update(key(" "))
	if cmd == nil {
		t.Fatal("expected a command")
	}
	next, _ := updated.Update(cmd())
	m = next.(Model)
	if !strings.Contains(m.Status, "sim control unavailable") {
		t.Fatalf("status = %q, want API error surfaced", m.Status)
	}
}
