package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"vopinion/internal/domain"
)

type taskDTO struct {
	ID             string    `json:"id"`
	CreatorID      string    `json:"creator_id"`
	CreatorHandle  string    `json:"creator_handle"`
	AssigneeID     string    `json:"assignee_id,omitempty"`
	AssigneeHandle string    `json:"assignee_handle,omitempty"`
	ParentID       string    `json:"parent_id,omitempty"`
	PostID         string    `json:"post_id,omitempty"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Status         string    `json:"status"`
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
		PostID:         v.PostID,
		Title:          v.Title,
		Body:           v.Body,
		Status:         string(v.Status),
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
	Title    string `json:"title"`
	Body     string `json:"body"`
	Assignee string `json:"assignee"`
	ParentID string `json:"parent_id"`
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
	req.Title = strings.Join(strings.Fields(req.Title), " ")
	if req.Title == "" {
		writeErr(w, http.StatusBadRequest, "title is required")
		return
	}
	if runes := []rune(req.Title); len(runes) > 280 {
		req.Title = string(runes[:280])
	}
	req.Body = strings.Join(strings.Fields(req.Body), " ")
	if runes := []rune(req.Body); len(runes) > 1000 {
		req.Body = string(runes[:1000])
	}

	status := domain.TaskOpen
	assigneeID := ""
	assignee := strings.TrimPrefix(strings.TrimSpace(req.Assignee), "@")
	if assignee != "" {
		acct, err := s.st.AccountByHandle(assignee)
		if errors.Is(err, sql.ErrNoRows) {
			if acct, err = s.st.AccountByID(assignee); err != nil {
				writeErr(w, http.StatusBadRequest, "unknown assignee")
				return
			}
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if acct.ID == actor.ID {
			writeErr(w, http.StatusBadRequest, "cannot assign a task to yourself")
			return
		}
		assigneeID = acct.ID
		status = domain.TaskClaimed
	}

	if req.ParentID != "" {
		if _, err := s.st.TaskByID(req.ParentID); errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusBadRequest, "unknown parent_id")
			return
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		depth, err := s.st.TaskDepth(req.ParentID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if depth+1 > domain.MaxTaskDepth {
			writeErr(w, http.StatusBadRequest, "delegation depth limit")
			return
		}
	}

	var tick int64
	if state, err := s.st.SimState(); err == nil {
		tick = state.Tick
	}
	now := time.Now()
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  actor.ID,
		Kind:      domain.PostTask,
		Text:      taskPostText(req.Title, req.Body),
		Tick:      tick,
		CreatedAt: now,
	}
	post.RootID = post.ID
	if err := s.st.CreateSignedPost(post); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	task := domain.Task{
		ID:         domain.NewID("t"),
		CreatorID:  actor.ID,
		AssigneeID: assigneeID,
		ParentID:   req.ParentID,
		Title:      req.Title,
		Body:       req.Body,
		PostID:     post.ID,
		Status:     status,
		Tick:       tick,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.st.CreateTask(task); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved, err := s.st.TaskByID(task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toTaskDTO(saved))
}

func taskPostText(title, body string) string {
	text := title
	if body != "" {
		text = title + ": " + body
	}
	if r := []rune(text); len(r) > 280 {
		text = string(r[:279]) + "…"
	}
	return text
}

func validTaskStatus(status string) bool {
	switch domain.TaskStatus(status) {
	case domain.TaskOpen, domain.TaskClaimed, domain.TaskSubmitted, domain.TaskDone, domain.TaskRejected:
		return true
	}
	return false
}
