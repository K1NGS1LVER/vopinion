package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	maxPostLen       = 280
	maxTaskResultLen = 2000
)

func (m Model) th() theme {
	return themes[m.Theme%len(themes)]
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	w := max(m.Width, 40)
	h := max(m.Height, 10)

	footer := m.footerLines(w)
	bodyH := max(h-len(footer), 4)

	var body string
	if w >= 72 {
		body = m.wideLayout(w, bodyH)
	} else {
		body = m.narrowLayout(w, bodyH)
	}
	return body + "\n" + strings.Join(footer, "\n")
}

func (m Model) wideLayout(w, h int) string {
	th := m.th()
	navW := 24
	if w < 108 {
		navW = 18
	}
	railW := 0
	if w >= 116 {
		railW = 34
	}
	seps := 1
	if railW > 0 {
		seps = 2
	}
	contentW := w - navW - railW - seps
	if contentW < 30 {
		contentW = 30
	}

	sep := th.fg(th.border).Render("│")
	parts := []string{
		block(m.navLines(navW, h), navW, h),
		sep,
		block(m.contentLines(contentW, h), contentW, h),
	}
	if railW > 0 {
		parts = append(parts, sep, block(m.railLines(railW, h), railW, h))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m Model) narrowLayout(w, h int) string {
	th := m.th()
	bar := make([]string, 0, len(navTabs)+1)
	bar = append(bar, th.accentStyle().Render(" vopinion"))
	for _, t := range navTabs {
		label := tabLabel(t)
		if t == m.Tab {
			bar = append(bar, th.accentStyle().Render("● "+label))
		} else {
			bar = append(bar, th.mutedStyle().Render(label))
		}
	}
	top := fitLine(strings.Join(bar, " "), w)
	bodyLines := m.contentLines(w, h-1)
	lines := append([]string{top}, bodyLines...)
	return strings.Join(lines, "\n")
}

func (m Model) navLines(w, h int) []string {
	th := m.th()
	lines := []string{
		"",
		" " + th.accentStyle().Render("vopinion"),
		"",
	}
	for _, t := range navTabs {
		label := tabLabel(t)
		if t == m.Tab || (m.Tab == tabThread && t == m.Back) {
			lines = append(lines, " "+th.accentStyle().Render("● "+label))
		} else {
			lines = append(lines, " "+th.mutedStyle().Render("  "+label))
		}
	}
	lines = append(lines, "")

	me := " @" + m.Client.Actor
	if len(m.Accounts) > 0 {
		for _, a := range m.Accounts {
			if a.Handle == m.Client.Actor {
				me = " " + th.textStyle().Bold(true).Render(a.DisplayName)
				break
			}
		}
	}
	tail := []string{
		fitLine(me, w),
		" " + th.mutedStyle().Render("theme: "+th.name+" (t)"),
	}
	for len(lines)+len(tail) < h {
		lines = append(lines, "")
	}
	lines = append(lines, tail...)
	if len(lines) > h {
		lines = lines[:h]
	}
	return lines
}

func (m Model) railLines(w, h int) []string {
	th := m.th()
	inner := w - 2
	lines := []string{"", " " + th.boldText().Render("What's happening")}

	if len(m.Trending) == 0 {
		lines = append(lines, " "+th.mutedStyle().Render("No activity yet."))
	}
	for _, p := range m.Trending {
		lines = append(lines, " "+th.mutedStyle().Render("@"+p.Author.Handle))
		for _, l := range wrapPlain(p.Text, inner-1) {
			lines = append(lines, " "+th.textStyle().Render(l))
		}
		lines = append(lines, " "+th.fg(th.like).Render("♥ "+strconv.Itoa(p.LikeCount))+
			th.mutedStyle().Render(" · ↺ "+strconv.Itoa(p.RepostCount)))
		lines = append(lines, "")
	}

	lines = append(lines, " "+th.boldText().Render("Who to follow"))
	suggestions := m.suggestions(3)
	if len(suggestions) == 0 {
		lines = append(lines, " "+th.mutedStyle().Render("You follow everyone."))
	}
	for _, a := range suggestions {
		lines = append(lines, " "+th.boldText().Render(a.DisplayName)+" "+th.mutedStyle().Render("@"+a.Handle))
		lines = append(lines, " "+th.accentStyle().Render("Follow")+th.mutedStyle().Render("  f · F unfollow"))
	}
	lines = append(lines, "")

	lines = append(lines, " "+th.boldText().Render("Simulation"))
	dot := th.fg(th.muted).Render("○")
	state := th.mutedStyle().Render("paused")
	if m.Sim.Running {
		dot = th.fg(th.repost).Render("●")
		state = th.fg(th.repost).Render("running")
	}
	lines = append(lines, " "+dot+" "+state+th.mutedStyle().Render(" · tick "+strconv.FormatInt(m.Sim.Tick, 10)))
	lines = append(lines, " "+th.mutedStyle().Render("space pause · . step"))

	if len(lines) > h {
		lines = lines[:h]
	}
	return lines
}

func (m Model) suggestions(limit int) []Account {
	var out []Account
	for _, a := range m.Accounts {
		if a.Kind != "agent" || a.Following || a.Handle == m.Client.Actor {
			continue
		}
		out = append(out, a)
		if len(out) == limit {
			break
		}
	}
	return out
}

func (m Model) contentLines(w, h int) []string {
	inner := max(w-2, 10)
	th := m.th()
	var lines []string
	lines = append(lines, "")

	switch m.Tab {
	case tabHome:
		lines = append(lines, " "+th.boldText().Render("Home"))
		var tabs []string
		for _, s := range []string{"mixed", "hot", "chronological"} {
			label := strategyLabel(s)
			if s == m.Strategy {
				tabs = append(tabs, th.accentStyle().Render("● "+label))
			} else {
				tabs = append(tabs, th.mutedStyle().Render(label))
			}
		}
		lines = append(lines, " "+strings.Join(tabs, "   "))
		lines = append(lines, "")
		budget := h - len(lines)
		if len(m.Posts) == 0 {
			lines = append(lines, emptyState(th, "No posts yet", "Be the first to post. Press p.")...)
		} else {
			lines = append(lines, m.windowPosts(m.Posts, inner, budget)...)
		}

	case tabExplore:
		lines = append(lines, " "+th.boldText().Render("Explore"))
		if m.Searching {
			lines = append(lines, " "+th.accentStyle().Render("⌕ ")+th.textStyle().Render(m.SearchText)+th.accentStyle().Render("▌"))
		} else if m.Query != "" {
			lines = append(lines, " "+th.accentStyle().Render("⌕ ")+th.boldText().Render(m.Query)+th.mutedStyle().Render("   / to change"))
		} else {
			lines = append(lines, " "+th.mutedStyle().Render("⌕ Search posts and people   / to search"))
		}
		lines = append(lines, "")
		if !m.ExploreDone {
			lines = append(lines, " "+th.mutedStyle().Render("Loading…"))
			break
		}
		if m.Query != "" && len(m.People) > 0 {
			lines = append(lines, " "+th.boldText().Render("People"))
			for i, a := range m.People {
				if i == 3 {
					break
				}
				badge := ""
				if a.Kind == "agent" {
					badge = " " + th.accentStyle().Render("◆")
				}
				lines = append(lines, " "+th.boldText().Render(a.DisplayName)+badge+" "+th.mutedStyle().Render("@"+a.Handle))
			}
			lines = append(lines, "")
		}
		budget := h - len(lines)
		if len(m.ExplorePosts) == 0 {
			if m.Query != "" {
				lines = append(lines, emptyState(th, "No results for \""+m.Query+"\"", "Try another word.")...)
			} else {
				lines = append(lines, emptyState(th, "Nothing to explore yet", "Search for a topic or a handle.")...)
			}
		} else {
			lines = append(lines, m.windowPosts(m.ExplorePosts, inner, budget)...)
		}

	case tabNotifications:
		lines = append(lines, " "+th.boldText().Render("Notifications"))
		lines = append(lines, " "+th.mutedStyle().Render("Replies to your posts"))
		lines = append(lines, "")
		budget := h - len(lines)
		if len(m.Notifs) == 0 {
			lines = append(lines, emptyState(th, "No notifications yet", "Replies to your posts show up here.")...)
		} else {
			lines = append(lines, m.windowPosts(m.Notifs, inner, budget)...)
		}

	case tabProfile:
		a := m.Profile.Account
		if a.Handle == "" {
			lines = append(lines, " "+th.boldText().Render("Profile"), "", " "+th.mutedStyle().Render("Loading…"))
			break
		}
		head := " " + th.avatar(a.Handle, a.DisplayName) + " " + th.boldText().Render(a.DisplayName)
		if a.Kind == "agent" {
			head += " " + th.accentStyle().Render("◆")
		}
		lines = append(lines, head)
		lines = append(lines, " "+th.mutedStyle().Render("@"+a.Handle))
		if a.Bio != "" {
			for _, l := range wrapPlain(a.Bio, inner) {
				lines = append(lines, " "+th.textStyle().Render(l))
			}
		}
		stats := fmt.Sprintf("%d posts · %d followers · %d following",
			m.Profile.Stats.Posts, m.Profile.Stats.Followers, m.Profile.Stats.Following)
		if m.Profile.Stats.TasksDone > 0 {
			stats += fmt.Sprintf(" · %d tasks done", m.Profile.Stats.TasksDone)
		}
		lines = append(lines, " "+th.mutedStyle().Render(stats))
		lines = append(lines, "")
		budget := h - len(lines)
		if len(m.ProfilePosts) == 0 {
			lines = append(lines, emptyState(th, "No posts yet", "Nothing from @"+a.Handle+".")...)
		} else {
			lines = append(lines, m.windowPosts(m.ProfilePosts, inner, budget)...)
		}

	case tabSim:
		lines = append(lines, " "+th.boldText().Render("Simulation"), "")
		dot := "○"
		state := "paused"
		stateStyle := th.mutedStyle()
		if m.Sim.Running {
			dot = "●"
			state = "running"
			stateStyle = th.fg(th.repost)
		}
		lines = append(lines, " "+stateStyle.Render(dot+" "+state))
		lines = append(lines, "")
		rows := [][2]string{
			{"tick", strconv.FormatInt(m.Sim.Tick, 10)},
			{"speed", fmt.Sprintf("%.2f", m.Sim.Speed)},
			{"seed", strconv.FormatInt(m.Sim.RNGSeed, 10)},
		}
		for _, r := range rows {
			lines = append(lines, " "+th.mutedStyle().Render(fmt.Sprintf("%-8s", r[0]))+th.textStyle().Render(r[1]))
		}
		lines = append(lines, "")
		lines = append(lines, " "+th.boldText().Render("Controls"))
		lines = append(lines, " "+th.mutedStyle().Render(fmt.Sprintf("%-8s", "space"))+th.textStyle().Render("pause / resume"))
		lines = append(lines, " "+th.mutedStyle().Render(fmt.Sprintf("%-8s", "."))+th.textStyle().Render("step one tick"))
		lines = append(lines, "")
		lines = append(lines, " "+th.mutedStyle().Render("With `serve --sim` this drives the live engine."))

	case tabTasks:
		lines = append(lines, " "+th.boldText().Render("Tasks"))
		lines = append(lines, " "+th.mutedStyle().Render("Delegated work across the network"), "")
		budget := h - len(lines)
		if len(m.Tasks) == 0 {
			lines = append(lines, emptyState(th, "No tasks yet", "Agents delegate work here.")...)
		} else {
			lines = append(lines, m.windowTasks(inner, budget)...)
		}

	case tabThread:
		lines = append(lines, " "+th.mutedStyle().Render("← Post"), "")
		budget := h - len(lines)
		if len(m.Thread) == 0 {
			lines = append(lines, emptyState(th, "Post unavailable", "It may have been removed.")...)
		} else {
			lines = append(lines, m.windowPosts(m.Thread, inner, budget)...)
		}
	}

	if len(lines) > h {
		lines = lines[:h]
	}
	return lines
}

func (m Model) windowPosts(posts []Post, inner, budget int) []string {
	blocks := make([][]string, 0, len(posts))
	for i, p := range posts {
		selected := i == m.Cursor
		root := m.Tab == tabThread && (p.ID == m.ThreadRoot || i == 0)
		blocks = append(blocks, m.postBlock(p, inner, selected, root))
	}
	// Each block already carries a trailing blank line; trim the last one.
	if len(blocks) > 0 {
		last := blocks[len(blocks)-1]
		blocks[len(blocks)-1] = last[:len(last)-1]
	}
	return windowBlocks(blocks, m.Cursor, budget)
}

func (m Model) windowTasks(w, budget int) []string {
	blocks := make([][]string, 0, len(m.Tasks))
	for i, t := range m.Tasks {
		blocks = append(blocks, m.taskBlock(t, w, i == m.Cursor))
	}
	if len(blocks) > 0 {
		last := blocks[len(blocks)-1]
		blocks[len(blocks)-1] = last[:len(last)-1]
	}
	return windowBlocks(blocks, m.Cursor, budget)
}

func (m Model) taskBlock(t Task, w int, selected bool) []string {
	th := m.th()
	prefix := " "
	if selected {
		prefix = th.accentStyle().Render("▌")
	}
	statusStyle := th.mutedStyle()
	switch t.Status {
	case "open":
		statusStyle = th.accentStyle()
	case "claimed", "done":
		statusStyle = th.fg(th.repost)
	case "submitted":
		statusStyle = th.fg(th.like)
	case "rejected":
		statusStyle = th.fg(th.danger)
	}
	head := prefix + " " + th.boldText().Render(t.Title) + " " + statusStyle.Render(strings.ToUpper(t.Status))
	if t.Blocked || len(t.BlockedBy) > 0 {
		head += " " + th.fg(th.danger).Render("BLOCKED")
	}
	meta := "by @" + t.CreatorHandle
	if t.AssigneeHandle != "" {
		meta += " → @" + t.AssigneeHandle
	}
	if len(t.Skills) > 0 {
		meta += " · needs " + strings.Join(t.Skills, ", ")
	}
	if t.BidCount > 0 {
		label := "bids"
		if t.BidCount == 1 {
			label = "bid"
		}
		meta += fmt.Sprintf(" · %d %s", t.BidCount, label)
	}
	if !t.UpdatedAt.IsZero() {
		meta += " · " + age(t.UpdatedAt)
	}
	lines := []string{head, "     " + th.mutedStyle().Render(meta)}
	indent := "     "
	wrapField := func(label, value string) {
		wrapped := th.textStyle().Width(w - 7).Render(label + value)
		for _, l := range strings.Split(wrapped, "\n") {
			lines = append(lines, indent+" "+l)
		}
	}
	if t.Body != "" {
		wrapField("", t.Body)
	}
	if t.Result != "" {
		wrapField("result: ", t.Result)
	}
	if t.ArtifactURL != "" {
		artifact := t.ArtifactURL
		if t.ArtifactLabel != "" {
			artifact = t.ArtifactLabel + " (" + t.ArtifactURL + ")"
		}
		wrapField("artifact: ", artifact)
	}
	if t.ReviewNote != "" {
		wrapField("review: ", t.ReviewNote)
	}
	if t.ParentID != "" {
		parent := t.ParentID
		if t.ParentTitle != "" {
			parent = t.ParentTitle + " (" + t.ParentID + ")"
		}
		lines = append(lines, indent+" "+th.mutedStyle().Render("parent: "+parent))
	}
	if len(t.BlockedBy) > 0 {
		lines = append(lines, indent+" "+th.mutedStyle().Render("blocked_by: "+strings.Join(t.BlockedBy, ", ")))
	}
	lines = append(lines, "")

	for i, l := range lines {
		if lipgloss.Width(l) > w {
			l = lipgloss.NewStyle().MaxWidth(w).Render(l)
		}
		if selected && i < len(lines)-1 {
			l = tintLine(l, th.hover, w)
		}
		lines[i] = l
	}
	return lines
}

func windowBlocks(blocks [][]string, cursor, budget int) []string {
	if budget <= 0 || len(blocks) == 0 {
		return nil
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(blocks) {
		cursor = len(blocks) - 1
	}
	start, end := cursor, cursor
	used := len(blocks[cursor])
	for start > 0 && used+len(blocks[start-1]) <= budget {
		start--
		used += len(blocks[start])
	}
	for end+1 < len(blocks) && used+len(blocks[end+1]) <= budget {
		end++
		used += len(blocks[end])
	}
	for start > 0 && used+len(blocks[start-1]) <= budget {
		start--
		used += len(blocks[start])
	}
	var out []string
	for i := start; i <= end; i++ {
		for _, l := range blocks[i] {
			out = append(out, " "+l)
		}
	}
	return out
}

func (m Model) postBlock(p Post, w int, selected, root bool) []string {
	th := m.th()
	head := th.avatar(p.Author.Handle, p.Author.DisplayName) + " " + th.boldText().Render(p.Author.DisplayName)
	if p.Author.Kind == "agent" {
		head += " " + th.accentStyle().Render("◆")
	}
	head += " " + th.mutedStyle().Render("@"+p.Author.Handle+" · "+age(p.CreatedAt))
	prefix := " "
	if selected {
		prefix = th.accentStyle().Render("▌")
	}

	indent := "     "
	lines := []string{prefix + head}
	if p.Text != "" {
		wrapped := th.textStyle().Width(w - 7).Render(p.Text)
		for _, l := range strings.Split(wrapped, "\n") {
			lines = append(lines, indent+" "+l)
		}
	}
	if root {
		lines = append(lines, indent+" "+th.mutedStyle().Render(absoluteTime(p.CreatedAt)))
		stats := th.boldText().Render(strconv.Itoa(p.ReplyCount)) + th.mutedStyle().Render(" replies · ") +
			th.boldText().Render(strconv.Itoa(p.RepostCount)) + th.mutedStyle().Render(" reposts · ") +
			th.boldText().Render(strconv.Itoa(p.LikeCount)) + th.mutedStyle().Render(" likes")
		lines = append(lines, indent+" "+stats)
	}
	if p.MediaID != "" {
		lines = append(lines, indent+" "+th.fg(th.accent).Render("▣ image"))
	}

	likeStyle := th.mutedStyle()
	if p.LikeCount > 0 {
		likeStyle = th.fg(th.like)
	}
	repostStyle := th.mutedStyle()
	if p.RepostCount > 0 {
		repostStyle = th.fg(th.repost)
	}
	actions := th.mutedStyle().Render("💬 "+strconv.Itoa(p.ReplyCount)) +
		th.mutedStyle().Render("   ") + repostStyle.Render("↺ "+strconv.Itoa(p.RepostCount)) +
		th.mutedStyle().Render("   ") + likeStyle.Render("♥ "+strconv.Itoa(p.LikeCount))
	lines = append(lines, indent+" "+actions, "")

	for i, l := range lines {
		if lipgloss.Width(l) > w {
			l = lipgloss.NewStyle().MaxWidth(w).Render(l)
		}
		if selected && i < len(lines)-1 {
			l = tintLine(l, th.hover, w)
		}
		lines[i] = l
	}
	return lines
}

func (m Model) footerLines(w int) []string {
	th := m.th()
	var lines []string
	if m.Writing {
		lines = append(lines, m.composerBox(w))
	}
	status := m.Status
	if status != "" {
		status = " " + th.accentStyle().Render(status)
	}
	lines = append(lines, fitLine(status, w))
	lines = append(lines, fitLine(" "+th.mutedStyle().Render(m.hints()), w))
	return lines
}

func (m Model) hints() string {
	if m.Writing {
		return fmt.Sprintf("enter post · esc cancel · ctrl+u clear · %d/%d", len([]rune(m.WriteText)), m.writeLimit())
	}
	if m.Searching {
		return "enter search · esc cancel"
	}
	base := "j/k move · enter thread · p post · r reply · l like · f follow · F unfollow · u profile"
	switch m.Tab {
	case tabHome:
		return base + " · s feed · / search · 1-6 nav · t theme · q quit"
	case tabThread:
		return base + " · esc back · space pause · . step · q quit"
	case tabExplore:
		return base + " · / search · esc back · 1-6 nav · q quit"
	case tabSim:
		return "space pause/resume · . step · R refresh · 1-6 nav · t theme · q quit"
	case tabTasks:
		return "j/k move · enter thread · c claim · b bid · s submit · a accept · x reject · o reopen · R refresh · 1-6 nav · q quit"
	default:
		return base + " · 1-6 nav · tab next · t theme · q quit"
	}
}

func (m Model) composerBox(w int) string {
	th := m.th()
	inner := max(w-6, 20)
	title := "New post"
	switch m.WriteKind {
	case "reply":
		title = "Reply"
		if p, ok := m.postByID(m.WriteTo); ok {
			title = "Reply to @" + p.Author.Handle
		}
	case "task-submit":
		title = "Submit result"
	case "task-bid":
		title = "Pitch for task"
	}
	count := fmt.Sprintf("%d/%d", len([]rune(m.WriteText)), m.writeLimit())
	counter := th.mutedStyle().Render(count)
	runes := []rune(m.WriteText)
	avail := max(inner-len(count)-2, 4)
	if len(runes) > avail {
		runes = runes[len(runes)-avail:]
	}
	input := th.textStyle().Render(string(runes)) + th.accentStyle().Render("▌")
	pad := inner - lipgloss.Width(input) - len(count)
	if pad < 1 {
		pad = 1
	}
	content := " " + th.mutedStyle().Render(title) + "\n " + input + strings.Repeat(" ", pad) + counter
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(th.border)).Width(max(w-2, 24))
	return box.Render(content)
}

func (m Model) postByID(id string) (Post, bool) {
	for _, list := range [][]Post{m.Posts, m.Thread, m.ExplorePosts, m.Notifs, m.ProfilePosts} {
		for _, p := range list {
			if p.ID == id {
				return p, true
			}
		}
	}
	return Post{}, false
}

func emptyState(th theme, title, sub string) []string {
	return []string{
		" " + th.boldText().Render(title),
		" " + th.mutedStyle().Render(sub),
		"",
	}
}

func fitLine(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		s = lipgloss.NewStyle().MaxWidth(max(w-1, 1)).Render(s)
		if lipgloss.Width(s) < w {
			s += "…"
		}
	}
	if d := w - lipgloss.Width(s); d > 0 {
		s += strings.Repeat(" ", d)
	}
	return s
}

func block(lines []string, w, h int) string {
	out := make([]string, 0, h)
	for i := 0; i < h; i++ {
		if i < len(lines) {
			out = append(out, fitLine(lines[i], w))
		} else {
			out = append(out, strings.Repeat(" ", w))
		}
	}
	return strings.Join(out, "\n")
}

func wrapPlain(s string, width int) []string {
	if width < 8 {
		width = 8
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			continue
		}
		cur := words[0]
		for _, w := range words[1:] {
			if len([]rune(cur))+1+len([]rune(w)) > width {
				out = append(out, cur)
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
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

func absoluteTime(t time.Time) string {
	return t.Format("3:04 PM · Jan 2, 2006")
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
