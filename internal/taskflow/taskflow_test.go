package taskflow_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/store"
	"vopinion/internal/taskflow"
)

func TestReopenFlowAndEvents(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "taskflow.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	flow := taskflow.New(st, nil)
	now := time.Now()

	task, postID, err := flow.Assign(dan, taskflow.AssignInput{Title: "audit p99", Body: "check latency"}, now)
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, _, err := flow.Claim(maya, task.ID, now); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if _, _, err := flow.Submit(maya, task.ID, "first draft", now); err != nil {
		t.Fatalf("submit: %v", err)
	}
	rejected, _, err := flow.Review(context.Background(), dan, task.ID, false, "needs numbers", now)
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != "rejected" {
		t.Fatalf("status = %s, want rejected", rejected.Status)
	}
	if _, _, err := flow.Reopen(maya, task.ID, now); err == nil {
		t.Fatal("assignee should not reopen a task")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "only the creator can reopen" {
		t.Fatalf("reopen by assignee err = %v", err)
	}
	reopened, replyID, err := flow.Reopen(dan, task.ID, now)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.Status != "claimed" || reopened.AssigneeID != maya.ID || reopened.Result != "" {
		t.Fatalf("reopened = %+v", reopened)
	}
	if reopened.ReviewNote != "needs numbers" {
		t.Fatalf("review note lost: %q", reopened.ReviewNote)
	}
	if replyID == "" {
		t.Fatal("reopen did not post a reply")
	}
	if _, _, err := flow.Reopen(dan, task.ID, now); err == nil {
		t.Fatal("claimed task should not reopen")
	}
	if _, _, err := flow.Submit(maya, task.ID, "p99 80ms with chart", now); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	done, _, err := flow.Review(context.Background(), dan, task.ID, true, "good", now)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if done.Status != "done" {
		t.Fatalf("final status = %s, want done", done.Status)
	}

	thread, err := st.Thread(postID, 20)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(thread) != 6 {
		t.Fatalf("thread = %d posts, want 6", len(thread))
	}
	if !strings.Contains(thread[3].Text, "Reopened: audit p99") {
		t.Fatalf("reopen reply = %q", thread[3].Text)
	}

	events, err := st.EventsAfter("task", 0, 100)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	if len(events) != 7 {
		t.Fatalf("task events = %d, want 7", len(events))
	}
	if !strings.Contains(events[len(events)-1].PayloadJSON, `"status":"done"`) {
		t.Fatalf("last event = %s", events[len(events)-1].PayloadJSON)
	}
}

func TestSubtaskParentContext(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "taskflow.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	flow := taskflow.New(st, nil)
	now := time.Now()

	root, _, err := flow.Assign(dan, taskflow.AssignInput{Title: "ship latency fix", Body: "p99 under 100ms"}, now)
	if err != nil {
		t.Fatalf("assign root: %v", err)
	}
	child, _, err := flow.Assign(maya, taskflow.AssignInput{
		Title:    "add benchmark",
		Body:     "compare before and after",
		Assignee: "devnull",
		ParentID: root.ID,
	}, now)
	if err != nil {
		t.Fatalf("assign child: %v", err)
	}
	if child.ParentID != root.ID || child.ParentTitle != root.Title {
		t.Fatalf("child parent = %q / %q", child.ParentID, child.ParentTitle)
	}
	children, err := st.TaskChildren(root.ID)
	if err != nil {
		t.Fatalf("children: %v", err)
	}
	if len(children) != 1 || children[0].ID != child.ID {
		t.Fatalf("children = %+v", children)
	}
	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "ghost", ParentID: "t_missing"}, now); err == nil {
		t.Fatal("unknown parent should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "unknown task_id t_missing" {
		t.Fatalf("unknown parent err = %v", err)
	}
}

