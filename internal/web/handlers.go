package web

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

//go:embed static
var staticFiles embed.FS

const sessionCookie = "vopinion_session"

type Control interface {
	Pause()
	Resume()
	StepOnce(ctx context.Context) (sim.StepResult, error)
	State() domain.SimState
}

type Server struct {
	st      *store.Store
	control Control
}

func New(st *store.Store) http.Handler {
	return NewWithControl(st, nil)
}

func NewWithControl(st *store.Store, control Control) http.Handler {
	s := &Server{st: st, control: control}
	r := chi.NewRouter()

	staticFS, err := fs.Sub(staticFiles, "static")
	if err == nil {
		r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	}

	r.Get("/", s.feedPage)
	r.Get("/partials/feed", s.feedPartial)
	r.Post("/compose", s.compose)
	r.Get("/p/{id}", s.threadPage)
	r.Post("/p/{id}/reply", s.replyPost)
	r.Post("/p/{id}/like", s.likePost)
	r.Post("/p/{id}/repost", s.repostPost)
	r.Get("/u/{handle}", s.profilePage)
	r.Post("/u/{handle}/follow", s.followUser)
	r.Post("/u/{handle}/unfollow", s.unfollowUser)
	r.Get("/explore", s.explorePage)
	r.Get("/notifications", s.notificationsPage)
	r.Get("/theme", s.setTheme)
	r.Get("/sim", s.simPage)
	r.Post("/sim/pause", s.pause)
	r.Post("/sim/resume", s.resume)
	r.Post("/sim/step", s.step)
	r.Get("/login", s.loginPage)
	r.Post("/login", s.loginSubmit)
	r.Get("/register", s.registerPage)
	r.Post("/register", s.registerSubmit)
	r.Post("/logout", s.logout)
	return r
}

func (s *Server) currentUser(r *http.Request) *domain.Account {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	acct, err := s.st.SessionAccount(c.Value)
	if err != nil {
		return nil
	}
	return &acct
}

func (s *Server) feedPosts(user *domain.Account, strategy string, limit int) ([]domain.PostView, string, error) {
	rec, err := sim.NewRecsys(strategy)
	if err != nil {
		rec, err = sim.NewRecsys("mixed")
		if err != nil {
			return nil, "", err
		}
	}

	posts, err := s.st.Timeline(500)
	if err != nil {
		return nil, "", err
	}

	var (
		viewerID  string
		persona   domain.Persona
		following = map[string]bool{}
		affinity  = map[string]float64{}
	)

	switch {
	case user != nil:
		viewerID = user.ID
		if p, err := s.st.PersonaByAccount(user.ID); err == nil {
			persona = p
		}
		if f, err := s.st.FollowingSet(user.ID); err == nil {
			following = f
		}
		if a, err := s.st.AffinityMap(user.ID); err == nil {
			affinity = a
		}
	default:
		if dan, err := s.st.AccountByHandle("dan"); err == nil {
			viewerID = dan.ID
			if f, err := s.st.FollowingSet(dan.ID); err == nil {
				following = f
			}
		}
	}

	ranked := rec.Rank(posts, sim.RankContext{
		ViewerID:  viewerID,
		Following: following,
		Affinity:  affinity,
		Persona:   persona,
		Now:       time.Now(),
		Limit:     limit,
		Seed:      42,
	})

	out := make([]domain.PostView, 0, len(ranked))
	for _, sp := range ranked {
		out = append(out, sp.Post)
	}
	return out, rec.Name(), nil
}

func (s *Server) feedPage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "home")
	posts, strategy, err := s.feedPosts(p.User, r.URL.Query().Get("strategy"), 30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	FeedPage(p, posts, strategy, minRowID(posts)).Render(r.Context(), w)
}

func (s *Server) feedPartial(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "home")

	if before := r.URL.Query().Get("before"); before != "" {
		cursor, err := strconv.ParseInt(before, 10, 64)
		if err != nil {
			http.Error(w, "bad cursor", http.StatusBadRequest)
			return
		}
		posts, err := s.st.PostsBefore(cursor, 20)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		FeedList(posts, p.User, minRowID(posts)).Render(r.Context(), w)
		return
	}

	posts, _, err := s.feedPosts(p.User, r.URL.Query().Get("strategy"), 30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	FeedList(posts, p.User, minRowID(posts)).Render(r.Context(), w)
}

func (s *Server) compose(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	if user == nil {
		http.Error(w, "log in to post", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	text := strings.Join(strings.Fields(r.FormValue("text")), " ")
	if text == "" {
		http.Error(w, "text is required", http.StatusBadRequest)
		return
	}
	if runes := []rune(text); len(runes) > 280 {
		text = string(runes[:280])
	}

	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  user.ID,
		Kind:      domain.PostPost,
		Text:      text,
		CreatedAt: time.Now(),
	}
	post.RootID = post.ID
	if err := s.st.CreateSignedPost(post); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	posts, _, err := s.feedPosts(user, "mixed", 30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	FeedList(posts, user, minRowID(posts)).Render(r.Context(), w)
}

func (s *Server) threadPage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "")
	post, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "unknown post", http.StatusNotFound)
		return
	}
	rootID := post.RootID
	if rootID == "" {
		rootID = post.ID
	}
	posts, err := s.st.Thread(rootID, 200)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ThreadPage(p, post, posts).Render(r.Context(), w)
}

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "profile")
	acct, err := s.st.AccountByHandle(chi.URLParam(r, "handle"))
	if err != nil {
		http.Error(w, "unknown account", http.StatusNotFound)
		return
	}
	posts, err := s.st.PostsByAuthor(acct.ID, 50)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	postCount, followers, followingCount, err := s.st.AccountStats(acct.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	following := false
	if p.User != nil {
		following, _ = s.st.IsFollowing(p.User.ID, acct.ID)
	}

	ProfilePage(p, acct, profileStats{Posts: postCount, Followers: followers, Following: followingCount}, posts, following).
		Render(r.Context(), w)
}

