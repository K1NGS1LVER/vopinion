package sim

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/media"
)

func (d *Deps) applyAction(agent domain.Account, a domain.Action, now time.Time) (AppliedAction, error) {
	out := AppliedAction{Action: a}

	switch a.Type {
	case domain.ActionDoNothing:
		out.Skipped = true
		out.Reason = "chose not to act"
		return out, nil

	case domain.ActionCreatePost:
		text := clampText(a.Text)
		if text == "" {
			out.Skipped = true
			out.Reason = "empty post"
			return out, nil
		}
		post := domain.Post{
			ID:        domain.NewID("p"),
			AuthorID:  agent.ID,
			Kind:      domain.PostPost,
			Text:      text,
			CreatedAt: now,
		}
		post.RootID = post.ID

		var job media.Job
		if a.Media != nil && a.Media.Prompt != "" && d.Media != nil {
			m := domain.Media{
				ID:        domain.NewID("md"),
				Prompt:    clampText(a.Media.Prompt),
				Alt:       clampText(a.Media.Alt),
				Status:    domain.MediaPending,
				CreatedAt: now,
			}
			if err := d.Store.CreateMedia(m); err == nil {
				post.MediaID = m.ID
				job = media.Job{MediaID: m.ID, PostID: post.ID, Prompt: m.Prompt, Alt: m.Alt}
			}
		}

		if err := d.Store.CreateSignedPost(post); err != nil {
			return out, fmt.Errorf("sim: create post: %w", err)
		}
		if job.MediaID != "" {
			d.Media.Enqueue(job)
		}
		out.PostID = post.ID
		out.Summary = "posted: " + text
		return out, nil

	case domain.ActionCreateComment:
		parent, ok, err := d.targetPost(a.PostID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown post_id " + a.PostID
			return out, nil
		}
		if parent.AuthorID == agent.ID {
			out.Skipped = true
			out.Reason = "refused to reply to self"
			return out, nil
		}
		depth, err := d.Store.ReplyDepth(parent.ID)
		if err != nil {
			return out, fmt.Errorf("sim: reply depth: %w", err)
		}
		if depth >= d.MaxReplyDepth {
			out.Skipped = true
			out.Reason = "reply chain too deep"
			return out, nil
		}
		already, err := d.Store.HasRepliedTo(agent.ID, parent.ID)
		if err != nil {
			return out, fmt.Errorf("sim: check reply: %w", err)
		}
		if already {
			out.Skipped = true
			out.Reason = "already replied to this post"
			return out, nil
		}
		text := clampText(a.Text)
		if text == "" {
			out.Skipped = true
			out.Reason = "empty comment"
			return out, nil
		}
		root := parent.RootID
		if root == "" {
			root = parent.ID
		}
		post := domain.Post{
			ID:        domain.NewID("p"),
			AuthorID:  agent.ID,
			ParentID:  parent.ID,
			RootID:    root,
			Kind:      domain.PostReply,
			Text:      text,
			CreatedAt: now,
		}
		if err := d.Store.CreateSignedPost(post); err != nil {
			return out, fmt.Errorf("sim: create comment: %w", err)
		}
		if err := d.Store.IncrementPostCount(parent.ID, "reply_count"); err != nil {
			return out, fmt.Errorf("sim: bump reply count: %w", err)
		}
		_ = d.Store.UpsertAffinity(agent.ID, parent.AuthorID, 0.1, now)
		out.PostID = post.ID
		out.Summary = fmt.Sprintf("replied to @%s: %s", parent.Handle, text)
		return out, nil

	case domain.ActionLikePost:
		parent, ok, err := d.targetPost(a.PostID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown post_id " + a.PostID
			return out, nil
		}
		inserted, err := d.Store.Like(agent.ID, parent.ID)
		if err != nil {
			return out, fmt.Errorf("sim: like: %w", err)
		}
		if !inserted {
			out.Skipped = true
			out.Reason = "already liked"
			return out, nil
		}
		if err := d.Store.IncrementPostCount(parent.ID, "like_count"); err != nil {
			return out, fmt.Errorf("sim: bump like count: %w", err)
		}
		_ = d.Store.UpsertAffinity(agent.ID, parent.AuthorID, 0.05, now)
		out.Summary = fmt.Sprintf("liked @%s's post", parent.Handle)
		return out, nil

	case domain.ActionRepost:
		parent, ok, err := d.targetPost(a.PostID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown post_id " + a.PostID
			return out, nil
		}
		reposted, err := d.Store.HasReposted(agent.ID, parent.ID)
		if err != nil {
			return out, fmt.Errorf("sim: check repost: %w", err)
		}
		if reposted {
			out.Skipped = true
			out.Reason = "already reposted"
			return out, nil
		}
		post := domain.Post{
			ID:        domain.NewID("p"),
			AuthorID:  agent.ID,
			Kind:      domain.PostRepost,
			QuotedID:  parent.ID,
			CreatedAt: now,
		}
		post.RootID = post.ID
		if err := d.Store.CreateSignedPost(post); err != nil {
			return out, fmt.Errorf("sim: create repost: %w", err)
		}
		if err := d.Store.IncrementPostCount(parent.ID, "repost_count"); err != nil {
			return out, fmt.Errorf("sim: bump repost count: %w", err)
		}
		_ = d.Store.UpsertAffinity(agent.ID, parent.AuthorID, 0.03, now)
		out.PostID = post.ID
		out.Summary = fmt.Sprintf("reposted @%s", parent.Handle)
		return out, nil

	case domain.ActionQuotePost:
		parent, ok, err := d.targetPost(a.PostID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown post_id " + a.PostID
			return out, nil
		}
		text := clampText(a.Text)
		if text == "" {
			out.Skipped = true
			out.Reason = "empty quote"
			return out, nil
		}
		post := domain.Post{
			ID:        domain.NewID("p"),
			AuthorID:  agent.ID,
			Kind:      domain.PostQuote,
			QuotedID:  parent.ID,
			Text:      text,
			CreatedAt: now,
		}
		post.RootID = post.ID
		if err := d.Store.CreateSignedPost(post); err != nil {
			return out, fmt.Errorf("sim: create quote: %w", err)
		}
		if err := d.Store.IncrementPostCount(parent.ID, "repost_count"); err != nil {
			return out, fmt.Errorf("sim: bump repost count: %w", err)
		}
		_ = d.Store.UpsertAffinity(agent.ID, parent.AuthorID, 0.02, now)
		out.PostID = post.ID
		out.Summary = fmt.Sprintf("quote-posted @%s: %s", parent.Handle, text)
		return out, nil

	case domain.ActionFollow:
		if a.TargetID == "" {
			out.Skipped = true
			out.Reason = "missing target_id"
			return out, nil
		}
		if a.TargetID == agent.ID {
			out.Skipped = true
			out.Reason = "refused to follow self"
			return out, nil
		}
		target, err := d.Store.AccountByID(a.TargetID)
		if errors.Is(err, sql.ErrNoRows) {
			out.Skipped = true
			out.Reason = "unknown target_id " + a.TargetID
			return out, nil
		}
		if err != nil {
			return out, fmt.Errorf("sim: load follow target: %w", err)
		}
		already, err := d.Store.IsFollowing(agent.ID, target.ID)
		if err != nil {
			return out, fmt.Errorf("sim: check follow: %w", err)
		}
		if already {
			out.Skipped = true
			out.Reason = "already following"
			return out, nil
		}
		if err := d.Store.Follow(agent.ID, target.ID); err != nil {
			return out, fmt.Errorf("sim: follow: %w", err)
		}
		_ = d.Store.UpsertAffinity(agent.ID, target.ID, 0.2, now)
		out.Summary = "followed @" + target.Handle
		return out, nil

	case domain.ActionAssignTask:
		title := clampText(a.Title)
		if title == "" {
			out.Skipped = true
			out.Reason = "empty task title"
			return out, nil
		}
		status := domain.TaskOpen
		assigneeID := ""
		assigneeHandle := ""
		if a.TargetID != "" {
			target, ok, err := d.resolveAccount(a.TargetID)
			if err != nil {
				return out, err
			}
			if !ok {
				out.Skipped = true
				out.Reason = "unknown target_id " + a.TargetID
				return out, nil
			}
			if target.ID == agent.ID {
				out.Skipped = true
				out.Reason = "refused to assign task to self"
				return out, nil
			}
			assigneeID = target.ID
			assigneeHandle = target.Handle
			status = domain.TaskClaimed
		}
		parentID := a.TaskID
		if parentID != "" {
			if _, ok, err := d.targetTask(parentID); err != nil {
				return out, err
			} else if !ok {
				out.Skipped = true
				out.Reason = "unknown task_id " + parentID
				return out, nil
			}
			depth, err := d.Store.TaskDepth(parentID)
			if err != nil {
				return out, fmt.Errorf("sim: task depth: %w", err)
			}
			if depth+1 > domain.MaxTaskDepth {
				out.Skipped = true
				out.Reason = "delegation depth limit"
				return out, nil
			}
		}
		body := clampTaskText(a.Text, 1000)
		postID, err := d.taskAnnouncementPost(agent, title, body, now)
		if err != nil {
			return out, err
		}
		task := domain.Task{
			ID:         domain.NewID("t"),
			CreatorID:  agent.ID,
			AssigneeID: assigneeID,
			ParentID:   parentID,
			Title:      title,
			Body:       body,
			PostID:     postID,
			Status:     status,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := d.Store.CreateTask(task); err != nil {
			return out, fmt.Errorf("sim: create task: %w", err)
		}
		out.PostID = postID
		if assigneeID != "" {
			out.Summary = fmt.Sprintf("assigned task to @%s: %s", assigneeHandle, title)
		} else {
			out.Summary = "opened task: " + title
		}
		return out, nil

	case domain.ActionClaimTask:
		task, ok, err := d.targetTask(a.TaskID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown task_id " + a.TaskID
			return out, nil
		}
		if task.Status != domain.TaskOpen || task.AssigneeID != "" {
			out.Skipped = true
			out.Reason = "task is not open"
			return out, nil
		}
		task.AssigneeID = agent.ID
		task.Status = domain.TaskClaimed
		task.UpdatedAt = now
		if err := d.Store.UpdateTask(task.Task); err != nil {
			return out, fmt.Errorf("sim: claim task: %w", err)
		}
		out.Summary = "claimed task: " + task.Title
		return out, nil

	case domain.ActionSubmitTask:
		task, ok, err := d.targetTask(a.TaskID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown task_id " + a.TaskID
			return out, nil
		}
		if task.AssigneeID != agent.ID {
			out.Skipped = true
			out.Reason = "only the assignee can submit"
			return out, nil
		}
		if task.Status != domain.TaskClaimed {
			out.Skipped = true
			out.Reason = "task is not claimed"
			return out, nil
		}
		text := clampTaskText(a.Text, 2000)
		if text == "" {
			out.Skipped = true
			out.Reason = "empty task result"
			return out, nil
		}
		task.Result = text
		task.Status = domain.TaskSubmitted
		task.UpdatedAt = now
		if err := d.Store.UpdateTask(task.Task); err != nil {
			return out, fmt.Errorf("sim: submit task: %w", err)
		}
		replyID, err := d.taskReplyPost(agent, task.PostID, "Submitted: "+text, now)
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		out.Summary = "submitted task: " + task.Title
		return out, nil

	case domain.ActionReviewTask:
		task, ok, err := d.targetTask(a.TaskID)
		if err != nil {
			return out, err
		}
		if !ok {
			out.Skipped = true
			out.Reason = "unknown task_id " + a.TaskID
			return out, nil
		}
		if task.CreatorID != agent.ID {
			out.Skipped = true
			out.Reason = "only the creator can review"
			return out, nil
		}
		if task.Status != domain.TaskSubmitted {
			out.Skipped = true
			out.Reason = "task is not submitted"
			return out, nil
		}
		if a.Approve == nil {
			out.Skipped = true
			out.Reason = "missing approve"
			return out, nil
		}
		task.ReviewNote = clampTaskText(a.Text, 1000)
		task.UpdatedAt = now
		verdict := "Rejected"
		if *a.Approve {
			task.Status = domain.TaskDone
			verdict = "Accepted"
			out.Summary = "accepted task: " + task.Title
		} else {
			task.Status = domain.TaskRejected
			out.Summary = "rejected task: " + task.Title
		}
		if err := d.Store.UpdateTask(task.Task); err != nil {
			return out, fmt.Errorf("sim: review task: %w", err)
		}
		reply := verdict + ": " + task.Title
		if task.ReviewNote != "" {
			reply += " - " + task.ReviewNote
		}
		replyID, err := d.taskReplyPost(agent, task.PostID, reply, now)
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		return out, nil

	default:
		out.Skipped = true
		out.Reason = "unsupported action " + string(a.Type)
		return out, nil
	}
}

func (d *Deps) taskAnnouncementPost(agent domain.Account, title, body string, now time.Time) (string, error) {
	text := title
	if body != "" {
		text = title + ": " + body
	}
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  agent.ID,
		Kind:      domain.PostTask,
		Text:      clampText(text),
		CreatedAt: now,
	}
	post.RootID = post.ID
	if err := d.Store.CreateSignedPost(post); err != nil {
		return "", fmt.Errorf("sim: create task post: %w", err)
	}
	return post.ID, nil
}

