package api

import (
	"net/http"
	"strconv"
	"time"

	"vopinion/internal/sim"
)

func (s *Server) digest(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	budget := 800
	if v := r.URL.Query().Get("max_tokens"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 8000 {
			budget = n
		}
	}

	posts, err := s.st.Timeline(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	text, tokens, truncated := sim.RenderDigestLimited(posts, time.Now(), budget)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Digest-Tokens", strconv.Itoa(tokens))
	if truncated {
		w.Header().Set("X-Digest-Truncated", "true")
	} else {
		w.Header().Set("X-Digest-Truncated", "false")
	}
	_, _ = w.Write([]byte(text))
}
