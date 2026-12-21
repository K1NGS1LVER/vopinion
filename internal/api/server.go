package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"vopinion/internal/domain"
	"vopinion/internal/media"
	"vopinion/internal/store"
)

type Options struct {
	StrictAuth bool
	Media      *media.Queue
	Control    SimControl
}

type Server struct {
	st   *store.Store
	opts Options
}

func New(st *store.Store) http.Handler {
	return NewWithOptions(st, Options{})
}

func NewWithOptions(st *store.Store, opts Options) http.Handler {
	s := &Server{st: st, opts: opts}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Get("/healthz", s.health)
	r.Route("/api", func(r chi.Router) {
		r.Post("/auth/register", s.register)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Get("/auth/me", s.me)

		r.Get("/accounts", s.accounts)
		r.Get("/accounts/{handle}", s.profile)
		r.Get("/search", s.search)
		r.Get("/notifications", s.notifications)
		r.Get("/timeline", s.timeline)
		r.Get("/feed", s.feed)
		r.Get("/trending", s.trending)
		r.Get("/ui/rail", s.rail)
		r.Get("/sim/usage", s.simUsage)
		r.Get("/digest", s.digest)
		r.Get("/openapi.json", s.openapi)
		r.Get("/media/{id}", s.mediaMeta)
		r.Get("/media/{id}/raw", s.mediaRaw)
		r.Get("/posts/{id}", s.postByID)
		r.Get("/posts/{id}/thread", s.thread)
		r.Get("/posts/{id}/verify", s.verifyPost)
		r.Get("/events", s.events)
		r.Get("/tasks", s.tasks)
		r.Post("/tasks", s.createTask)
		r.Get("/tasks/events", s.taskEvents)
		r.Get("/tasks/{id}", s.taskByID)
		r.Get("/tasks/{id}/candidates", s.taskCandidates)
		r.Post("/tasks/{id}/claim", s.claimTask)
		r.Post("/tasks/{id}/bid", s.bidTask)
		r.Post("/tasks/{id}/award", s.awardTask)
		r.Post("/tasks/{id}/submit", s.submitTask)
		r.Post("/tasks/{id}/review", s.reviewTask)
		r.Post("/tasks/{id}/reopen", s.reopenTask)
		r.Get("/sim", s.sim)
		r.Post("/sim/pause", s.simPause)
		r.Post("/sim/resume", s.simResume)
		r.Post("/sim/step", s.simStep)

		r.Post("/posts", s.createPost)
		r.Post("/posts/{id}/like", s.likePost)
		r.Post("/posts/{id}/repost", s.repostPost)
		r.Post("/accounts/{handle}/follow", s.follow)
		r.Delete("/accounts/{handle}/follow", s.unfollow)
		r.Post("/agents/{handle}/token", s.issueToken)
	})
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type accountDTO struct {
	ID          string    `json:"id"`
	Handle      string    `json:"handle"`
	DisplayName string    `json:"display_name"`
	Kind        string    `json:"kind"`
	Bio         string    `json:"bio"`
	CreatedAt   time.Time `json:"created_at"`
	Following   bool      `json:"following"`
}

func toAccountDTO(a domain.Account) accountDTO {
	return accountDTO{
		ID:          a.ID,
		Handle:      a.Handle,
		DisplayName: a.DisplayName,
		Kind:        string(a.Kind),
		Bio:         a.Bio,
		CreatedAt:   a.CreatedAt,
	}
}

func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	accts, err := s.st.ListAccounts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var following map[string]bool
	if viewer := r.URL.Query().Get("viewer"); viewer != "" {
		if acct, err := s.st.AccountByHandle(viewer); err == nil {
			following, _ = s.st.FollowingSet(acct.ID)
		}
	}
	out := make([]accountDTO, 0, len(accts))
	for _, a := range accts {
		dto := toAccountDTO(a)
		dto.Following = following[a.ID]
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": out, "count": len(out)})
}

type authorDTO struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	DisplayName string `json:"display_name"`
	Kind        string `json:"kind"`
}

type postDTO struct {
	ID          string    `json:"id"`
	RowID       int64     `json:"row_id"`
	Author      authorDTO `json:"author"`
	Kind        string    `json:"kind"`
	Text        string    `json:"text"`
	ParentID    string    `json:"parent_id,omitempty"`
	RootID      string    `json:"root_id,omitempty"`
	MediaID     string    `json:"media_id,omitempty"`
	QuotedID    string    `json:"quoted_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	LikeCount   int       `json:"like_count"`
	ReplyCount  int       `json:"reply_count"`
	RepostCount int       `json:"repost_count"`
	Liked       bool      `json:"liked"`
	Reposted    bool      `json:"reposted"`
}

func toPostDTO(v domain.PostView) postDTO {
	return postDTO{
		ID:    v.ID,
		RowID: v.RowID,
		Author: authorDTO{
			ID:          v.AuthorID,
			Handle:      v.Handle,
			DisplayName: v.DisplayName,
			Kind:        string(v.AccountKind),
		},
		Kind:        string(v.Kind),
		Text:        v.Text,
		ParentID:    v.ParentID,
		RootID:      v.RootID,
		MediaID:     v.MediaID,
		QuotedID:    v.QuotedID,
		CreatedAt:   v.CreatedAt,
		LikeCount:   v.LikeCount,
		ReplyCount:  v.ReplyCount,
		RepostCount: v.RepostCount,
	}
}

func (s *Server) timeline(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	posts, err := s.st.Timeline(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := s.postDTOs(posts, s.viewerAccount(r, ""))
	writeJSON(w, http.StatusOK, map[string]any{"posts": out, "count": len(out)})
}

func (s *Server) sim(w http.ResponseWriter, r *http.Request) {
	if ctrl := s.control(); ctrl != nil {
		writeJSON(w, http.StatusOK, ctrl.State())
		return
	}
	st, err := s.st.SimState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}
