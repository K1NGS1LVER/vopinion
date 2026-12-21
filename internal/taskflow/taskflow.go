package taskflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

type Service struct {
	Store    *store.Store
	Embedder Embedder
}

func New(st *store.Store, emb Embedder) *Service {
	return &Service{Store: st, Embedder: emb}
}

type RuleError struct {
	Reason string
}

func (e *RuleError) Error() string { return e.Reason }

func RuleReason(err error) (string, bool) {
	var r *RuleError
	if errors.As(err, &r) {
		return r.Reason, true
	}
	return "", false
}

func rulef(format string, args ...any) error {
	return &RuleError{Reason: fmt.Sprintf(format, args...)}
}

type AssignInput struct {
	Title     string
	Body      string
	Assignee  string
	ParentID  string
	BlockedBy []string
	Skills    []string
	Tick      int64
}

func (s *Service) Assign(actor domain.Account, in AssignInput, now time.Time) (domain.TaskView, string, error) {
	title := clampText(in.Title, 280)
	if title == "" {
		return domain.TaskView{}, "", rulef("empty task title")
	}
	body := clampText(in.Body, 1000)

	status := domain.TaskOpen
	assigneeID := ""
	if in.Assignee != "" {
		target, ok, err := s.resolveAccount(in.Assignee)
		if err != nil {
			return domain.TaskView{}, "", err
		}
		if !ok {
			return domain.TaskView{}, "", rulef("unknown assignee %q", in.Assignee)
		}
		if target.ID == actor.ID {
			return domain.TaskView{}, "", rulef("refused to assign task to self")
		}
		assigneeID = target.ID
		status = domain.TaskClaimed
	}

	if in.ParentID != "" {
		if _, err := s.Store.TaskByID(in.ParentID); errors.Is(err, sql.ErrNoRows) {
			return domain.TaskView{}, "", rulef("unknown task_id %s", in.ParentID)
		} else if err != nil {
			return domain.TaskView{}, "", fmt.Errorf("taskflow: load parent: %w", err)
		}
		depth, err := s.Store.TaskDepth(in.ParentID)
		if err != nil {
			return domain.TaskView{}, "", fmt.Errorf("taskflow: task depth: %w", err)
		}
		if depth+1 > domain.MaxTaskDepth {
			return domain.TaskView{}, "", rulef("delegation depth limit")
		}
	}

	taskID := domain.NewID("t")
	blockedBy, err := s.validateBlockers(taskID, in.BlockedBy)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	skills, err := normalizeSkills(in.Skills)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	postID, err := s.announcementPost(actor, title, body, in.Tick, now)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	task := domain.Task{
		ID:         taskID,
		CreatorID:  actor.ID,
		AssigneeID: assigneeID,
		ParentID:   in.ParentID,
		BlockedBy:  blockedBy,
		Skills:     skills,
		Title:      title,
		Body:       body,
		PostID:     postID,
		Status:     status,
		Tick:       in.Tick,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.Store.CreateTask(task); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: create task: %w", err)
	}
	saved, err := s.Store.TaskByID(task.ID)
	if err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: load task: %w", err)
	}
	s.recordEvent(saved)
	return saved, postID, nil
}

func (s *Service) Claim(actor domain.Account, taskID string, now time.Time) (domain.TaskView, string, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if task.Status != domain.TaskOpen || task.AssigneeID != "" {
		return domain.TaskView{}, "", rulef("task is not open")
	}
	if task.IsBlocked() {
		return domain.TaskView{}, "", rulef("blocked by %s", task.BlockedBy[0])
	}
	task.AssigneeID = actor.ID
	task.Status = domain.TaskClaimed
	task.UpdatedAt = now
	if err := s.Store.UpdateTask(task.Task); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: claim task: %w", err)
	}
	saved, err := s.reload(task.ID)
	if err == nil {
		s.recordEvent(saved)
	}
	return saved, "", err
}

func (s *Service) Submit(actor domain.Account, taskID, text string, now time.Time) (domain.TaskView, string, error) {
	return s.SubmitDeliverable(actor, taskID, text, "", "", now)
}