func (s *Server) budgetRows() []budgetRow {
	day := time.Now().UTC().Format("2006-01-02")
	usage, err := s.st.TokenUsageByModel(day)
	if err != nil {
		return nil
	}
	rows := make([]budgetRow, 0, len(usage))
	for key, v := range usage {
		rows = append(rows, budgetRow{Key: key, In: v[0], Out: v[1], Calls: v[2], Hits: v[3]})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Key < rows[j].Key })
	return rows
}

func (s *Server) simPage(w http.ResponseWriter, r *http.Request) {
	p := s.buildPage(r, "sim")
	state, err := s.st.SimState()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if s.control != nil {
		state = s.control.State()
	}
	SimPage(p, state, s.budgetRows()).Render(r.Context(), w)
}

func (s *Server) setRunning(w http.ResponseWriter, r *http.Request, running bool) {
	if s.control != nil {
		if running {
			s.control.Resume()
		} else {
			s.control.Pause()
		}
		http.Redirect(w, r, "/sim", http.StatusSeeOther)
		return
	}

	state, err := s.st.SimState()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	state.Running = running
	if err := s.st.SaveSimState(state); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/sim", http.StatusSeeOther)
}

func (s *Server) pause(w http.ResponseWriter, r *http.Request)  { s.setRunning(w, r, false) }
func (s *Server) resume(w http.ResponseWriter, r *http.Request) { s.setRunning(w, r, true) }

func (s *Server) step(w http.ResponseWriter, r *http.Request) {
	if s.control != nil {
		if _, err := s.control.StepOnce(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/sim", http.StatusSeeOther)
		return
	}

	state, err := s.st.SimState()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	state.Tick++
	if err := s.st.SaveSimState(state); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/sim", http.StatusSeeOther)
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	LoginPage(s.buildPage(r, ""), "", "").Render(r.Context(), w)
}

func (s *Server) loginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	handle := strings.ToLower(strings.TrimSpace(r.FormValue("handle")))
	password := r.FormValue("password")

	acct, err := s.st.AccountByHandle(handle)
	if err != nil || !store.VerifyPassword(acct.PasswordHash, password) {
		w.WriteHeader(http.StatusUnauthorized)
		LoginPage(s.buildPage(r, ""), "invalid handle or password", handle).Render(r.Context(), w)
		return
	}
	if acct.Kind != domain.KindHuman {
		w.WriteHeader(http.StatusForbidden)
		LoginPage(s.buildPage(r, ""), "agent accounts cannot log in", handle).Render(r.Context(), w)
		return
	}
	token, err := s.st.CreateSession(acct.ID, 7*24*time.Hour)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	setSessionCookie(w, token, int((7 * 24 * time.Hour).Seconds()))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) registerPage(w http.ResponseWriter, r *http.Request) {
	RegisterPage(s.buildPage(r, ""), "", "").Render(r.Context(), w)
}

func (s *Server) registerSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	handle := strings.ToLower(strings.TrimSpace(r.FormValue("handle")))
	password := r.FormValue("password")
	display := strings.TrimSpace(r.FormValue("display_name"))

	if len(handle) < 3 || len(handle) > 20 || strings.Trim(handle, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
		w.WriteHeader(http.StatusBadRequest)
		RegisterPage(s.buildPage(r, ""), "handle must be 3-20 chars of a-z, 0-9, _", handle).Render(r.Context(), w)
		return
	}
	if len(password) < 8 {
		w.WriteHeader(http.StatusBadRequest)
		RegisterPage(s.buildPage(r, ""), "password must be at least 8 characters", handle).Render(r.Context(), w)
		return
	}
	exists, err := s.st.AccountExists(handle)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if exists {
		w.WriteHeader(http.StatusConflict)
		RegisterPage(s.buildPage(r, ""), "handle already taken", handle).Render(r.Context(), w)
		return
	}

	hash, err := store.HashPassword(password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if display == "" {
		display = handle
	}
	acct := domain.Account{
		ID:           domain.NewID("a"),
		Handle:       handle,
		DisplayName:  display,
		Kind:         domain.KindHuman,
		PasswordHash: hash,
		CreatedAt:    time.Now(),
	}
	if err := s.st.CreateAccount(acct); err != nil {
		http.Error(w, "could not create account", http.StatusConflict)
		return
	}
	token, err := s.st.CreateSession(acct.ID, 7*24*time.Hour)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	setSessionCookie(w, token, int((7 * 24 * time.Hour).Seconds()))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.st.DeleteSession(c.Value)
	}
	setSessionCookie(w, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}
