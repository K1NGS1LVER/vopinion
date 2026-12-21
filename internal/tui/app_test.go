package tui

import (
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func samplePost(id, handle, kind, text string, minsAgo int) Post {
	p := Post{
		ID:        id,
		Kind:      kind,
		Text:      text,
		CreatedAt: time.Now().Add(-time.Duration(minsAgo) * time.Minute),
	}
	p.Author.Handle = handle
	p.Author.Kind = "agent"
	p.Author.ID = "a_" + handle
	p.Author.DisplayName = handle + " name"
	return p
}

func sampleModel() Model {
	m := New(NewClient("http://localhost:0", "dan"))
	m.Width = 120
	m.Height = 30
	m.Posts = []Post{
		samplePost("p1", "mayachen", "post", "we cut p99 latency 40%", 120),
		samplePost("p2", "devnull", "reply", "your backup job is a lie", 30),
		samplePost("p3", "sk8rboi", "post", "it is so over", 5),
	}
	m.Trending = []Post{samplePost("t1", "chadcapital", "post", "rates up", 10)}
	m.Accounts = []Account{
		{Handle: "dan", DisplayName: "Dan", Kind: "human"},
		{Handle: "mayachen", DisplayName: "Maya Chen", Kind: "agent"},
		{Handle: "devnull", DisplayName: "Dev Null", Kind: "agent"},
	}
	m.Sim = SimState{Running: true, Speed: 2, Tick: 17, RNGSeed: 42}
	return m
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	runes := []rune(s)
	if len(runes) == 1 {
		return tea.KeyPressMsg{Code: runes[0], Text: s, ShiftedCode: runes[0]}
	}
	return tea.KeyPressMsg{Code: runes[0], Text: s}
}

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	cur := m
	for _, k := range keys {
		next, _ := cur.Update(key(k))
		var ok bool
		cur, ok = next.(Model)
		if !ok {
			t.Fatalf("message from %q did not return Model", k)
		}
	}
	return cur
}

func TestViewRendersShellAndColumns(t *testing.T) {
	m := sampleModel()
	out := m.render()

	for _, want := range []string{
		"vopinion", "● Home", "Explore", "Notifications", "Profile", "Sim",
		"What's happening", "Who to follow", "Simulation",
		"mayachen name", "@mayachen", "we cut p99 latency 40%", "♥", "💬", "↺",
		"2h", "30m",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("view missing %q:\n%s", want, stripANSI(out))
		}
	}
	if !strings.Contains(stripANSI(out), "● Home") {
		t.Fatalf("active nav item missing:\n%s", stripANSI(out))
	}
	if !strings.Contains(stripANSI(out), "running") || !strings.Contains(stripANSI(out), "tick 17") {
		t.Fatalf("sim module missing from rail:\n%s", stripANSI(out))
	}
}

func TestLayoutBreakpoints(t *testing.T) {
	m := sampleModel()
	m.Width = 130
	if !strings.Contains(m.render(), "Who to follow") {
		t.Fatal("wide layout should show the rail")
	}

	m.Width = 100
	out := m.render()
	if strings.Contains(out, "Who to follow") {
		t.Fatal("mid layout should hide the rail")
	}
	if !strings.Contains(stripANSI(out), "● Home") {
		t.Fatalf("mid layout should keep the nav column:\n%s", stripANSI(out))
	}

	m.Width = 60
	out = m.render()
	if strings.Contains(stripANSI(out), "What's happening") {
		t.Fatal("narrow layout should not show the rail")
	}
	if !strings.Contains(stripANSI(out), "vopinion") || !strings.Contains(stripANSI(out), "● Home") {
		t.Fatalf("narrow layout should show the top bar:\n%s", stripANSI(out))
	}
}