func (s *Service) SubmitDeliverable(actor domain.Account, taskID, text, artifactURL, artifactLabel string, now time.Time) (domain.TaskView, string, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if task.AssigneeID != actor.ID {
		return domain.TaskView{}, "", rulef("only the assignee can submit")
	}
	if task.Status != domain.TaskClaimed {
		return domain.TaskView{}, "", rulef("task is not claimed")
	}
	if task.IsBlocked() {
		return domain.TaskView{}, "", rulef("blocked by %s", task.BlockedBy[0])
	}
	text = clampText(text, 2000)
	if text == "" {
		return domain.TaskView{}, "", rulef("empty task result")
	}
	artifactURL = strings.TrimSpace(artifactURL)
	artifactLabel = strings.TrimSpace(artifactLabel)
	if artifactURL == "" {
		if artifactLabel != "" {
			return domain.TaskView{}, "", rulef("artifact label requires artifact_url")
		}
	} else {
		parsed, err := url.ParseRequestURI(artifactURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || len([]rune(artifactURL)) > 500 {
			return domain.TaskView{}, "", rulef("invalid artifact_url")
		}
		artifactLabel = clampText(artifactLabel, 80)
	}
	task.Result = text
	task.Status = domain.TaskSubmitted
	task.UpdatedAt = now
	if err := s.Store.UpdateTask(task.Task); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: submit task: %w", err)
	}
	if artifactURL != "" {
		if err := s.Store.SaveTaskArtifact(task.ID, artifactURL, artifactLabel, now); err != nil {
			return domain.TaskView{}, "", fmt.Errorf("taskflow: save artifact: %w", err)
		}
	} else if err := s.Store.DeleteTaskArtifact(task.ID); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: clear artifact: %w", err)
	}
	reply := "Submitted: " + text
	if artifactURL != "" {
		reply += " Artifact: " + artifactURL
	}
	replyID, err := s.replyPost(actor, task.PostID, reply, now)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	saved, err := s.reload(task.ID)
	if err == nil {
		s.recordEvent(saved)
	}
	return saved, replyID, err
}

func (s *Service) Review(ctx context.Context, actor domain.Account, taskID string, approve bool, note string, now time.Time) (domain.TaskView, string, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if task.CreatorID != actor.ID {
		return domain.TaskView{}, "", rulef("only the creator can review")
	}
	if task.Status != domain.TaskSubmitted {
		return domain.TaskView{}, "", rulef("task is not submitted")
	}
	task.ReviewNote = clampText(note, 1000)
	task.UpdatedAt = now
	verdict := "Rejected"
	if approve {
		task.Status = domain.TaskDone
		verdict = "Accepted"
	} else {
		task.Status = domain.TaskRejected
	}
	if err := s.Store.UpdateTask(task.Task); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: review task: %w", err)
	}
	reply := verdict + ": " + task.Title
	if task.ReviewNote != "" {
		reply += " - " + task.ReviewNote
	}
	replyID, err := s.replyPost(actor, task.PostID, reply, now)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	saved, err := s.reload(task.ID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	s.recordEvent(saved)
	s.writeReviewMemory(ctx, saved, verdict, actor, now)
	return saved, replyID, nil
}

func (s *Service) Reopen(actor domain.Account, taskID string, now time.Time) (domain.TaskView, string, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if task.CreatorID != actor.ID {
		return domain.TaskView{}, "", rulef("only the creator can reopen")
	}
	if task.Status != domain.TaskRejected {
		return domain.TaskView{}, "", rulef("task is not rejected")
	}
	task.Status = domain.TaskClaimed
	if task.AssigneeID == "" {
		task.Status = domain.TaskOpen
	}
	task.Result = ""
	task.UpdatedAt = now
	if err := s.Store.UpdateTask(task.Task); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: reopen task: %w", err)
	}
	if err := s.Store.DeleteTaskArtifact(task.ID); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: clear artifact: %w", err)
	}
	replyID, err := s.replyPost(actor, task.PostID, "Reopened: "+task.Title, now)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	saved, err := s.reload(task.ID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	s.recordEvent(saved)
	return saved, replyID, nil
}

