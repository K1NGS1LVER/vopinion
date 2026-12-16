package api

import (
	"net/http"
	"strconv"
	"strings"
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

	posts := make([]postDTO, 0, len(found))
	for _, p := range found {
		posts = append(posts, toPostDTO(p))
	}
	accounts := make([]accountDTO, 0, len(people))
	for _, a := range people {
		accounts = append(accounts, toAccountDTO(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":  q,
		"posts":  posts,
		"people": accounts,
	})
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	viewer := r.URL.Query().Get("viewer")
	if viewer == "" {
		viewer = "dan"
	}
	acct, err := s.st.AccountByHandle(viewer)
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown viewer "+viewer)
		return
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
	out := make([]postDTO, 0, len(mentions))
	for _, p := range mentions {
		out = append(out, toPostDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"viewer": acct.Handle,
		"count":  len(out),
		"posts":  out,
	})
}