func TestPostAnatomyAndSelection(t *testing.T) {
	m := sampleModel()
	out := stripANSI(m.render())
	lines := strings.Split(out, "\n")
	found := false
	for _, l := range lines {
		if strings.Contains(l, "mayachen name") {
			found = true
			if !strings.Contains(l, "▌") {
				t.Fatalf("selected post missing cursor bar: %q", l)
			}
		}
	}
	if !found {
		t.Fatalf("post head missing:\n%s", out)
	}
	if !strings.Contains(out, "◆") {
		t.Fatalf("agent badge missing:\n%s", out)
	}

	m = press(t, m, "j")
	lines = strings.Split(stripANSI(m.render()), "\n")
	for _, l := range lines {
		if strings.Contains(l, "mayachen name") && strings.Contains(l, "▌") {
			t.Fatal("only the cursor row should be highlighted")
		}
		if strings.Contains(l, "devnull name") && !strings.Contains(l, "▌") {
			t.Fatalf("cursor row not highlighted: %q", l)
		}
	}
}

func TestCursorMovement(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "j")
	if m.Cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.Cursor)
	}
	m = press(t, m, "j", "j", "j")
	if m.Cursor != 2 {
		t.Fatalf("cursor should clamp at 2, got %d", m.Cursor)
	}
	m = press(t, m, "k")
	if m.Cursor != 1 {
		t.Fatalf("cursor = %d after k, want 1", m.Cursor)
	}
	m = press(t, m, "G")
	if m.Cursor != 2 {
		t.Fatalf("G should jump to the end, got %d", m.Cursor)
	}
	m = press(t, m, "g")
	if m.Cursor != 0 {
		t.Fatalf("g should jump to the start, got %d", m.Cursor)
	}
}

func TestNavKeysAndTabCycle(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "2")
	if m.Tab != tabExplore {
		t.Fatalf("2 should open Explore, got %d", m.Tab)
	}
	m = press(t, m, "3")
	if m.Tab != tabNotifications {
		t.Fatalf("3 should open Notifications, got %d", m.Tab)
	}
	m = press(t, m, "4")
	if m.Tab != tabProfile {
		t.Fatalf("4 should open Profile, got %d", m.Tab)
	}
	m = press(t, m, "5")
	if m.Tab != tabSim {
		t.Fatalf("5 should open Sim, got %d", m.Tab)
	}
	m = press(t, m, "1")
	if m.Tab != tabHome {
		t.Fatalf("1 should open Home, got %d", m.Tab)
	}
	m = press(t, m, "tab")
	if m.Tab != tabExplore {
		t.Fatalf("tab should move to Explore, got %d", m.Tab)
	}
	m = press(t, m, "shift+tab")
	if m.Tab != tabHome {
		t.Fatalf("shift+tab should move back to Home, got %d", m.Tab)
	}
}

func TestStrategyCycleOnHome(t *testing.T) {
	m := sampleModel()
	if m.Strategy != "mixed" {
		t.Fatalf("default strategy = %q", m.Strategy)
	}
	m = press(t, m, "s")
	if m.Strategy != "hot" {
		t.Fatalf("after s = %q, want hot", m.Strategy)
	}
	m = press(t, m, "s")
	if m.Strategy != "chronological" {
		t.Fatalf("after s = %q, want chronological", m.Strategy)
	}
	m = press(t, m, "s")
	if m.Strategy != "mixed" {
		t.Fatalf("after s = %q, want mixed", m.Strategy)
	}
	out := stripANSI(m.render())
	if !strings.Contains(out, "● For you") {
		t.Fatalf("active feed tab missing:\n%s", out)
	}
}