func normalizeSkills(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, skill := range raw {
		skill = strings.Join(strings.Fields(skill), " ")
		if skill == "" {
			return nil, rulef("empty task skill")
		}
		if len([]rune(skill)) > 40 {
			return nil, rulef("task skill too long")
		}
		key := strings.ToLower(skill)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, skill)
		if len(out) > domain.MaxTaskSkills {
			return nil, rulef("too many skills (max %d)", domain.MaxTaskSkills)
		}
	}
	return out, nil
}

func (s *Service) validateBlockers(taskID string, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, blocker := range raw {
		blocker = strings.TrimSpace(blocker)
		if blocker == "" {
			return nil, rulef("empty blocker task_id")
		}
		if seen[blocker] {
			continue
		}
		seen[blocker] = true
		if blocker == taskID {
			return nil, rulef("task cannot be blocked by itself")
		}
		if _, err := s.Store.TaskByID(blocker); errors.Is(err, sql.ErrNoRows) {
			return nil, rulef("unknown task_id %s", blocker)
		} else if err != nil {
			return nil, fmt.Errorf("taskflow: load blocker: %w", err)
		}
		depends, err := s.Store.TaskDependsOn(blocker, taskID)
		if err != nil {
			return nil, fmt.Errorf("taskflow: dependency check: %w", err)
		}
		if depends {
			return nil, rulef("dependency cycle through %s", blocker)
		}
		out = append(out, blocker)
		if len(out) > domain.MaxTaskBlockers {
			return nil, rulef("too many blockers (max %d)", domain.MaxTaskBlockers)
		}
	}
	return out, nil
}

func (s *Service) Bid(actor domain.Account, taskID, pitch string, now time.Time) (domain.TaskBidView, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskBidView{}, err
	}
	if task.CreatorID == actor.ID {
		return domain.TaskBidView{}, rulef("creator cannot bid on own task")
	}
	if task.Status != domain.TaskOpen {
		return domain.TaskBidView{}, rulef("task is not open")
	}
	if task.IsBlocked() {
		return domain.TaskBidView{}, rulef("blocked by %s", task.BlockedBy[0])
	}
	pitch = clampText(pitch, 500)
	if pitch == "" {
		return domain.TaskBidView{}, rulef("empty bid pitch")
	}
	bid := domain.TaskBid{
		ID:        domain.NewID("b"),
		TaskID:    task.ID,
		BidderID:  actor.ID,
		Pitch:     pitch,
		Status:    domain.TaskBidOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.Store.UpsertTaskBid(bid); err != nil {
		return domain.TaskBidView{}, fmt.Errorf("taskflow: upsert bid: %w", err)
	}
	saved, err := s.Store.TaskBidByTaskAndBidder(task.ID, actor.ID)
	if err != nil {
		return domain.TaskBidView{}, fmt.Errorf("taskflow: load bid: %w", err)
	}
	if updated, err := s.reload(task.ID); err == nil {
		s.recordEvent(updated)
	}
	return saved, nil
}

func (s *Service) Award(actor domain.Account, taskID, bidder string, now time.Time) (domain.TaskView, string, error) {
	task, err := s.loadTask(taskID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if task.CreatorID != actor.ID {
		return domain.TaskView{}, "", rulef("only the creator can award")
	}
	if task.Status != domain.TaskOpen {
		return domain.TaskView{}, "", rulef("task is not open")
	}
	if task.IsBlocked() {
		return domain.TaskView{}, "", rulef("blocked by %s", task.BlockedBy[0])
	}
	target, ok, err := s.resolveAccount(bidder)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	if !ok {
		return domain.TaskView{}, "", rulef("unknown bidder %q", bidder)
	}
	if target.ID == actor.ID {
		return domain.TaskView{}, "", rulef("refused to assign task to self")
	}
	bid, err := s.Store.TaskBidByTaskAndBidder(task.ID, target.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, "", rulef("no bid from @%s", target.Handle)
	}
	if err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: load bid: %w", err)
	}
	if bid.Status != domain.TaskBidOpen {
		return domain.TaskView{}, "", rulef("bid is not open")
	}
	task.AssigneeID = target.ID
	task.Status = domain.TaskClaimed
	task.UpdatedAt = now
	if err := s.Store.AwardTaskBid(task.Task, bid.ID); err != nil {
		return domain.TaskView{}, "", fmt.Errorf("taskflow: award task: %w", err)
	}
	replyID, err := s.replyPost(actor, task.PostID, fmt.Sprintf("Awarded to @%s: %s", target.Handle, bid.Pitch), now)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	saved, err := s.reload(task.ID)
	if err != nil {
		return domain.TaskView{}, "", err
	}
	s.recordEvent(saved)
	return saved, replyID, nil
}

