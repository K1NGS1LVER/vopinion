package api

import (
	"net/http"
	"strconv"
	"strings"

	"vopinion/internal/domain"
)

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	found, err := s.st.SearchPosts(q, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	people, err := s.st.SearchAccounts(q, 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	viewer := s.viewerAccount(r, "")
	liked, reposted := s.viewerFlags(viewer)
	posts := make([]postDTO, 0, len(found))
	for _, p := range found {
		dto := toPostDTO(p)
		dto.Liked = liked[p.ID]
		dto.Reposted = reposted[p.ID]
		posts = append(posts, dto)
	}
	following := map[string]bool{}
	if viewer != nil {
		following, _ = s.st.FollowingSet(viewer.ID)
	}
	accounts := make([]accountDTO, 0, len(people))
	for _, a := range people {
		dto := toAccountDTO(a)
		dto.Following = following[a.ID]
		accounts = append(accounts, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":  q,
		"posts":  posts,
		"people": accounts,
	})
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	var acct *domain.Account
	if viewerHandle := r.URL.Query().Get("viewer"); viewerHandle != "" {
		found, err := s.st.AccountByHandle(viewerHandle)
		if err != nil {
			writeErr(w, http.StatusNotFound, "unknown viewer "+viewerHandle)
			return
		}
		acct = &found
	} else {
		acct = s.viewerAccount(r, "dan")
		if acct == nil {
			writeErr(w, http.StatusNotFound, "unknown viewer dan")
			return
		}
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	mentions, err := s.st.MentionsOf(acct.ID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := s.postDTOs(mentions, acct)
	tasks, err := s.st.TaskNotifications(acct.ID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	taskOut := make([]taskDTO, 0, len(tasks))
	for _, t := range tasks {
		taskOut = append(taskOut, toTaskDTO(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"viewer": acct.Handle,
		"count":  len(out),
		"posts":  out,
		"tasks":  taskOut,
	})
}
