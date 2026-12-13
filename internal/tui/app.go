package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	tabHome = iota
	tabThread
	tabSim
	tabCount
)

type feedMsg []Post
type threadMsg struct {
	root  string
	posts []Post
}
type simMsg SimState
type postMsg Post
type errMsg struct{ err error }
type streamReady struct {
	ch     <-chan Post
	cancel context.CancelFunc
}
type streamEvent Post

type Model struct {
	Client *Client

	Tab        int
	Posts      []Post
	Thread     []Post
	ThreadRoot string
	Cursor     int
	Status     string
	Sim        SimState

	Writing   bool
	WriteKind string
	WriteTo   string
	WriteText string

	Width  int
	Height int

	stream <-chan Post
	cancel context.CancelFunc
}

func New(c *Client) Model {
	return Model{
		Client: c,
		Width:  80,
		Height: 24,
		Status: "j/k move · enter thread · p post · r reply · l like · f follow · tab switch · q quit",
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadFeed(), m.loadSim(), m.subscribe())
}

func (m Model) loadFeed() tea.Cmd {
	return func() tea.Msg {
		posts, err := m.Client.Feed("mixed", 30)
		if err != nil {
			return errMsg{err}
		}
		return feedMsg(posts)
	}
}

func (m Model) loadSim() tea.Cmd {
	return func() tea.Msg {
		state, err := m.Client.Sim()
		if err != nil {
			return errMsg{err}
		}
		return simMsg(state)
	}
}

func (m Model) subscribe() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		ch, err := m.Client.Subscribe(ctx)
		if err != nil {
			cancel()
			return errMsg{err}
		}
		return streamReady{ch: ch, cancel: cancel}
	}
}

func waitEvent(ch <-chan Post) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return nil
		}
		return streamEvent(p)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height

	case tea.KeyMsg:
		if m.Writing {
			return m.updateWriting(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "tab":
			m.Tab = (m.Tab + 1) % tabCount
			m.Cursor = 0
			if m.Tab == tabSim {
				return m, m.loadSim()
			}
		case "j", "down":
			if m.Cursor < m.listLen()-1 {
				m.Cursor++
			}
		case "k", "up":
			if m.Cursor > 0 {
				m.Cursor--
			}
		case "g":
			m.Cursor = 0
		case "G":
			m.Cursor = max(0, m.listLen()-1)
		case "enter":
			if m.Tab == tabHome {
				return m.openThread()
			}
		case "esc":
			if m.Tab == tabThread {
				m.Tab = tabHome
				m.Cursor = 0
			}
		case "p":
			m.Writing = true
			m.WriteKind = "post"
			m.WriteTo = ""
			m.WriteText = ""
		case "r":
			if p, ok := m.selected(); ok {
				m.Writing = true
				m.WriteKind = "reply"
				m.WriteTo = p.ID
				m.WriteText = ""
			}
		case "l":
			return m.like()
		case "f":
			return m.follow()
		case "R":
			return m, tea.Batch(m.loadFeed(), m.loadSim())
		}

	case feedMsg:
		m.Posts = []Post(msg)
		if m.Cursor >= len(m.Posts) {
			m.Cursor = max(0, len(m.Posts)-1)
		}

	case threadMsg:
		m.Thread = msg.posts
		m.ThreadRoot = msg.root
		m.Tab = tabThread
		m.Cursor = 0

	case simMsg:
		m.Sim = SimState(msg)

	case postMsg:
		m.Writing = false
		m.Status = "posted as @" + m.Client.Actor
		return m, m.loadFeed()

	case streamEvent:
		p := Post(msg)
		if !m.hasPost(p.ID) {
			m.Posts = append([]Post{p}, m.Posts...)
		}
		if m.stream != nil {
			return m, waitEvent(m.stream)
		}

	case streamReady:
		m.stream = msg.ch
		m.cancel = msg.cancel
		return m, waitEvent(msg.ch)

	case errMsg:
		m.Status = "error: " + msg.err.Error()
	}
	return m, nil
}

func (m Model) updateWriting(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.Writing = false
		m.WriteText = ""
	case "enter":
		text := strings.TrimSpace(m.WriteText)
		m.Writing = false
		m.WriteText = ""
		if text == "" {
			return m, nil
		}
		return m, m.submit(text)
	case "backspace":
		runes := []rune(m.WriteText)
		if len(runes) > 0 {
			m.WriteText = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		m.WriteText = ""
	default:
		if msg.Type == tea.KeyRunes {
			m.WriteText += string(msg.Runes)
		} else if msg.Type == tea.KeySpace {
			m.WriteText += " "
		}
	}
	return m, nil
}

