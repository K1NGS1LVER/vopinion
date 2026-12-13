package api

import (
	"context"
	"net/http"

	"vopinion/internal/domain"
	"vopinion/internal/sim"
)

type SimControl interface {
	Pause()
	Resume()
	StepOnce(ctx context.Context) (sim.StepResult, error)
	State() domain.SimState
}

func (s *Server) control() SimControl {
	if s.opts.Control == nil {
		return nil
	}
	return s.opts.Control
}

func (s *Server) simPause(w http.ResponseWriter, r *http.Request) {
	ctrl := s.control()
	if ctrl == nil {
		writeErr(w, http.StatusNotImplemented, "sim control not enabled; run serve --sim")
		return
	}
	ctrl.Pause()
	writeJSON(w, http.StatusOK, ctrl.State())
}

func (s *Server) simResume(w http.ResponseWriter, r *http.Request) {
	ctrl := s.control()
	if ctrl == nil {
		writeErr(w, http.StatusNotImplemented, "sim control not enabled; run serve --sim")
		return
	}
	ctrl.Resume()
	writeJSON(w, http.StatusOK, ctrl.State())
}

func (s *Server) simStep(w http.ResponseWriter, r *http.Request) {
	ctrl := s.control()
	if ctrl == nil {
		writeErr(w, http.StatusNotImplemented, "sim control not enabled; run serve --sim")
		return
	}
	res, err := ctrl.StepOnce(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":    res.Tick,
		"due":     res.Due,
		"turns":   res.Turns,
		"actions": res.Actions,
		"skipped": res.Skipped,
		"errors":  res.Errors,
		"state":   ctrl.State(),
	})
}
