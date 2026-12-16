package web

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/api"
	"vopinion/internal/domain"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

const themeCookie = "vp_theme"

//go:embed static
var staticFiles embed.FS

var indexHTML = func() []byte {
	data, err := fs.ReadFile(staticFiles, "static/app/index.html")
	if err != nil {
		panic(err)
	}
	return data
}()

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
		files := http.FileServer(http.FS(staticFS))
		r.Handle("/static/*", http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.Contains(req.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, req)
		})))
	}

	apiHandler := api.NewWithOptions(st, api.Options{Control: control})
	r.Handle("/api/*", apiHandler)
	r.Get("/healthz", apiHandler.ServeHTTP)

	r.Get("/theme", s.setTheme)
	r.Post("/sim/pause", s.pause)
	r.Post("/sim/resume", s.resume)
	r.Post("/sim/step", s.step)

	for _, path := range []string{"/", "/explore", "/notifications", "/sim", "/login", "/register", "/p/{id}", "/u/{handle}"} {
		r.Get(path, s.spa)
	}
	r.NotFound(s.spa)
	return r
}

func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	theme := themeFromCookie("")
	if c, err := r.Cookie(themeCookie); err == nil {
		theme = themeFromCookie(c.Value)
	}
	html := strings.Replace(string(indexHTML), `data-theme="dim"`, `data-theme="`+theme+`"`, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(html))
}

func themeFromCookie(value string) string {
	switch value {
	case "light", "dim", "dark":
		return value
	}
	return "dim"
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