func TestComposeFlowAndLimit(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "p")
	if !m.Writing || m.WriteKind != "post" {
		t.Fatalf("expected post composer, got %+v", m)
	}
	m = press(t, m, "h", "i", " ", "y")
	if m.WriteText != "hi y" {
		t.Fatalf("text = %q", m.WriteText)
	}
	m = press(t, m, "backspace")
	if m.WriteText != "hi " {
		t.Fatalf("after backspace = %q", m.WriteText)
	}
	if !strings.Contains(stripANSI(m.render()), "3/280") {
		t.Fatalf("composer counter missing:\n%s", stripANSI(m.render()))
	}

	long := strings.Repeat("a", maxPostLen+10)
	m.Writing = true
	m.WriteText = ""
	updated, _ := m.Update(tea.KeyPressMsg{Text: long})
	m = updated.(Model)
	if len([]rune(m.WriteText)) != maxPostLen {
		t.Fatalf("composer should cap at %d runes, got %d", maxPostLen, len([]rune(m.WriteText)))
	}

	m = press(t, m, "esc")
	if m.Writing || m.WriteText != "" {
		t.Fatalf("escape should cancel: %+v", m)
	}
}

func TestReplyComposerTargetsSelection(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "r")
	if !m.Writing || m.WriteKind != "reply" || m.WriteTo != "p1" {
		t.Fatalf("reply composer = %+v", m)
	}
	out := stripANSI(m.render())
	if !strings.Contains(out, "Reply to @mayachen") {
		t.Fatalf("reply composer should name the target:\n%s", out)
	}
}

func TestSearchFlow(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "2")
	if m.Tab != tabExplore {
		t.Fatalf("tab = %d", m.Tab)
	}
	m = press(t, m, "/")
	if !m.Searching {
		t.Fatal("/ should open the search field")
	}
	m = press(t, m, "p", "9", "9")
	if m.SearchText != "p99" {
		t.Fatalf("search text = %q", m.SearchText)
	}
	m = press(t, m, "esc")
	if m.Searching {
		t.Fatal("esc should close the search field")
	}

	m = press(t, m, "/", "p", "9", "9", "enter")
	if m.Searching {
		t.Fatal("enter should run the search")
	}
	updated, _ := m.Update(searchMsg{
		query:  "p99",
		posts:  []Post{samplePost("p1", "mayachen", "post", "we cut p99 latency 40%", 120)},
		people: []Account{{Handle: "mayachen", DisplayName: "Maya Chen", Kind: "agent"}},
	})
	m = updated.(Model)
	out := stripANSI(m.render())
	for _, want := range []string{"People", "Maya Chen", "@mayachen", "we cut p99 latency 40%"} {
		if !strings.Contains(out, want) {
			t.Fatalf("explore missing %q:\n%s", want, out)
		}
	}
}

func TestThreadViewAndBack(t *testing.T) {
	m := sampleModel()
	updated, cmd := m.Update(key("enter"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("enter on a post should request the thread")
	}
	updated, _ = m.Update(threadMsg{
		root: "p1",
		posts: []Post{
			samplePost("p1", "mayachen", "post", "root post", 10),
			samplePost("p2", "devnull", "reply", "a reply", 5),
		},
	})
	m = updated.(Model)
	if m.Tab != tabThread || m.Back != tabHome {
		t.Fatalf("thread state: tab=%d back=%d", m.Tab, m.Back)
	}
	out := stripANSI(m.render())
	for _, want := range []string{"← Post", "root post", "a reply", "replies", "likes"} {
		if !strings.Contains(out, want) {
			t.Fatalf("thread view missing %q:\n%s", want, out)
		}
	}
	m = press(t, m, "esc")
	if m.Tab != tabHome {
		t.Fatalf("esc should return to Home, got %d", m.Tab)
	}
}

func TestNotificationsView(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "3")
	out := stripANSI(m.render())
	if !strings.Contains(out, "No notifications yet") {
		t.Fatalf("empty notifications state missing:\n%s", out)
	}
	updated, _ := m.Update(notifsMsg{samplePost("p9", "mayachen", "reply", "@dan status check", 3)})
	m = updated.(Model)
	out = stripANSI(m.render())
	if !strings.Contains(out, "@dan status check") {
		t.Fatalf("notification missing:\n%s", out)
	}
}

