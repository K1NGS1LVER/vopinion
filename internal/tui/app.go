package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type tab int

const (
	tabHome tab = iota
	tabExplore
	tabNotifications
	tabProfile
	tabSim
	tabTasks
	tabThread
)

var navTabs = []tab{tabHome, tabExplore, tabNotifications, tabProfile, tabSim, tabTasks}

func tabLabel(t tab) string {
	switch t {
	case tabHome:
		return "Home"
	case tabExplore:
		return "Explore"
	case tabNotifications:
		return "Notifications"
	case tabProfile:
		return "Profile"
	case tabSim:
		return "Sim"
	case tabTasks:
		return "Tasks"
	case tabThread:
		return "Post"
	}
	return ""
}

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
type accountsMsg []Account
type trendingMsg []Post
type searchMsg struct {
	query  string
	posts  []Post
	people []Account
}
type notifsMsg []Post
type tasksMsg []Task
type taskDoneMsg struct {
	status string
	tasks  []Task
}
type profileMsg Profile
type followedMsg struct {
	handle    string
	following bool
}

type Model struct {
	Client *Client

	Tab  tab
	Back tab

	Posts    []Post
	Strategy string
	Cursor   int
	Status   string

	Thread     []Post
	ThreadRoot string

	Query        string
	ExplorePosts []Post
	ExploreDone  bool
	People       []Account

	Notifs []Post

	Tasks []Task

	Profile      Profile
	ProfilePosts []Post

	Sim      SimState
	Accounts []Account
	Trending []Post
	Theme    int

	Writing   bool
	WriteKind string
	WriteTo   string
	WriteText string

	Searching  bool
	SearchText string

	Width  int
	Height int

	stream <-chan Post
	cancel context.CancelFunc
}

func New(c *Client) Model {
	return Model{
		Client:   c,
		Strategy: "mixed",
		Width:    80,
		Height:   24,
		Back:     tabHome,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadFeed(), m.loadSim(), m.loadAccounts(), m.loadTrending(), m.subscribe())
}

