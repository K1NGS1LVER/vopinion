package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
	"vopinion/internal/media"
)

type postRequest struct {
	Text        string `json:"text"`
	ParentID    string `json:"parent_id"`
	MediaPrompt string `json:"media_prompt"`
	MediaAlt    string `json:"media_alt"`
}

func (s *Server) actorFor(w http.ResponseWriter, r *http.Request) (domain.Account, bool) {
	actor, ok, err := s.actor(r)
	if !ok || err != nil {
		msg := "missing actor"
		if err != nil {
			msg = err.Error()
		}
		writeErr(w, s.actorStatus(), msg)
		return domain.Account{}, false
	}
	return actor, true
}

func decodePost(r *http.Request) (postRequest, error) {
	var req postRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&req); err != nil {
		return postRequest{}, err
	}
	req.Text = strings.Join(strings.Fields(req.Text), " ")
	return req, nil
}

func (s *Server) createPost(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	req, err := decodePost(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Text == "" {
		writeErr(w, http.StatusBadRequest, "text is required")
		return
	}
	if runes := []rune(req.Text); len(runes) > 280 {
		req.Text = string(runes[:280])
	}

	now := time.Now()
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  actor.ID,
		Text:      req.Text,
		CreatedAt: now,
	}

	switch {
	case req.ParentID == "":
		post.Kind = domain.PostPost
		post.RootID = post.ID
	case true:
		parent, err := s.st.PostByID(req.ParentID)
		if err != nil {
			writeErr(w, http.StatusNotFound, "unknown parent post")
			return
		}
		if parent.AuthorID == actor.ID {
			writeErr(w, http.StatusBadRequest, "cannot reply to yourself")
			return
		}
		depth, err := s.st.ReplyDepth(parent.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if depth >= 4 {
			writeErr(w, http.StatusBadRequest, "reply chain too deep")
			return
		}
		post.Kind = domain.PostReply
		post.ParentID = parent.ID
		post.RootID = parent.RootID
		if post.RootID == "" {
			post.RootID = parent.ID
		}
	}

	var job media.Job
	if req.MediaPrompt != "" && s.opts.Media != nil {
		m := domain.Media{
			ID:        domain.NewID("md"),
			Prompt:    req.MediaPrompt,
			Alt:       req.MediaAlt,
			Status:    domain.MediaPending,
			CreatedAt: now,
		}
		if err := s.st.CreateMedia(m); err == nil {
			post.MediaID = m.ID
			job = media.Job{MediaID: m.ID, PostID: post.ID, Prompt: m.Prompt, Alt: m.Alt}
		}
	}

	if err := s.st.CreateSignedPost(post); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job.MediaID != "" && s.opts.Media != nil {
		s.opts.Media.Enqueue(job)
	}
	if post.Kind == domain.PostReply {
		if err := s.st.IncrementPostCount(post.ParentID, "reply_count"); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	saved, err := s.st.PostByID(post.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toPostDTO(saved))
}

func (s *Server) likePost(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	post, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown post")
		return
	}
	inserted, err := s.st.Like(actor.ID, post.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !inserted {
		writeErr(w, http.StatusConflict, "already liked")
		return
	}
	if err := s.st.IncrementPostCount(post.ID, "like_count"); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"liked": true, "post_id": post.ID})
}

func (s *Server) repostPost(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	post, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown post")
		return
	}
	already, err := s.st.HasReposted(actor.ID, post.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if already {
		writeErr(w, http.StatusConflict, "already reposted")
		return
	}
	repost := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  actor.ID,
		Kind:      domain.PostRepost,
		QuotedID:  post.ID,
		CreatedAt: time.Now(),
	}
	repost.RootID = repost.ID
	if err := s.st.CreateSignedPost(repost); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.st.IncrementPostCount(post.ID, "repost_count"); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reposted":     true,
		"post_id":      post.ID,
		"repost_count": post.RepostCount + 1,
	})
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	target, err := s.st.AccountByHandle(chi.URLParam(r, "handle"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown account")
		return
	}
	if target.ID == actor.ID {
		writeErr(w, http.StatusBadRequest, "cannot follow yourself")
		return
	}
	already, err := s.st.IsFollowing(actor.ID, target.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if already {
		writeErr(w, http.StatusConflict, "already following")
		return
	}
	if err := s.st.Follow(actor.ID, target.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"following": true, "handle": target.Handle})
}

func (s *Server) unfollow(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	target, err := s.st.AccountByHandle(chi.URLParam(r, "handle"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown account")
		return
	}
	if target.ID == actor.ID {
		writeErr(w, http.StatusBadRequest, "cannot unfollow yourself")
		return
	}
	following, err := s.st.IsFollowing(actor.ID, target.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !following {
		writeErr(w, http.StatusConflict, "not following")
		return
	}
	if err := s.st.Unfollow(actor.ID, target.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"following": false, "handle": target.Handle})
}
