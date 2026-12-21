package taskflow_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
