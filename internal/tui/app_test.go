package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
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
	return p
}

func sampleModel() Model {
	m := New(NewClient("http://localhost:0", "dan"))
	m.Posts = []Post{
		samplePost("p1", "mayachen", "post", "we cut p99 latency 40%", 120),
		samplePost("p2", "devnull", "reply", "your backup job is a lie", 30),
		samplePost("p3", "sk8rboi", "post", "it is so over", 5),
	}
	return m
}

func key(s string) tea.KeyMsg {
	if s == " " {
		return tea.KeyMsg{Type: tea.KeySpace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestViewRendersFeed(t *testing.T) {
	m := sampleModel()
	out := m.View()

	for _, want := range []string{
		"vopinion @dan", "[Home]", "Thread", "Sim",
		"@mayachen", "we cut p99 latency 40%", "♥", "💬",
		"@devnull", "reply",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "  @mayachen") && !strings.Contains(out, "> @mayachen") {
		t.Fatalf("cursor marker missing:\n%s", out)
	}
}

func TestUpdateMovesCursor(t *testing.T) {
	m := sampleModel()

	updated, _ := m.Update(key("j"))
	m = updated.(Model)
	if m.Cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.Cursor)
	}

	updated, _ = m.Update(key("j"))
	m = updated.(Model)
	updated, _ = m.Update(key("j"))
	m = updated.(Model)
	if m.Cursor != 2 {
		t.Fatalf("cursor should clamp at 2, got %d", m.Cursor)
	}

	updated, _ = m.Update(key("k"))
	m = updated.(Model)
	if m.Cursor != 1 {
		t.Fatalf("cursor = %d after k, want 1", m.Cursor)
	}

	updated, _ = m.Update(key("G"))
	m = updated.(Model)
	if m.Cursor != 2 {
		t.Fatalf("G should jump to the end, got %d", m.Cursor)
	}
	updated, _ = m.Update(key("g"))
	m = updated.(Model)
	if m.Cursor != 0 {
		t.Fatalf("g should jump to the start, got %d", m.Cursor)
	}
}

func TestUpdateSwitchesTabs(t *testing.T) {
	m := sampleModel()
	for want := 1; want <= 2; want++ {
		updated, _ := m.Update(key("tab"))
		m = updated.(Model)
		if m.Tab != want {
			t.Fatalf("tab = %d, want %d", m.Tab, want)
		}
	}
	updated, _ := m.Update(key("tab"))
	m = updated.(Model)
	if m.Tab != tabHome {
		t.Fatalf("tab should wrap, got %d", m.Tab)
	}
}

func TestComposeFlow(t *testing.T) {
	m := sampleModel()

	updated, _ := m.Update(key("p"))
	m = updated.(Model)
	if !m.Writing || m.WriteKind != "post" {
		t.Fatalf("expected post composer, got %+v", m)
	}

	for _, ch := range []string{"h", "i", " ", "y"} {
		updated, _ = m.Update(key(ch))
		m = updated.(Model)
	}
	if m.WriteText != "hi y" {
		t.Fatalf("text = %q", m.WriteText)
	}

	updated, _ = m.Update(key("backspace"))
	m = updated.(Model)
	if m.WriteText != "hi " {
		t.Fatalf("after backspace = %q", m.WriteText)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.Writing || m.WriteText != "" {
		t.Fatalf("escape should cancel: %+v", m)
	}
}

func TestReplyComposerTargetsSelection(t *testing.T) {
	m := sampleModel()
	if _, ok := m.selected(); !ok {
		t.Fatal("expected a selection")
	}
	updated, _ := m.Update(key("r"))
	m = updated.(Model)
	if !m.Writing || m.WriteKind != "reply" || m.WriteTo != "p1" {
		t.Fatalf("reply composer = %+v", m)
	}
}

func TestThreadView(t *testing.T) {
	m := sampleModel()
	m.Tab = tabThread
	m.Thread = []Post{
		samplePost("p1", "mayachen", "post", "root post", 10),
		samplePost("p2", "devnull", "reply", "a reply", 5),
	}
	out := m.View()
	if !strings.Contains(out, "[Thread]") {
		t.Fatalf("thread tab not highlighted:\n%s", out)
	}
	if !strings.Contains(out, "root post") || !strings.Contains(out, "a reply") {
		t.Fatalf("thread posts missing:\n%s", out)
	}
}

func TestSimView(t *testing.T) {
	m := sampleModel()
	m.Tab = tabSim
	m.Sim = SimState{Running: true, Speed: 2, Tick: 17, RNGSeed: 42}
	out := m.View()
	for _, want := range []string{"tick   17", "running", "2.00", "42"} {
		if !strings.Contains(out, want) {
			t.Fatalf("sim view missing %q:\n%s", want, out)
		}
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
}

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
