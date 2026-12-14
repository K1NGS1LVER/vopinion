package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
)

func (s *Server) buildPage(r *http.Request, active string) pageData {
	p := pageData{User: s.currentUser(r), Active: active, Theme: "dim"}
	if c, err := r.Cookie(themeCookie); err == nil {
		p.Theme = themeFromCookie(c.Value)
	}

	p.Nav = []navItem{
		{Label: "Home", Href: "/", Icon: "home", Active: active == "home"},
		{Label: "Explore", Href: "/explore", Icon: "search", Active: active == "explore"},
		{Label: "Notifications", Href: "/notifications", Icon: "bell", Active: active == "notifications"},
		{Label: "Profile", Href: profileHref(p.User), Icon: "user", Active: active == "profile"},
		{Label: "Sim", Href: "/sim", Icon: "activity", Active: active == "sim"},
	}

	if trending, err := s.st.Trending(5); err == nil {
		p.Rail.Trending = trending
	}

	if accounts, err := s.st.ListAccounts(); err == nil {
		following := map[string]bool{}
		if p.User != nil {
			if f, err := s.st.FollowingSet(p.User.ID); err == nil {
				following = f
			}
		}
		for _, a := range accounts {
			if a.Kind != domain.KindAgent {
				continue
			}
			if p.User != nil && a.ID == p.User.ID {
				continue
			}
			if following[a.ID] {
				continue
			}
			p.Rail.Suggestions = append(p.Rail.Suggestions, a)
			if len(p.Rail.Suggestions) == 3 {
				break
			}
		}
	}

	if state, err := s.st.SimState(); err == nil {
		p.Rail.Sim = state
	}
	if s.control != nil {
		p.Rail.Sim = s.control.State()
	}

	if usage, err := s.st.TokenUsageByModel(time.Now().UTC().Format("2006-01-02")); err == nil {
		for _, v := range usage {
			p.Rail.TokensIn += v[0]
			p.Rail.TokensOut += v[1]
			p.Rail.Calls += v[2]
		}
	}
	return p
}

func minRowID(posts []domain.PostView) int64 {
	var min int64
	for _, p := range posts {
		if min == 0 || p.RowID < min {
			min = p.RowID
		}
	}
	return min
}

func (s *Server) likePost(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	if user == nil {
		http.Error(w, "log in to like", http.StatusUnauthorized)
		return
	}
	post, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "unknown post", http.StatusNotFound)
		return
	}
	if inserted, err := s.st.Like(user.ID, post.ID); err == nil && inserted {
		_ = s.st.IncrementPostCount(post.ID, "like_count")
	}
	updated, err := s.st.PostByID(post.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ActionRow(updated, user).Render(r.Context(), w)
}

func (s *Server) repostPost(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	if user == nil {
		http.Error(w, "log in to repost", http.StatusUnauthorized)
		return
	}
	post, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "unknown post", http.StatusNotFound)
		return
	}

	already, err := s.st.HasReposted(user.ID, post.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !already {
		repost := domain.Post{
			ID:        domain.NewID("p"),
			AuthorID:  user.ID,
			Kind:      domain.PostRepost,
			QuotedID:  post.ID,
			CreatedAt: time.Now(),
		}
		repost.RootID = repost.ID
		if err := s.st.CreateSignedPost(repost); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = s.st.IncrementPostCount(post.ID, "repost_count")
	}

	updated, err := s.st.PostByID(post.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ActionRow(updated, user).Render(r.Context(), w)
}

func (s *Server) replyPost(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	postID := chi.URLParam(r, "id")
	parent, err := s.st.PostByID(postID)
	if err != nil {
		http.Error(w, "unknown post", http.StatusNotFound)
		return
	}
	if parent.AuthorID == user.ID {
		http.Error(w, "cannot reply to yourself", http.StatusBadRequest)
		return
	}
	depth, err := s.st.ReplyDepth(parent.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if depth >= 4 {
		http.Error(w, "reply chain too deep", http.StatusBadRequest)
		return
	}

	text := strings.Join(strings.Fields(r.FormValue("text")), " ")
	if text == "" {
		http.Redirect(w, r, "/p/"+postID, http.StatusSeeOther)
		return
	}
	if runes := []rune(text); len(runes) > 280 {
		text = string(runes[:280])
	}

	root := parent.RootID
	if root == "" {
		root = parent.ID
	}
	reply := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  user.ID,
		ParentID:  parent.ID,
		RootID:    root,
		Kind:      domain.PostReply,
		Text:      text,
		CreatedAt: time.Now(),
	}
	if err := s.st.CreateSignedPost(reply); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = s.st.IncrementPostCount(parent.ID, "reply_count")
	http.Redirect(w, r, "/p/"+postID, http.StatusSeeOther)
}

func (s *Server) followUser(w http.ResponseWriter, r *http.Request) {
	s.setFollow(w, r, true)
}

func (s *Server) unfollowUser(w http.ResponseWriter, r *http.Request) {
	s.setFollow(w, r, false)
}

func (s *Server) setFollow(w http.ResponseWriter, r *http.Request, follow bool) {
	user := s.currentUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	target, err := s.st.AccountByHandle(chi.URLParam(r, "handle"))
	if err != nil {
		http.Error(w, "unknown account", http.StatusNotFound)
		return
	}
	if target.ID == user.ID {
		http.Redirect(w, r, returnTo(r), http.StatusSeeOther)
		return
	}
	if follow {
		_ = s.st.Follow(user.ID, target.ID)
	} else {
		_ = s.st.Unfollow(user.ID, target.ID)
	}
	http.Redirect(w, r, returnTo(r), http.StatusSeeOther)
}

func returnTo(r *http.Request) string {
	next := strings.TrimSpace(r.FormValue("next"))
	if next == "" {
		next = r.Referer()
		if i := strings.Index(next, "://"); i >= 0 {
			rest := next[i+3:]
			if j := strings.Index(rest, "/"); j >= 0 {
				next = rest[j:]
			} else {
				next = "/"
			}
		}
	}
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	return next
}

func (s *Server) setTheme(w http.ResponseWriter, r *http.Request) {
	theme := themeFromCookie(r.URL.Query().Get("set"))
	http.SetCookie(w, &http.Cookie{
		Name:     themeCookie,
		Value:    theme,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   365 * 24 * 60 * 60,
	})
	next := r.URL.Query().Get("next")
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) explorePage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "explore")
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	tab := r.URL.Query().Get("tab")
	if tab != "people" {
		tab = "posts"
	}

	var posts []domain.PostView
	var people []domain.Account

	if query == "" {
		if trending, err := s.st.Trending(20); err == nil {
			posts = trending
		}
	} else {
		if found, err := s.st.SearchPosts(query, 50); err == nil {
			posts = found
		}
	}
	if found, err := s.st.SearchAccounts(query, 20); err == nil {
		people = found
	}

	ExplorePage(p, query, tab, posts, people).Render(r.Context(), w)
}

func (s *Server) notificationsPage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "notifications")
	var mentions []domain.PostView
	if p.User != nil {
		if found, err := s.st.MentionsOf(p.User.ID, 50); err == nil {
			mentions = found
		}
	}
	NotificationsPage(p, mentions).Render(r.Context(), w)
}