func (s *Service) loadTask(taskID string) (domain.TaskView, error) {
	if taskID == "" {
		return domain.TaskView{}, rulef("unknown task_id %s", taskID)
	}
	v, err := s.Store.TaskByID(taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, rulef("unknown task_id %s", taskID)
	}
	if err != nil {
		return domain.TaskView{}, fmt.Errorf("taskflow: load task: %w", err)
	}
	return v, nil
}

func (s *Service) reload(taskID string) (domain.TaskView, error) {
	saved, err := s.Store.TaskByID(taskID)
	if err != nil {
		return domain.TaskView{}, fmt.Errorf("taskflow: load task: %w", err)
	}
	return saved, nil
}

func (s *Service) resolveAccount(idOrHandle string) (domain.Account, bool, error) {
	raw := strings.TrimSpace(idOrHandle)
	if acct, err := s.Store.AccountByID(raw); err == nil {
		return acct, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, false, fmt.Errorf("taskflow: load account: %w", err)
	}
	handle := strings.TrimPrefix(raw, "@")
	if acct, err := s.Store.AccountByHandle(handle); err == nil {
		return acct, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, false, fmt.Errorf("taskflow: load account: %w", err)
	}
	return domain.Account{}, false, nil
}

func (s *Service) announcementPost(actor domain.Account, title, body string, tick int64, now time.Time) (string, error) {
	text := title
	if body != "" {
		text = title + ": " + body
	}
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  actor.ID,
		Kind:      domain.PostTask,
		Text:      clampText(text, 280),
		Tick:      tick,
		CreatedAt: now,
	}
	post.RootID = post.ID
	if err := s.Store.CreateSignedPost(post); err != nil {
		return "", fmt.Errorf("taskflow: create task post: %w", err)
	}
	return post.ID, nil
}

func (s *Service) replyPost(actor domain.Account, rootID, text string, now time.Time) (string, error) {
	if rootID == "" {
		return "", nil
	}
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  actor.ID,
		ParentID:  rootID,
		RootID:    rootID,
		Kind:      domain.PostReply,
		Text:      clampText(text, 280),
		CreatedAt: now,
	}
	if err := s.Store.CreateSignedPost(post); err != nil {
		return "", fmt.Errorf("taskflow: create task reply: %w", err)
	}
	if err := s.Store.IncrementPostCount(rootID, "reply_count"); err != nil {
		return "", fmt.Errorf("taskflow: bump task reply count: %w", err)
	}
	return post.ID, nil
}

func (s *Service) writeReviewMemory(ctx context.Context, task domain.TaskView, verdict string, reviewer domain.Account, now time.Time) {
	if task.AssigneeID == "" {
		return
	}
	lower := strings.ToLower(verdict)
	text := fmt.Sprintf("My task %q was %s by @%s", task.Title, lower, reviewer.Handle)
	m := domain.Memory{
		ID:         domain.NewID("m"),
		AccountID:  task.AssigneeID,
		Kind:       domain.MemoryAction,
		Text:       text,
		Importance: 7,
		CreatedAt:  now,
		LastAccess: now,
	}
	if s.Embedder != nil {
		if v, err := s.Embedder.Embed(ctx, text); err == nil {
			m.Embedding = v
		}
	}
	_ = s.Store.CreateMemory(m)
}

func (s *Service) recordEvent(task domain.TaskView) {
	payload, err := json.Marshal(struct {
		ID        string    `json:"id"`
		Status    string    `json:"status"`
		UpdatedAt time.Time `json:"updated_at"`
	}{ID: task.ID, Status: string(task.Status), UpdatedAt: task.UpdatedAt})
	if err != nil {
		return
	}
	_ = s.Store.AppendEvent(task.Tick, "task", string(payload))
}

func clampText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if n > 0 && len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}
