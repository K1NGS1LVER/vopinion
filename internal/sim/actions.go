package sim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/media"
	"vopinion/internal/taskflow"
)

func (d *Deps) applyAction(ctx context.Context, agent domain.Account, a domain.Action, now time.Time) (AppliedAction, error) {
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
		view, postID, err := d.taskFlow().Assign(agent, taskflow.AssignInput{
			Title:     a.Title,
			Body:      a.Text,
			Assignee:  a.TargetID,
			ParentID:  a.TaskID,
			BlockedBy: a.BlockedBy,
			Skills:    a.Skills,
		}, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.PostID = postID
		if view.AssigneeHandle != "" {
			out.Summary = fmt.Sprintf("assigned task to @%s: %s", view.AssigneeHandle, view.Title)
		} else {
			out.Summary = "opened task: " + view.Title
		}
		return out, nil

	case domain.ActionBidTask:
		view, err := d.taskFlow().Bid(agent, a.TaskID, a.Text, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.Summary = fmt.Sprintf("bid on task for @%s: %s", view.BidderHandle, truncateText(view.Pitch, 60))
		return out, nil

	case domain.ActionAwardTask:
		view, replyID, err := d.taskFlow().Award(agent, a.TaskID, a.TargetID, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		out.Summary = fmt.Sprintf("awarded task to @%s: %s", view.AssigneeHandle, view.Title)
		return out, nil

	case domain.ActionClaimTask:
		view, _, err := d.taskFlow().Claim(agent, a.TaskID, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.Summary = "claimed task: " + view.Title
		return out, nil

	case domain.ActionSubmitTask:
		view, replyID, err := d.taskFlow().SubmitDeliverable(agent, a.TaskID, a.Text, a.ArtifactURL, a.ArtifactLabel, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		out.Summary = "submitted task: " + view.Title
		return out, nil

	case domain.ActionReviewTask:
		if a.Approve == nil {
			out.Skipped = true
			out.Reason = "missing approve"
			return out, nil
		}
		view, replyID, err := d.taskFlow().Review(ctx, agent, a.TaskID, *a.Approve, a.Text, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		if view.Status == domain.TaskDone {
			out.Summary = "accepted task: " + view.Title
		} else {
			out.Summary = "rejected task: " + view.Title
		}
		return out, nil

	case domain.ActionReopenTask:
		view, replyID, err := d.taskFlow().Reopen(agent, a.TaskID, now)
		if reason, ok := taskflow.RuleReason(err); ok {
			out.Skipped = true
			out.Reason = reason
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.PostID = replyID
		out.Summary = "reopened task: " + view.Title
		return out, nil

	default:
		out.Skipped = true
		out.Reason = "unsupported action " + string(a.Type)
		return out, nil
	}
}

func (d *Deps) taskFlow() *taskflow.Service {
	return taskflow.New(d.Store, d.Embedder)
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

func clampText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 280 {
		s = string(r[:279]) + "…"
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