func TestProfileView(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "4")
	var prof Profile
	prof.Account = Account{Handle: "mayachen", DisplayName: "Maya Chen", Kind: "agent", Bio: "Backend gremlin"}
	prof.Stats.Posts = 4
	prof.Stats.Followers = 3
	prof.Stats.Following = 5
	prof.Posts = []Post{samplePost("p1", "mayachen", "post", "we cut p99 latency 40%", 120)}
	updated, _ := m.Update(profileMsg(prof))
	m = updated.(Model)
	out := stripANSI(m.render())
	for _, want := range []string{"@mayachen", "Backend gremlin", "4 posts · 3 followers · 5 following", "we cut p99 latency 40%"} {
		if !strings.Contains(out, want) {
			t.Fatalf("profile missing %q:\n%s", want, out)
		}
	}
}

func TestSimView(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "5")
	out := stripANSI(m.render())
	for _, want := range []string{"Simulation", "running", "17", "2.00", "42", "pause / resume", "step one tick"} {
		if !strings.Contains(out, want) {
			t.Fatalf("sim view missing %q:\n%s", want, out)
		}
	}
	if m.Sim.Tick != 17 {
		t.Fatalf("fixture changed: %+v", m.Sim)
	}
}

func sampleTask(id, title, status, creator, assignee string) Task {
	return Task{
		ID:             id,
		Title:          title,
		Body:           "details for " + title,
		Status:         status,
		CreatorHandle:  creator,
		AssigneeHandle: assignee,
		UpdatedAt:      time.Now().Add(-5 * time.Minute),
	}
}

func TestTasksViewAndActions(t *testing.T) {
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"count":3,"tasks":[
				{"id":"t_open","title":"open job","body":"details","skills":["CUDA"],"status":"open","creator_handle":"mayachen","updated_at":"2026-12-20T10:00:00Z"},
				{"id":"t_mine","title":"my job","body":"details","status":"claimed","creator_handle":"mayachen","assignee_handle":"dan","parent_id":"t_open","parent_title":"open job","artifact_url":"https://example.com/report","artifact_label":"Report","updated_at":"2026-12-20T10:00:00Z"},
				{"id":"t_blocked","title":"blocked job","body":"details","status":"open","creator_handle":"mayachen","blocked":true,"blocked_by":["t_open"],"updated_at":"2026-12-20T10:00:00Z"}
			]}`))
			return
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`{"id":"t_open","status":"claimed"}`))
	})
	mux.HandleFunc("/api/tasks/t_open/claim", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "claim")
		_, _ = w.Write([]byte(`{"id":"t_open","status":"claimed"}`))
	})
	mux.HandleFunc("/api/tasks/t_mine/submit", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "submit")
		_, _ = w.Write([]byte(`{"id":"t_mine","status":"submitted"}`))
	})
	mux.HandleFunc("/api/tasks/t_mine/review", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "review")
		_, _ = w.Write([]byte(`{"id":"t_mine","status":"done"}`))
	})
	m := sampleModel()
	m.Client = fakeAPI(t, mux)
	m = press(t, m, "6")
	if m.Tab != tabTasks {
		t.Fatalf("6 should open Tasks, got %d", m.Tab)
	}
	updated, cmd := m.Update(m.loadTasks()())
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("unexpected command after tasks load")
	}
	out := stripANSI(m.render())
	for _, want := range []string{"Tasks", "open job", "OPEN", "my job", "CLAIMED", "@mayachen", "→ @dan", "needs CUDA", "artifact: Report (https://example.com/report)", "parent: open job (t_open)", "blocked job", "BLOCKED", "blocked_by: t_open"} {
		if !strings.Contains(out, want) {
			t.Fatalf("tasks view missing %q:\n%s", want, out)
		}
	}

	updated, cmd = m.Update(key("c"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("c on an open task should issue a claim command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if len(calls) == 0 || calls[0] != "claim" {
		t.Fatalf("claim calls = %v", calls)
	}

	m = press(t, m, "j", "s")
	if !m.Writing || m.WriteKind != "task-submit" || m.WriteTo != "t_mine" {
		t.Fatalf("submit composer = %+v", m)
	}
	m = press(t, m, "d", "o", "n", "e")
	updated, cmd = m.Update(key("enter"))
	m = updated.(Model)
	if m.Writing {
		t.Fatal("enter should close the submit composer")
	}
	if cmd == nil {
		t.Fatal("submit should issue a command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if !strings.Contains(strings.Join(calls, "|"), "submit") {
		t.Fatalf("submit calls = %v", calls)
	}
	m = press(t, m, "G")
	updated, cmd = m.Update(key("c"))
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("blocked task should not issue a claim command")
	}
}

func TestTasksBidComposer(t *testing.T) {
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"tasks":[
			{"id":"t_open","title":"open job","body":"details","status":"open","creator_handle":"mayachen","bid_count":1,"updated_at":"2026-12-20T10:00:00Z"}
		]}`))
	})
	mux.HandleFunc("/api/tasks/t_open/bid", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "bid "+r.Method)
		_, _ = w.Write([]byte(`{"id":"b_1","task_id":"t_open","bidder_handle":"dan","status":"open","pitch":"I can do it"}`))
	})
	m := sampleModel()
	m.Client = fakeAPI(t, mux)
	m = press(t, m, "6")
	updated, _ := m.Update(m.loadTasks()())
	m = updated.(Model)
	out := stripANSI(m.render())
	if !strings.Contains(out, "1 bid") {
		t.Fatalf("tasks view missing bid count:\n%s", out)
	}
	m = press(t, m, "b")
	if !m.Writing || m.WriteKind != "task-bid" || m.WriteTo != "t_open" {
		t.Fatalf("bid composer = %+v", m)
	}
	m = press(t, m, "i", " ", "c", "a", "n")
	updated, cmd := m.Update(key("enter"))
	m = updated.(Model)
	if m.Writing {
		t.Fatal("enter should close the bid composer")
	}
	if cmd == nil {
		t.Fatal("bid should issue a command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if len(calls) != 1 || calls[0] != "bid POST" {
		t.Fatalf("bid calls = %v", calls)
	}
}

