package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
)

func (s *Server) mediaMeta(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.MediaByID(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown media")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        m.ID,
		"status":    m.Status,
		"prompt":    m.Prompt,
		"alt":       m.Alt,
		"generator": m.Generator,
		"width":     m.Width,
		"height":    m.Height,
		"url":       "/api/media/" + m.ID + "/raw",
	})
}

func (s *Server) mediaRaw(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.MediaByID(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown media")
		return
	}

	switch m.Status {
	case domain.MediaPending:
		writeErr(w, http.StatusAccepted, "still generating")
		return
	case domain.MediaFailed:
		writeErr(w, http.StatusNotFound, "generation failed")
		return
	}

	if m.Path == "" {
		writeErr(w, http.StatusNotFound, "media has no file")
		return
	}
	f, err := os.Open(m.Path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "media file missing")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", mimeForPath(m.Path))
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	http.ServeContent(w, r, filepath.Base(m.Path), m.CreatedAt, f)
}

func mimeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg":
		return "image/svg+xml"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
