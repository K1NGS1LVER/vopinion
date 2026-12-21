package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
	"vopinion/internal/taskflow"
)

func (s *Server) taskFlow() *taskflow.Service {
	return taskflow.New(s.st, nil)
}

type taskDTO struct {
	ID             string    `json:"id"`
	CreatorID      string    `json:"creator_id"`
	CreatorHandle  string    `json:"creator_handle"`
	AssigneeID     string    `json:"assignee_id,omitempty"`
	AssigneeHandle string    `json:"assignee_handle,omitempty"`
	ParentID       string    `json:"parent_id,omitempty"`
	ParentTitle    string    `json:"parent_title,omitempty"`
	PostID         string    `json:"post_id,omitempty"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Status         string    `json:"status"`
	Blocked        bool      `json:"blocked"`
	BlockedBy      []string  `json:"blocked_by,omitempty"`
	Skills         []string  `json:"skills,omitempty"`
	Result         string    `json:"result,omitempty"`
	ReviewNote     string    `json:"review_note,omitempty"`
	Tick           int64     `json:"tick"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func toTaskDTO(v domain.TaskView) taskDTO {
	return taskDTO{
		ID:             v.ID,
		CreatorID:      v.CreatorID,
		CreatorHandle:  v.CreatorHandle,
		AssigneeID:     v.AssigneeID,
		AssigneeHandle: v.AssigneeHandle,
		ParentID:       v.ParentID,
		ParentTitle:    v.ParentTitle,
		PostID:         v.PostID,
		Title:          v.Title,
		Body:           v.Body,
		Status:         string(v.Status),
		Blocked:        v.IsBlocked(),
		BlockedBy:      v.BlockedBy,
		Skills:         v.Skills,
		Result:         v.Result,
		ReviewNote:     v.ReviewNote,
		Tick:           v.Tick,
		CreatedAt:      v.CreatedAt,
		UpdatedAt:      v.UpdatedAt,
	}
}

func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && !validTaskStatus(status) {
		writeErr(w, http.StatusBadRequest, "unknown status")
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	tasks, err := s.st.ListTasks(status, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]taskDTO, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, toTaskDTO(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": out, "count": len(out)})
}

type taskRequest struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Assignee  string   `json:"assignee"`
	ParentID  string   `json:"parent_id"`
	BlockedBy []string `json:"blocked_by"`
	Skills    []string `json:"skills"`
}

type taskDetailDTO struct {
	taskDTO
	Parent        *taskDTO  `json:"parent,omitempty"`
	Blockers      []taskDTO `json:"blockers"`
	Blocking      []taskDTO `json:"blocking"`
	Children      []taskDTO `json:"children"`
	ChildrenDone  int       `json:"children_done"`
	ChildrenTotal int       `json:"children_total"`
}

func (s *Server) taskByID(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.TaskByID(chi.URLParam(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "unknown task")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := taskDetailDTO{
		taskDTO:  toTaskDTO(v),
		Blockers: []taskDTO{},
		Blocking: []taskDTO{},
		Children: []taskDTO{},
	}
	if v.ParentID != "" {
		parent, err := s.st.TaskByID(v.ParentID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err == nil {
			dto := toTaskDTO(parent)
			detail.Parent = &dto
		}
	}
	blockers, err := s.st.TaskBlockers(v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, blocker := range blockers {
		detail.Blockers = append(detail.Blockers, toTaskDTO(blocker))
	}
	blocking, err := s.st.TaskDependents(v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, dependent := range blocking {
		detail.Blocking = append(detail.Blocking, toTaskDTO(dependent))
	}
	children, err := s.st.TaskChildren(v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, child := range children {
		detail.Children = append(detail.Children, toTaskDTO(child))
		if child.Status == domain.TaskDone {
			detail.ChildrenDone++
		}
	}
	detail.ChildrenTotal = len(detail.Children)
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	var req taskRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	var tick int64
	if state, err := s.st.SimState(); err == nil {
		tick = state.Tick
	}
	saved, _, err := s.taskFlow().Assign(actor, taskflow.AssignInput{
		Title:     req.Title,
		Body:      req.Body,
		Assignee:  req.Assignee,
		ParentID:  req.ParentID,
		BlockedBy: req.BlockedBy,
		Skills:    req.Skills,
		Tick:      tick,
	}, time.Now())
	if reason, ok := taskflow.RuleReason(err); ok {
		writeErr(w, http.StatusBadRequest, reason)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toTaskDTO(saved))
}

type taskCandidateDTO struct {
	AccountID     string   `json:"account_id"`
	Handle        string   `json:"handle"`
	DisplayName   string   `json:"display_name"`
	Kind          string   `json:"kind"`
	Skills        []string `json:"skills,omitempty"`
	MatchedSkills []string `json:"matched_skills,omitempty"`
	ActiveTasks   int      `json:"active_tasks"`
	DoneTasks     int      `json:"done_tasks"`
	Score         int      `json:"score"`
}

func (s *Server) taskCandidates(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.TaskByID(chi.URLParam(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "unknown task")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	limit := 5
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	candidates, err := s.st.TaskCandidates(v, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]taskCandidateDTO, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, taskCandidateDTO{
			AccountID:     c.AccountID,
			Handle:        c.Handle,
			DisplayName:   c.DisplayName,
			Kind:          string(c.Kind),
			Skills:        c.Skills,
			MatchedSkills: c.MatchedSkills,
			ActiveTasks:   c.ActiveTasks,
			DoneTasks:     c.DoneTasks,
			Score:         c.Score,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id":    v.ID,
		"count":      len(out),
		"candidates": out,
	})
}

type submitTaskRequest struct {
	Text string `json:"text"`
}

type reviewTaskRequest struct {
	Approve *bool  `json:"approve"`
	Text    string `json:"text"`
}

func (s *Server) claimTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	view, _, err := s.taskFlow().Claim(actor, chi.URLParam(r, "id"), time.Now())
	writeTaskResult(w, view, err)
}

func (s *Server) submitTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	var req submitTaskRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	view, _, err := s.taskFlow().Submit(actor, chi.URLParam(r, "id"), req.Text, time.Now())
	writeTaskResult(w, view, err)
}

func (s *Server) reviewTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	var req reviewTaskRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Approve == nil {
		writeErr(w, http.StatusBadRequest, "approve is required")
		return
	}
	view, _, err := s.taskFlow().Review(r.Context(), actor, chi.URLParam(r, "id"), *req.Approve, req.Text, time.Now())
	writeTaskResult(w, view, err)
}

func (s *Server) reopenTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	view, _, err := s.taskFlow().Reopen(actor, chi.URLParam(r, "id"), time.Now())
	writeTaskResult(w, view, err)
}

func writeTaskResult(w http.ResponseWriter, view domain.TaskView, err error) {
	if reason, ok := taskflow.RuleReason(err); ok {
		status := http.StatusConflict
		if strings.HasPrefix(reason, "unknown task_id") {
			status = http.StatusNotFound
		}
		if strings.HasPrefix(reason, "empty ") {
			status = http.StatusBadRequest
		}
		writeErr(w, status, reason)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toTaskDTO(view))
}

func validTaskStatus(status string) bool {
	switch domain.TaskStatus(status) {
	case domain.TaskOpen, domain.TaskClaimed, domain.TaskSubmitted, domain.TaskDone, domain.TaskRejected:
		return true
	}
	return false
}