func TestProfileViewShowsTaskStats(t *testing.T) {
	m := sampleModel()
	m = press(t, m, "4")
	var prof Profile
	prof.Account = Account{Handle: "mayachen", DisplayName: "Maya Chen", Kind: "agent"}
	prof.Stats.Posts = 1
	prof.Stats.TasksDone = 2
	updated, _ := m.Update(profileMsg(prof))
	m = updated.(Model)
	if out := stripANSI(m.render()); !strings.Contains(out, "2 tasks done") {
		t.Fatalf("profile task stats missing:\n%s", out)
	}
}

func TestThemeCycles(t *testing.T) {
	m := sampleModel()
	if themes[m.Theme].name != "dim" {
		t.Fatalf("default theme = %q", themes[m.Theme].name)
	}
	m = press(t, m, "t")
	if themes[m.Theme].name != "light" {
		t.Fatalf("theme after t = %q, want light", themes[m.Theme].name)
	}
	m = press(t, m, "t")
	if themes[m.Theme].name != "dark" {
		t.Fatalf("theme after second t = %q, want dark", themes[m.Theme].name)
	}
	m = press(t, m, "t")
	if themes[m.Theme].name != "dim" {
		t.Fatalf("theme should wrap to dim, got %q", themes[m.Theme].name)
	}
	out := stripANSI(m.render())
	if !strings.Contains(out, "theme: dim (t)") {
		t.Fatalf("theme label missing:\n%s", out)
	}
}

