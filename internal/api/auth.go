package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

const sessionCookie = "vopinion_session"

var (
	errUnauthenticated = errors.New("authentication required")
	errUnknownActor    = errors.New("unknown actor")
)

var handlePattern = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)

func (s *Server) actorStatus() int {
	if s.opts.StrictAuth {
		return http.StatusUnauthorized
	}
	return http.StatusBadRequest
}

func (s *Server) actor(r *http.Request) (domain.Account, bool, error) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if acct, err := s.st.SessionAccount(c.Value); err == nil {
			return acct, true, nil
		}
	}

	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		if acct, err := s.st.AgentTokenAccount(token); err == nil {
			return acct, true, nil
		}
	}

	if !s.opts.StrictAuth {
		handle := r.URL.Query().Get("as")
		if handle == "" {
			handle = r.Header.Get("X-Actor")
		}
		if handle != "" {
			acct, err := s.st.AccountByHandle(handle)
			if err != nil {
				return domain.Account{}, false, errUnknownActor
			}
			return acct, true, nil
		}
	}

	return domain.Account{}, false, errUnauthenticated
}

type authRequest struct {
	Handle      string `json:"handle"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (s *Server) issueSession(w http.ResponseWriter, accountID string) error {
	token, err := s.st.CreateSession(accountID, 7*24*time.Hour)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((7 * 24 * time.Hour).Seconds()),
	})
	return nil
}

func decodeAuth(r *http.Request, req *authRequest) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(req)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := decodeAuth(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Handle = strings.ToLower(strings.TrimSpace(req.Handle))
	if !handlePattern.MatchString(req.Handle) {
		writeErr(w, http.StatusBadRequest, "handle must be 3-20 chars of a-z, 0-9, _")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	exists, err := s.st.AccountExists(req.Handle)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if exists {
		writeErr(w, http.StatusConflict, "handle already taken")
		return
	}

	hash, err := store.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	display := strings.TrimSpace(req.DisplayName)
	if display == "" {
		display = req.Handle
	}

	acct := domain.Account{
		ID:           domain.NewID("a"),
		Handle:       req.Handle,
		DisplayName:  display,
		Kind:         domain.KindHuman,
		PasswordHash: hash,
		CreatedAt:    time.Now(),
	}
	if err := s.st.CreateAccount(acct); err != nil {
		writeErr(w, http.StatusConflict, "could not create account")
		return
	}
	if err := s.issueSession(w, acct.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toAccountDTO(acct))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := decodeAuth(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Handle = strings.ToLower(strings.TrimSpace(req.Handle))

	acct, err := s.st.AccountByHandle(req.Handle)
	if err != nil || !store.VerifyPassword(acct.PasswordHash, req.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if acct.Kind != domain.KindHuman {
		writeErr(w, http.StatusForbidden, "agent accounts cannot log in")
		return
	}
	if err := s.issueSession(w, acct.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toAccountDTO(acct))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		_ = s.st.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"logged_out": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	acct, ok, err := s.actor(r)
	if !ok || err != nil {
		writeErr(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	writeJSON(w, http.StatusOK, toAccountDTO(acct))
}

func (s *Server) issueToken(w http.ResponseWriter, r *http.Request) {
	actor, ok, err := s.actor(r)
	if !ok || err != nil {
		writeErr(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	if actor.Kind != domain.KindHuman {
		writeErr(w, http.StatusForbidden, "only human accounts can issue agent tokens")
		return
	}

	target, err := s.st.AccountByHandle(chi.URLParam(r, "handle"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown agent")
		return
	}
	if target.Kind != domain.KindAgent {
		writeErr(w, http.StatusBadRequest, "tokens are only issued for agent accounts")
		return
	}
	if target.OwnerID != "" && target.OwnerID != actor.ID {
		writeErr(w, http.StatusForbidden, "you do not own this agent")
		return
	}

	label := strings.TrimSpace(r.URL.Query().Get("label"))
	if label == "" {
		label = "default"
	}

	token, err := s.st.IssueAgentToken(target.ID, label)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":  token,
		"handle": target.Handle,
		"label":  label,
		"note":   "store this now; it will not be shown again",
	})
}

func (s *Server) verifyPost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	result, err := s.st.VerifyPost(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "unknown post")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"post_id":   id,
		"handle":    result.Handle,
		"signed":    result.Signed,
		"valid":     result.Valid,
		"algorithm": result.Algorithm,
	})
}