func (m Model) loadFeed() tea.Cmd {
	strategy := m.Strategy
	return func() tea.Msg {
		posts, err := m.Client.Feed(strategy, 30)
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

func (m Model) loadAccounts() tea.Cmd {
	return func() tea.Msg {
		accounts, err := m.Client.Accounts()
		if err != nil {
			return errMsg{err}
		}
		return accountsMsg(accounts)
	}
}

func (m Model) loadTrending() tea.Cmd {
	return func() tea.Msg {
		posts, err := m.Client.Feed("hot", 3)
		if err != nil {
			return errMsg{err}
		}
		return trendingMsg(posts)
	}
}

func (m Model) loadNotifs() tea.Cmd {
	return func() tea.Msg {
		posts, err := m.Client.Notifications()
		if err != nil {
			return errMsg{err}
		}
		return notifsMsg(posts)
	}
}

func (m Model) loadSearch(q string) tea.Cmd {
	return func() tea.Msg {
		posts, people, err := m.Client.Search(q)
		if err != nil {
			return errMsg{err}
		}
		return searchMsg{query: q, posts: posts, people: people}
	}
}

func (m Model) loadProfile(handle string) tea.Cmd {
	return func() tea.Msg {
		profile, err := m.Client.Profile(handle)
		if err != nil {
			return errMsg{err}
		}
		return profileMsg(profile)
	}
}

func (m Model) loadTasks() tea.Cmd {
	return func() tea.Msg {
		tasks, err := m.Client.Tasks("")
		if err != nil {
			return errMsg{err}
		}
		return tasksMsg(tasks)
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

	case tea.KeyPressMsg:
		if m.Writing {
			return m.updateWriting(msg)
		}
		if m.Searching {
			return m.updateSearch(msg)
		}
		return m.updateKey(msg)

	case feedMsg:
		m.Posts = []Post(msg)
		m.clampCursor()

	case threadMsg:
		if m.Tab != tabThread {
			m.Back = m.Tab
			m.Tab = tabThread
		}
		m.Thread = msg.posts
		m.ThreadRoot = msg.root
		m.Cursor = 0

	case simMsg:
		m.Sim = SimState(msg)

	case accountsMsg:
		m.Accounts = []Account(msg)

	case trendingMsg:
		m.Trending = []Post(msg)

	case searchMsg:
		m.Query = msg.query
		m.ExplorePosts = msg.posts
		m.People = msg.people
		m.ExploreDone = true
		if m.Tab == tabExplore {
			m.clampCursor()
		}

	case notifsMsg:
		m.Notifs = []Post(msg)
		if m.Tab == tabNotifications {
			m.clampCursor()
		}

	case tasksMsg:
		m.Tasks = []Task(msg)
		if m.Tab == tabTasks {
			m.clampCursor()
		}

	case taskDoneMsg:
		m.Tasks = msg.tasks
		m.Status = msg.status
		m.clampCursor()

	case profileMsg:
		m.Profile = Profile(msg)
		m.ProfilePosts = m.Profile.Posts
		if m.Tab == tabProfile {
			m.clampCursor()
		}

	case followedMsg:
		if msg.following {
			m.Status = "following @" + msg.handle
		} else {
			m.Status = "unfollowed @" + msg.handle
		}
		return m, tea.Batch(m.loadAccounts(), m.loadTrending(), m.refreshTab())

	case postMsg:
		m.Writing = false
		m.Status = "posted as @" + m.Client.Actor
		return m, tea.Batch(m.loadFeed(), m.loadTrending(), m.refreshTab())

	case streamEvent:
		p := Post(msg)
		if !m.hasPost(p.ID) {
			m.Posts = append([]Post{p}, m.Posts...)
			if m.Tab == tabHome {
				m.clampCursor()
			}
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

func (m Model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit

	case "tab":
		cur := 0
		for i, t := range navTabs {
			if t == m.Tab {
				cur = i
			}
		}
		next := navTabs[(cur+1)%len(navTabs)]
		return m.goTab(next)

	case "shift+tab":
		cur := 0
		for i, t := range navTabs {
			if t == m.Tab {
				cur = i
			}
		}
		next := navTabs[(cur+len(navTabs)-1)%len(navTabs)]
		return m.goTab(next)

	case "1":
		return m.goTab(tabHome)
	case "2":
		return m.goTab(tabExplore)
	case "3":
		return m.goTab(tabNotifications)
	case "4":
		return m.goTab(tabProfile)
	case "5":
		return m.goTab(tabSim)
	case "6":
		return m.goTab(tabTasks)

	case "t":
		m.Theme = (m.Theme + 1) % len(themes)
		m.Status = "theme: " + themes[m.Theme].name

	case "R":
		return m, tea.Batch(m.loadFeed(), m.loadSim(), m.loadAccounts(), m.loadTrending(), m.refreshTab())

	case "j", "down":
		if m.Cursor < m.cursorLen()-1 {
			m.Cursor++
		}

	case "k", "up":
		if m.Cursor > 0 {
			m.Cursor--
		}

	case "g":
		m.Cursor = 0

	case "G":
		m.Cursor = max(0, m.cursorLen()-1)

	case "enter":
		if m.Tab == tabThread {
			break
		}
		if m.Tab == tabTasks {
			return m.openTaskThread()
		}
		return m.openThread()

	case "esc":
		if m.Tab == tabThread {
			m.Tab = m.Back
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
		if handle, ok := m.followTarget(); ok {
			return m.follow(handle)
		}

	case "F":
		if handle, ok := m.followTarget(); ok {
			return m.unfollow(handle)
		}

	case "u":
		if p, ok := m.selected(); ok {
			return m.openProfile(p.Author.Handle)
		}

	case "s":
		if m.Tab == tabHome {
			m.Strategy = nextStrategy(m.Strategy)
			m.Status = "feed: " + strategyLabel(m.Strategy)
			return m, m.loadFeed()
		}
		if m.Tab == tabTasks {
			return m.startTaskSubmit()
		}

	case "c":
		if m.Tab == tabTasks {
			return m.claimTask()
		}

	case "b":
		if m.Tab == tabTasks {
			return m.startTaskBid()
		}

	case "a":
		if m.Tab == tabTasks {
			return m.reviewTask(true)
		}

	case "x":
		if m.Tab == tabTasks {
			return m.reviewTask(false)
		}

	case "o":
		if m.Tab == tabTasks {
			return m.reopenTask()
		}

	case "/":
		if m.Tab == tabExplore {
			m.Searching = true
			m.SearchText = m.Query
		}

	case "space":
		return m.toggleSim()

	case ".":
		return m, runSimAction(m.Client, "step")
	}
	return m, nil
}

func (m Model) goTab(t tab) (tea.Model, tea.Cmd) {
	changed := m.Tab != t
	m.Tab = t
	m.Cursor = 0
	switch t {
	case tabExplore:
		if changed && !m.ExploreDone {
			return m, m.loadSearch(m.Query)
		}
	case tabNotifications:
		if changed {
			return m, m.loadNotifs()
		}
	case tabProfile:
		if changed {
			return m, m.loadProfile(m.Client.Actor)
		}
	case tabTasks:
		if changed {
			return m, m.loadTasks()
		}
	}
	return m, nil
}

func (m Model) openProfile(handle string) (tea.Model, tea.Cmd) {
	m.Tab = tabProfile
	m.Back = tabHome
	m.Cursor = 0
	m.Profile = Profile{}
	m.ProfilePosts = nil
	return m, m.loadProfile(handle)
}

func (m Model) updateWriting(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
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
		if msg.Text == "" || msg.Mod != 0 {
			return m, nil
		}
		runes := []rune(m.WriteText + msg.Text)
		if limit := m.writeLimit(); len(runes) > limit {
			runes = runes[:limit]
		}
		m.WriteText = string(runes)
	}
	return m, nil
}

func (m Model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.Searching = false
	case "enter":
		m.Searching = false
		q := strings.TrimSpace(m.SearchText)
		return m, m.loadSearch(q)
	case "backspace":
		runes := []rune(m.SearchText)
		if len(runes) > 0 {
			m.SearchText = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		m.SearchText = ""
	default:
		if msg.Text != "" && msg.Mod == 0 {
			m.SearchText += msg.Text
		}
	}
	return m, nil
}

func (m Model) submit(text string) tea.Cmd {
	if m.WriteKind == "task-submit" {
		id := m.WriteTo
		return taskActionCmd(m.Client, "submitted task", func(c *Client) (Task, error) {
			return c.SubmitTask(id, text)
		})
	}
	if m.WriteKind == "task-bid" {
		return taskBidCmd(m.Client, m.WriteTo, text)
	}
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

func (m Model) openTaskThread() (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.PostID == "" {
		return m, nil
	}
	return m, func() tea.Msg {
		posts, err := m.Client.Thread(t.PostID)
		if err != nil {
			return errMsg{err}
		}
		return threadMsg{root: t.PostID, posts: posts}
	}
}

func (m Model) claimTask() (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.Status != "open" || t.Blocked || len(t.BlockedBy) > 0 {
		return m, nil
	}
	id := t.ID
	return m, taskActionCmd(m.Client, "claimed task", func(c *Client) (Task, error) {
		return c.ClaimTask(id)
	})
}

func (m Model) startTaskBid() (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.Status != "open" || t.CreatorHandle == m.Client.Actor || t.Blocked || len(t.BlockedBy) > 0 {
		return m, nil
	}
	m.Writing = true
	m.WriteKind = "task-bid"
	m.WriteTo = t.ID
	m.WriteText = ""
	return m, nil
}

func (m Model) startTaskSubmit() (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.Status != "claimed" || t.AssigneeHandle != m.Client.Actor || t.Blocked || len(t.BlockedBy) > 0 {
		return m, nil
	}
	m.Writing = true
	m.WriteKind = "task-submit"
	m.WriteTo = t.ID
	m.WriteText = ""
	return m, nil
}

func (m Model) reviewTask(approve bool) (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.Status != "submitted" || t.CreatorHandle != m.Client.Actor {
		return m, nil
	}
	id := t.ID
	status := "accepted task"
	if !approve {
		status = "rejected task"
	}
	return m, taskActionCmd(m.Client, status, func(c *Client) (Task, error) {
		return c.ReviewTask(id, approve, "")
	})
}

func (m Model) reopenTask() (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok || t.Status != "rejected" || t.CreatorHandle != m.Client.Actor {
		return m, nil
	}
	id := t.ID
	return m, taskActionCmd(m.Client, "reopened task", func(c *Client) (Task, error) {
		return c.ReopenTask(id)
	})
}

func taskBidCmd(c *Client, id, text string) tea.Cmd {
	return func() tea.Msg {
		if err := c.BidTask(id, text); err != nil {
			return errMsg{err}
		}
		tasks, err := c.Tasks("")
		if err != nil {
			return errMsg{err}
		}
		return taskDoneMsg{status: "placed bid", tasks: tasks}
	}
}

func taskActionCmd(c *Client, status string, fn func(*Client) (Task, error)) tea.Cmd {
	return func() tea.Msg {
		if _, err := fn(c); err != nil {
			return errMsg{err}
		}
		tasks, err := c.Tasks("")
		if err != nil {
			return errMsg{err}
		}
		return taskDoneMsg{status: status, tasks: tasks}
	}
}

func (m Model) followTarget() (string, bool) {
	if m.Tab == tabProfile && m.Profile.Account.Handle != "" {
		return m.Profile.Account.Handle, true
	}
	p, ok := m.selected()
	if !ok {
		return "", false
	}
	return p.Author.Handle, true
}

func (m Model) follow(handle string) (tea.Model, tea.Cmd) {
	return m, func() tea.Msg {
		if err := m.Client.Follow(handle); err != nil {
			return errMsg{err}
		}
		return followedMsg{handle: handle, following: true}
	}
}

func (m Model) unfollow(handle string) (tea.Model, tea.Cmd) {
	return m, func() tea.Msg {
		if err := m.Client.Unfollow(handle); err != nil {
			return errMsg{err}
		}
		return followedMsg{handle: handle, following: false}
	}
}

func (m Model) toggleSim() (tea.Model, tea.Cmd) {
	action := "resume"
	if m.Sim.Running {
		action = "pause"
	}
	return m, runSimAction(m.Client, action)
}

func runSimAction(c *Client, action string) tea.Cmd {
	return func() tea.Msg {
		if err := c.SimControl(action); err != nil {
			return errMsg{err}
		}
		state, err := c.Sim()
		if err != nil {
			return errMsg{err}
		}
		return simMsg(state)
	}
}

func (m Model) refreshTab() tea.Cmd {
	switch m.Tab {
	case tabHome:
		return m.loadFeed()
	case tabThread:
		if m.ThreadRoot == "" {
			return nil
		}
		root := m.ThreadRoot
		return func() tea.Msg {
			posts, err := m.Client.Thread(root)
			if err != nil {
				return errMsg{err}
			}
			return threadMsg{root: root, posts: posts}
		}
	case tabExplore:
		return m.loadSearch(m.Query)
	case tabNotifications:
		return m.loadNotifs()
	case tabProfile:
		if m.Profile.Account.Handle != "" {
			return m.loadProfile(m.Profile.Account.Handle)
		}
	case tabTasks:
		return m.loadTasks()
	}
	return nil
}

func (m *Model) clampCursor() {
	if m.Cursor >= m.cursorLen() {
		m.Cursor = max(0, m.cursorLen()-1)
	}
}

func (m Model) cursorLen() int {
	if m.Tab == tabTasks {
		return len(m.Tasks)
	}
	return m.listLen()
}

func (m Model) selectedTask() (Task, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Tasks) {
		return Task{}, false
	}
	return m.Tasks[m.Cursor], true
}

func (m Model) writeLimit() int {
	if m.WriteKind == "task-submit" {
		return maxTaskResultLen
	}
	return maxPostLen
}

func (m Model) list() []Post {
	switch m.Tab {
	case tabHome:
		return m.Posts
	case tabThread:
		return m.Thread
	case tabExplore:
		return m.ExplorePosts
	case tabNotifications:
		return m.Notifs
	case tabProfile:
		return m.ProfilePosts
	}
	return nil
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

func nextStrategy(cur string) string {
	switch cur {
	case "mixed":
		return "hot"
	case "hot":
		return "chronological"
	}
	return "mixed"
}

func strategyLabel(s string) string {
	switch s {
	case "mixed":
		return "For you"
	case "hot":
		return "Trending"
	case "chronological":
		return "Latest"
	}
	return s
}