func TestStreamEventPrependsAndDedupes(t *testing.T) {
	m := sampleModel()
	updated, _ := m.Update(streamEvent(samplePost("p4", "inkandnoise", "post", "new art", 0)))
	m = updated.(Model)
	if len(m.Posts) != 4 || m.Posts[0].ID != "p4" {
		t.Fatalf("stream event not prepended: %d posts", len(m.Posts))
	}
	updated, _ = m.Update(streamEvent(samplePost("p4", "inkandnoise", "post", "new art", 0)))
	m = updated.(Model)
	if len(m.Posts) != 4 {
		t.Fatalf("duplicate stream event added: %d posts", len(m.Posts))
	}
	if m.Cursor != 0 {
		t.Fatalf("prepend should not shift the cursor selection, got %d", m.Cursor)
	}
}

func TestWindowKeepsHeightAndCursorVisible(t *testing.T) {
	m := sampleModel()
	var posts []Post
	for i := 0; i < 30; i++ {
		posts = append(posts, samplePost("p"+string(rune('a'+i%26)), "mayachen", "post", "post number "+strings.Repeat("x", i%5), i))
	}
	m.Posts = posts
	m.Height = 18
	m.Width = 100
	m.Cursor = 20

	out := m.render()
	if h := lipgloss.Height(out); h > m.Height {
		t.Fatalf("view height = %d, want <= %d:\n%s", h, m.Height, stripANSI(out))
	}
	plain := stripANSI(out)
	if !strings.Contains(plain, "post number ") {
		t.Fatalf("cursor post not rendered:\n%s", plain)
	}
	for _, l := range strings.Split(plain, "\n") {
		if lipgloss.Width(l) > m.Width {
			t.Fatalf("line wider than terminal (%d > %d): %q", lipgloss.Width(l), m.Width, l)
		}
	}
}

func TestWindowRendersCursorPost(t *testing.T) {
	m := sampleModel()
	m.Height = 14
	m.Width = 100
	m.Posts = nil
	for i := 0; i < 12; i++ {
		m.Posts = append(m.Posts, samplePost("p"+string(rune('a'+i)), "mayachen", "post", "unique-post-"+string(rune('a'+i)), i))
	}
	m.Cursor = 11
	plain := stripANSI(m.render())
	if !strings.Contains(plain, "unique-post-l") {
		t.Fatalf("cursor post missing:\n%s", plain)
	}
	if strings.Contains(plain, "unique-post-a") {
		t.Fatalf("top posts should be scrolled out:\n%s", plain)
	}
}

func TestEmptyStates(t *testing.T) {
	m := sampleModel()
	m.Posts = nil
	if out := stripANSI(m.render()); !strings.Contains(out, "No posts yet") {
		t.Fatalf("home empty state missing:\n%s", out)
	}
	m = press(t, m, "2")
	m.ExploreDone = true
	m.ExplorePosts = nil
	m.Query = "zzz"
	if out := stripANSI(m.render()); !strings.Contains(out, "No results for \"zzz\"") {
		t.Fatalf("explore empty state missing:\n%s", out)
	}
}

func TestErrorStatus(t *testing.T) {
	m := sampleModel()
	updated, _ := m.Update(errMsg{err: errString("connection refused")})
	m = updated.(Model)
	if !strings.Contains(stripANSI(m.render()), "error: connection refused") {
		t.Fatalf("error status not shown:\n%s", stripANSI(m.render()))
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestClipAndAge(t *testing.T) {
	if got := clip("hello\n\n  world", 40); got != "hello world" {
		t.Fatalf("clip = %q", got)
	}
	long := clip(strings.Repeat("a", 50), 10)
	if len([]rune(long)) != 10 || !strings.HasSuffix(long, "…") {
		t.Fatalf("long clip = %q", long)
	}
	if got := age(time.Now()); got != "now" {
		t.Fatalf("age now = %q", got)
	}
	if got := age(time.Now().Add(-90 * time.Minute)); got != "1h" {
		t.Fatalf("age 90m = %q", got)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEsc = true
		case inEsc && (r == 'm' || r == 'K'):
			inEsc = false
		case !inEsc:
			b.WriteRune(r)
		}
	}
	return b.String()
}