func (m Model) submit(text string) tea.Cmd {
	parent := ""
	if m.WriteKind == "reply" {
		parent = m.WriteTo
	}
	return func() tea.Msg {
		p, err := m.Client.Post(text, parent)
		if err != nil {
			return errMsg{err}
		}
		return postMsg(p)
	}
}

func (m Model) openThread() (tea.Model, tea.Cmd) {
	p, ok := m.selected()
	if !ok {
		return m, nil
	}
	return m, func() tea.Msg {
		posts, err := m.Client.Thread(p.ID)
		if err != nil {
			return errMsg{err}
		}
		return threadMsg{root: p.ID, posts: posts}
	}
}

func (m Model) like() (tea.Model, tea.Cmd) {
	p, ok := m.selected()
	if !ok {
		return m, nil
	}
	return m, func() tea.Msg {
		if err := m.Client.Like(p.ID); err != nil {
			return errMsg{err}
		}
		return postMsg(p)
	}
}

func (m Model) follow() (tea.Model, tea.Cmd) {
	p, ok := m.selected()
	if !ok {
		return m, nil
	}
	return m, func() tea.Msg {
		if err := m.Client.Follow(p.Author.Handle); err != nil {
			return errMsg{err}
		}
		return postMsg(p)
	}
}

func (m Model) list() []Post {
	if m.Tab == tabThread {
		return m.Thread
	}
	return m.Posts
}

func (m Model) listLen() int { return len(m.list()) }

func (m Model) selected() (Post, bool) {
	list := m.list()
	if m.Cursor < 0 || m.Cursor >= len(list) {
		return Post{}, false
	}
	return list[m.Cursor], true
}

func (m Model) hasPost(id string) bool {
	for _, p := range m.Posts {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (m Model) View() string {
	width := max(30, m.Width)
	var b strings.Builder

	b.WriteString(fmt.Sprintf(" vopinion @%s", m.Client.Actor))
	for i, name := range []string{"Home", "Thread", "Sim"} {
		if i == m.Tab {
			b.WriteString("  [" + name + "]")
		} else {
			b.WriteString("   " + name + " ")
		}
	}
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", width) + "\n")

	switch m.Tab {
	case tabHome:
		m.renderPosts(&b, m.Posts, width)
	case tabThread:
		m.renderPosts(&b, m.Thread, width)
	case tabSim:
		m.renderSim(&b)
	}

	b.WriteString(strings.Repeat("─", width) + "\n")

	if m.Writing {
		label := "post> "
		if m.WriteKind == "reply" {
			label = "reply> "
		}
		b.WriteString(label + m.WriteText + "▌\n")
	}
	b.WriteString(m.Status + "\n")
	return b.String()
}

func (m Model) renderPosts(b *strings.Builder, posts []Post, width int) {
	if len(posts) == 0 {
		b.WriteString("  nothing here yet — tabs: Home, Thread, Sim\n")
		return
	}
	for i, p := range posts {
		marker := "  "
		if i == m.Cursor {
			marker = "> "
		}
		kind := p.Kind
		if kind == "" {
			kind = "post"
		}
		fmt.Fprintf(b, "%s@%-14s %-5s %-4s ♥%-3d ↺%-3d 💬%-3d %s\n",
			marker, p.Author.Handle, p.Author.Kind, age(p.CreatedAt),
			p.LikeCount, p.RepostCount, p.ReplyCount, kind)
		fmt.Fprintf(b, "    %s\n", clip(p.Text, width-6))
		if p.MediaID != "" {
			b.WriteString("    🖼 image\n")
		}
	}
}

func (m Model) renderSim(b *strings.Builder) {
	state := "paused"
	if m.Sim.Running {
		state = "running"
	}
	fmt.Fprintf(b, "  tick   %d\n", m.Sim.Tick)
	fmt.Fprintf(b, "  state  %s\n", state)
	fmt.Fprintf(b, "  speed  %.2f\n", m.Sim.Speed)
	fmt.Fprintf(b, "  seed   %d\n", m.Sim.RNGSeed)
	b.WriteString("  hint   run `vopinion run` in another terminal to advance the sim\n")
}

func age(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func clip(s string, width int) string {
	s = strings.Join(strings.Fields(s), " ")
	if width < 8 {
		width = 8
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	return string(runes[:width-1]) + "…"
}