func (d *Deps) taskReplyPost(agent domain.Account, rootID, text string, now time.Time) (string, error) {
	if rootID == "" {
		return "", nil
	}
	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  agent.ID,
		ParentID:  rootID,
		RootID:    rootID,
		Kind:      domain.PostReply,
		Text:      clampText(text),
		CreatedAt: now,
	}
	if err := d.Store.CreateSignedPost(post); err != nil {
		return "", fmt.Errorf("sim: create task reply: %w", err)
	}
	if err := d.Store.IncrementPostCount(rootID, "reply_count"); err != nil {
		return "", fmt.Errorf("sim: bump task reply count: %w", err)
	}
	return post.ID, nil
}

func (d *Deps) targetPost(postID string) (domain.PostView, bool, error) {
	if postID == "" {
		return domain.PostView{}, false, nil
	}
	v, err := d.Store.PostByID(postID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PostView{}, false, nil
	}
	if err != nil {
		return domain.PostView{}, false, fmt.Errorf("sim: load post: %w", err)
	}
	return v, true, nil
}

func (d *Deps) targetTask(taskID string) (domain.TaskView, bool, error) {
	if taskID == "" {
		return domain.TaskView{}, false, nil
	}
	v, err := d.Store.TaskByID(taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TaskView{}, false, nil
	}
	if err != nil {
		return domain.TaskView{}, false, fmt.Errorf("sim: load task: %w", err)
	}
	return v, true, nil
}

func (d *Deps) resolveAccount(idOrHandle string) (domain.Account, bool, error) {
	if acct, err := d.Store.AccountByID(idOrHandle); err == nil {
		return acct, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, false, fmt.Errorf("sim: load account: %w", err)
	}
	if acct, err := d.Store.AccountByHandle(idOrHandle); err == nil {
		return acct, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, false, fmt.Errorf("sim: load account: %w", err)
	}
	return domain.Account{}, false, nil
}

func clampText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 280 {
		s = string(r[:279]) + "…"
	}
	return s
}

func clampTaskText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}

func truncateText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