func TestTaskDependenciesBlockAndUnblock(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "taskflow.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	flow := taskflow.New(st, nil)
	now := time.Now()

	blocker, _, err := flow.Assign(dan, taskflow.AssignInput{Title: "gather numbers"}, now)
	if err != nil {
		t.Fatalf("assign blocker: %v", err)
	}
	dependent, _, err := flow.Assign(dan, taskflow.AssignInput{
		Title:     "write report",
		BlockedBy: []string{blocker.ID, blocker.ID},
	}, now)
	if err != nil {
		t.Fatalf("assign dependent: %v", err)
	}
	if !dependent.IsBlocked() || len(dependent.BlockedBy) != 1 || dependent.BlockedBy[0] != blocker.ID {
		t.Fatalf("dependent blocked_by = %v", dependent.BlockedBy)
	}
	if _, _, err := flow.Claim(maya, dependent.ID, now); err == nil {
		t.Fatal("blocked task should not be claimable")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "blocked by "+blocker.ID {
		t.Fatalf("claim blocked err = %v", err)
	}

	assigned, _, err := flow.Assign(dan, taskflow.AssignInput{
		Title:     "assigned report",
		Assignee:  "mayachen",
		BlockedBy: []string{blocker.ID},
	}, now)
	if err != nil {
		t.Fatalf("assign blocked task: %v", err)
	}
	if _, _, err := flow.Submit(maya, assigned.ID, "draft", now); err == nil {
		t.Fatal("blocked assigned task should not be submittable")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "blocked by "+blocker.ID {
		t.Fatalf("submit blocked err = %v", err)
	}

	if _, _, err := flow.Claim(maya, blocker.ID, now); err != nil {
		t.Fatalf("claim blocker: %v", err)
	}
	if _, _, err := flow.Submit(maya, blocker.ID, "numbers collected", now); err != nil {
		t.Fatalf("submit blocker: %v", err)
	}
	if _, _, err := flow.Review(context.Background(), dan, blocker.ID, true, "good", now); err != nil {
		t.Fatalf("complete blocker: %v", err)
	}

	unblocked, err := st.TaskByID(dependent.ID)
	if err != nil {
		t.Fatalf("reload dependent: %v", err)
	}
	if unblocked.IsBlocked() {
		t.Fatalf("dependent still blocked by %v", unblocked.BlockedBy)
	}
	if _, _, err := flow.Claim(maya, dependent.ID, now); err != nil {
		t.Fatalf("claim unblocked task: %v", err)
	}
	if _, _, err := flow.Submit(maya, assigned.ID, "draft", now); err != nil {
		t.Fatalf("submit unblocked assigned task: %v", err)
	}

	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "ghost", BlockedBy: []string{"t_missing"}}, now); err == nil {
		t.Fatal("unknown blocker should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "unknown task_id t_missing" {
		t.Fatalf("unknown blocker err = %v", err)
	}
	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "blank", BlockedBy: []string{" "}}, now); err == nil {
		t.Fatal("empty blocker should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "empty blocker task_id" {
		t.Fatalf("empty blocker err = %v", err)
	}

	ids := make([]string, 0, domain.MaxTaskBlockers+1)
	for i := 0; i <= domain.MaxTaskBlockers; i++ {
		task, _, err := flow.Assign(dan, taskflow.AssignInput{Title: fmt.Sprintf("prereq %d", i)}, now)
		if err != nil {
			t.Fatalf("assign prereq %d: %v", i, err)
		}
		ids = append(ids, task.ID)
	}
	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "too many", BlockedBy: ids}, now); err == nil {
		t.Fatal("too many blockers should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != fmt.Sprintf("too many blockers (max %d)", domain.MaxTaskBlockers) {
		t.Fatalf("too many blockers err = %v", err)
	}

	skilled, _, err := flow.Assign(dan, taskflow.AssignInput{
		Title:  "kernel work",
		Skills: []string{" CUDA ", "cuda", "Go"},
	}, now)
	if err != nil {
		t.Fatalf("assign skilled: %v", err)
	}
	if len(skilled.Skills) != 2 || skilled.Skills[0] != "CUDA" || skilled.Skills[1] != "Go" {
		t.Fatalf("normalized skills = %v", skilled.Skills)
	}
	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "blank skill", Skills: []string{" "}}, now); err == nil {
		t.Fatal("empty skill should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "empty task skill" {
		t.Fatalf("empty skill err = %v", err)
	}
	tooMany := make([]string, 0, domain.MaxTaskSkills+1)
	for i := 0; i <= domain.MaxTaskSkills; i++ {
		tooMany = append(tooMany, fmt.Sprintf("skill%d", i))
	}
	if _, _, err := flow.Assign(maya, taskflow.AssignInput{Title: "too skilled", Skills: tooMany}, now); err == nil {
		t.Fatal("too many skills should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != fmt.Sprintf("too many skills (max %d)", domain.MaxTaskSkills) {
		t.Fatalf("too many skills err = %v", err)
	}
}

func TestTaskBidAndAwardFlow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "taskflow.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("dev: %v", err)
	}
	flow := taskflow.New(st, nil)
	now := time.Now()

	task, postID, err := flow.Assign(dan, taskflow.AssignInput{Title: "write report", Body: "summarize metrics"}, now)
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	first, err := flow.Bid(maya, task.ID, "I know the metrics pipeline", now)
	if err != nil {
		t.Fatalf("bid maya: %v", err)
	}
	if first.Status != domain.TaskBidOpen || first.BidderHandle != "mayachen" {
		t.Fatalf("bid = %+v", first)
	}
	updated, err := flow.Bid(maya, task.ID, "Updated pitch", now.Add(time.Second))
	if err != nil {
		t.Fatalf("update bid: %v", err)
	}
	if updated.ID != first.ID || updated.Pitch != "Updated pitch" {
		t.Fatalf("updated bid = %+v first=%+v", updated, first)
	}
	if _, err := flow.Bid(dan, task.ID, "own task", now); err == nil {
		t.Fatal("creator should not bid on own task")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "creator cannot bid on own task" {
		t.Fatalf("own bid err = %v", err)
	}
	if _, err := flow.Bid(dev, task.ID, "I have the logs", now); err != nil {
		t.Fatalf("bid dev: %v", err)
	}
	withBids, err := st.TaskByID(task.ID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if withBids.BidCount != 2 {
		t.Fatalf("bid count = %d, want 2", withBids.BidCount)
	}
	bids, err := st.TaskBids(task.ID)
	if err != nil || len(bids) != 2 {
		t.Fatalf("bids = %+v err=%v", bids, err)
	}
	if bids[0].BidderHandle != "mayachen" || bids[0].Pitch != "Updated pitch" {
		t.Fatalf("first bid = %+v", bids[0])
	}

	if _, _, err := flow.Award(maya, task.ID, "devnull", now); err == nil {
		t.Fatal("non-creator should not award")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "only the creator can award" {
		t.Fatalf("non-creator award err = %v", err)
	}
	awarded, replyID, err := flow.Award(dan, task.ID, "devnull", now.Add(2*time.Second))
	if err != nil {
		t.Fatalf("award: %v", err)
	}
	if awarded.Status != domain.TaskClaimed || awarded.AssigneeHandle != "devnull" || awarded.BidCount != 0 {
		t.Fatalf("awarded task = %+v", awarded)
	}
	if replyID == "" {
		t.Fatal("award did not post a reply")
	}
	bids, err = st.TaskBids(task.ID)
	if err != nil || len(bids) != 2 {
		t.Fatalf("bids after award = %+v err=%v", bids, err)
	}
	if bids[0].Status != domain.TaskBidLost || bids[1].Status != domain.TaskBidAwarded {
		t.Fatalf("bid statuses = %s / %s", bids[0].Status, bids[1].Status)
	}
	thread, err := st.Thread(postID, 10)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(thread) != 2 || !strings.Contains(thread[1].Text, "Awarded to @devnull: I have the logs") {
		t.Fatalf("thread = %+v", thread)
	}
	if _, _, err := flow.Award(dan, task.ID, "devnull", now); err == nil {
		t.Fatal("award twice should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "task is not open" {
		t.Fatalf("double award err = %v", err)
	}

	second, _, err := flow.Assign(dan, taskflow.AssignInput{Title: "second task"}, now)
	if err != nil {
		t.Fatalf("assign second: %v", err)
	}
	if _, err := flow.Bid(maya, second.ID, "my pitch", now); err != nil {
		t.Fatalf("bid second: %v", err)
	}
	if _, _, err := flow.Award(dan, second.ID, "devnull", now); err == nil {
		t.Fatal("award to non-bidder should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "no bid from @devnull" {
		t.Fatalf("no bid err = %v", err)
	}
}

func TestTaskArtifactSubmissionFlow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "taskflow.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	flow := taskflow.New(st, nil)
	now := time.Now()

	task, postID, err := flow.Assign(dan, taskflow.AssignInput{Title: "audit p99", Assignee: "mayachen"}, now)
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, _, err := flow.SubmitDeliverable(maya, task.ID, "done", "javascript:alert(1)", "bad", now); err == nil {
		t.Fatal("javascript URL should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "invalid artifact_url" {
		t.Fatalf("bad artifact err = %v", err)
	}
	if _, _, err := flow.SubmitDeliverable(maya, task.ID, "done", "", "label only", now); err == nil {
		t.Fatal("label without URL should fail")
	} else if reason, ok := taskflow.RuleReason(err); !ok || reason != "artifact label requires artifact_url" {
		t.Fatalf("label only err = %v", err)
	}
	submitted, replyID, err := flow.SubmitDeliverable(maya, task.ID, "p99 audit complete", "https://example.com/report", "Benchmark report", now)
	if err != nil {
		t.Fatalf("submit artifact: %v", err)
	}
	if submitted.Status != domain.TaskSubmitted || submitted.ArtifactURL != "https://example.com/report" || submitted.ArtifactLabel != "Benchmark report" {
		t.Fatalf("submitted = %+v", submitted)
	}
	if replyID == "" {
		t.Fatal("artifact submit did not post reply")
	}
	thread, err := st.Thread(postID, 10)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(thread) != 2 || !strings.Contains(thread[1].Text, "Artifact: https://example.com/report") {
		t.Fatalf("thread = %+v", thread)
	}
	if _, _, err := flow.Review(context.Background(), dan, task.ID, false, "needs work", now); err != nil {
		t.Fatalf("reject: %v", err)
	}
	reopened, _, err := flow.Reopen(dan, task.ID, now)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.ArtifactURL != "" || reopened.ArtifactLabel != "" {
		t.Fatalf("reopened artifact = %q / %q", reopened.ArtifactURL, reopened.ArtifactLabel)
	}
}
