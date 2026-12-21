package sim

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"vopinion/internal/domain"
)

func TestTaskDelegationFlow(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("devnull: %v", err)
	}

	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","target_id":"devnull","title":"check logs","text":"audit the queue"}]}`,
	}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("maya turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("assign applied = %+v", res.Applied)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	task := tasks[0]
	if task.Status != domain.TaskClaimed || task.AssigneeID != dev.ID {
		t.Fatalf("task = %+v", task)
	}
	if task.PostID == "" {
		t.Fatal("task has no announcement post")
	}
	announcement, err := st.PostByID(task.PostID)
	if err != nil {
		t.Fatalf("announcement post: %v", err)
	}
	if announcement.Kind != domain.PostTask || announcement.RootID != task.PostID {
		t.Fatalf("announcement = %+v", announcement)
	}
	if !strings.Contains(announcement.Text, "check logs") {
		t.Fatalf("announcement text = %q", announcement.Text)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"logs checked, nothing on fire"}]}`, task.ID)}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("dev turn: %v", err)
	}
	if res.Applied[0].Skipped {
		t.Fatalf("submit skipped: %s", res.Applied[0].Reason)
	}
	updated, _ := st.TaskByID(task.ID)
	if updated.Status != domain.TaskSubmitted || updated.Result == "" {
		t.Fatalf("submitted task = %+v", updated)
	}
	thread, err := st.Thread(task.PostID, 20)
	if err != nil {
		t.Fatalf("thread after submit: %v", err)
	}
	if len(thread) != 2 || !strings.Contains(thread[1].Text, "Submitted:") {
		t.Fatalf("thread after submit = %+v", thread)
	}
	root, _ := st.PostByID(task.PostID)
	if root.ReplyCount != 1 {
		t.Fatalf("reply count = %d, want 1", root.ReplyCount)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"pleased","actions":[{"type":"REVIEW_TASK","task_id":%q,"approve":true,"text":"good"}]}`, task.ID)}
	res, err = d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("review turn: %v", err)
	}
	if res.Applied[0].Skipped {
		t.Fatalf("review skipped: %s", res.Applied[0].Reason)
	}
	final, _ := st.TaskByID(task.ID)
	if final.Status != domain.TaskDone {
		t.Fatalf("final status = %s", final.Status)
	}
	thread, err = st.Thread(task.PostID, 20)
	if err != nil {
		t.Fatalf("thread after review: %v", err)
	}
	if len(thread) != 3 || !strings.Contains(thread[2].Text, "Accepted:") {
		t.Fatalf("thread after review = %+v", thread)
	}
	memories, err := st.MemoriesFor(dev.ID, 100)
	if err != nil {
		t.Fatalf("dev memories: %v", err)
	}
	found := false
	for _, m := range memories {
		if strings.Contains(m.Text, `My task "check logs" was accepted by @mayachen`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("review memory missing: %+v", memories)
	}
	_, _, _, devRep, err := st.AccountStats(dev.ID)
	if err != nil {
		t.Fatalf("dev stats: %v", err)
	}
	_, _, _, mayaRep, err := st.AccountStats(maya.ID)
	if err != nil {
		t.Fatalf("maya stats: %v", err)
	}
	if devRep != 2 || mayaRep != 1 {
		t.Fatalf("reputation = dev %d maya %d, want 2 and 1", devRep, mayaRep)
	}
}

func TestTaskRails(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	now := time.Now()

	fc.responses = []string{
		`{"mood":"busy","actions":[
			{"type":"ASSIGN_TASK","title":"open one"},
			{"type":"ASSIGN_TASK","title":"open two"}
		]}`,
	}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if len(res.Applied) != 2 || res.Applied[0].Skipped || !res.Applied[1].Skipped {
		t.Fatalf("one-task-action rail failed: %+v", res.Applied)
	}
	if res.Applied[1].Reason != "one task action per turn" {
		t.Fatalf("reason = %q", res.Applied[1].Reason)
	}

	fc.responses = []string{`{"mood":"busy","actions":[{"type":"ASSIGN_TASK","target_id":"mayachen","title":"self"}]}`}
	res, _ = d.RunTurn(context.Background(), maya.ID)
	if !res.Applied[0].Skipped || !strings.Contains(res.Applied[0].Reason, "self") {
		t.Fatalf("self-assign not skipped: %+v", res.Applied[0])
	}

	parent := ""
	for i := 0; i <= domain.MaxTaskDepth; i++ {
		task := domain.Task{
			ID:        fmt.Sprintf("t_d%d", i),
			CreatorID: maya.ID,
			ParentID:  parent,
			Title:     fmt.Sprintf("depth %d", i),
			Status:    domain.TaskOpen,
			CreatedAt: now,
		}
		if err := st.CreateTask(task); err != nil {
			t.Fatalf("create depth %d: %v", i, err)
		}
		parent = task.ID
	}
	fc.responses = []string{fmt.Sprintf(
		`{"mood":"busy","actions":[{"type":"ASSIGN_TASK","title":"too deep","task_id":%q}]}`, parent)}
	res, _ = d.RunTurn(context.Background(), maya.ID)
	if !res.Applied[0].Skipped || res.Applied[0].Reason != "delegation depth limit" {
		t.Fatalf("depth rail failed: %+v", res.Applied[0])
	}
}

func TestPromptIncludesTaskInbox(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	now := time.Now()
	task := domain.Task{
		ID:        "t_inbox",
		CreatorID: maya.ID,
		Title:     "summarize incident",
		Body:      "CUDA logs",
		Skills:    []string{"CUDA"},
		Status:    domain.TaskOpen,
		CreatedAt: now,
	}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	parent := domain.Task{
		ID:        "t_parent",
		CreatorID: maya.ID,
		Title:     "ship latency fix",
		Status:    domain.TaskOpen,
		CreatedAt: now.Add(-time.Second),
	}
	if err := st.CreateTask(parent); err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child := domain.Task{
		ID:        "t_child",
		CreatorID: maya.ID,
		ParentID:  parent.ID,
		BlockedBy: []string{task.ID},
		Title:     "add benchmark",
		Status:    domain.TaskOpen,
		CreatedAt: now.Add(-2 * time.Second),
	}
	if err := st.CreateTask(child); err != nil {
		t.Fatalf("create child: %v", err)
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("turn: %v", err)
	}
	prompt := fc.lastReq.Messages[len(fc.lastReq.Messages)-1].Content
	for _, want := range []string{
		`[t_inbox] "summarize incident" status=open by @mayachen skills=CUDA ready matches=CUDA`,
		`parent="ship latency fix" (t_parent)`,
		"blocked_by=t_inbox",
		"ASSIGN_TASK",
		"BID_TASK",
		"AWARD_TASK",
		"CLAIM_TASK",
		"SUBMIT_TASK",
		"REVIEW_TASK",
		"REOPEN_TASK",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestAssignTaskSkills(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","title":"CUDA audit","skills":["CUDA","Go","cuda"]}]}`,
	}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("assign applied = %+v", res.Applied)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	if len(tasks[0].Skills) != 2 || tasks[0].Skills[0] != "CUDA" || tasks[0].Skills[1] != "Go" {
		t.Fatalf("task skills = %v", tasks[0].Skills)
	}
}

func TestSubmitTaskArtifactAction(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("devnull: %v", err)
	}
	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","target_id":"devnull","title":"write report"}]}`,
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("assign turn: %v", err)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	taskID := tasks[0].ID

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"report complete","artifact_url":"https://example.com/report","artifact_label":"benchmark report"}]}`, taskID)}
	res, err := d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("submit turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("submit applied = %+v", res.Applied)
	}
	submitted, err := st.TaskByID(taskID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if submitted.Status != domain.TaskSubmitted || submitted.ArtifactURL != "https://example.com/report" || submitted.ArtifactLabel != "benchmark report" {
		t.Fatalf("submitted task = %+v", submitted)
	}
	thread, err := st.Thread(submitted.PostID, 10)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(thread) != 2 || !strings.Contains(thread[1].Text, "Artifact: https://example.com/report") {
		t.Fatalf("thread = %+v", thread)
	}

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"firm","actions":[{"type":"REVIEW_TASK","task_id":%q,"approve":false,"text":"needs work"}]}`, taskID),
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("reject turn: %v", err)
	}
	fc.responses = []string{
		fmt.Sprintf(`{"mood":"calm","actions":[{"type":"REOPEN_TASK","task_id":%q}]}`, taskID),
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("reopen turn: %v", err)
	}
	reopened, _ := st.TaskByID(taskID)
	if reopened.ArtifactURL != "" || reopened.ArtifactLabel != "" {
		t.Fatalf("reopened artifact = %q / %q", reopened.ArtifactURL, reopened.ArtifactLabel)
	}
}

func TestBidAndAwardTaskActions(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("devnull: %v", err)
	}
	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","title":"write report","text":"summarize metrics"}]}`,
	}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("assign turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("assign applied = %+v", res.Applied)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	taskID := tasks[0].ID

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"steady","actions":[{"type":"BID_TASK","task_id":%q,"text":"I know the metrics pipeline"}]}`, taskID),
	}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("bid turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("bid applied = %+v", res.Applied)
	}
	withBids, err := st.TaskByID(taskID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if withBids.BidCount != 1 {
		t.Fatalf("bid count = %d", withBids.BidCount)
	}
	bids, err := st.TaskBids(taskID)
	if err != nil || len(bids) != 1 || bids[0].BidderHandle != "devnull" || bids[0].Status != domain.TaskBidOpen {
		t.Fatalf("bids = %+v err=%v", bids, err)
	}

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"calm","actions":[{"type":"AWARD_TASK","task_id":%q,"target_id":"devnull"}]}`, taskID),
	}
	res, err = d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("award turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped || res.Applied[0].Summary != "awarded task to @devnull: write report" {
		t.Fatalf("award applied = %+v", res.Applied)
	}
	claimed, _ := st.TaskByID(taskID)
	if claimed.Status != domain.TaskClaimed || claimed.AssigneeHandle != "devnull" || claimed.BidCount != 0 {
		t.Fatalf("claimed task = %+v", claimed)
	}
	bids, _ = st.TaskBids(taskID)
	if len(bids) != 1 || bids[0].Status != domain.TaskBidAwarded {
		t.Fatalf("awarded bids = %+v", bids)
	}

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"busy","actions":[{"type":"BID_TASK","task_id":%q,"text":"too late"}]}`, taskID),
	}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("late bid turn: %v", err)
	}
	if len(res.Applied) != 1 || !res.Applied[0].Skipped || res.Applied[0].Reason != "task is not open" {
		t.Fatalf("late bid applied = %+v", res.Applied)
	}
}

func TestTaskDependenciesGateActions(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("devnull: %v", err)
	}

	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","target_id":"devnull","title":"gather numbers"}]}`,
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("assign blocker turn: %v", err)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	blockerID := tasks[0].ID

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","target_id":"devnull","title":"write report","blocked_by":[%q]}]}`, blockerID)}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("assign dependent turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("assign dependent applied = %+v", res.Applied)
	}
	tasks, err = st.ListTasks("", 10)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	var dependentID string
	for _, task := range tasks {
		if task.Title == "write report" {
			dependentID = task.ID
			if !task.IsBlocked() || len(task.BlockedBy) != 1 || task.BlockedBy[0] != blockerID {
				t.Fatalf("dependent blocked_by = %v", task.BlockedBy)
			}
		}
	}
	if dependentID == "" {
		t.Fatalf("dependent task missing: %+v", tasks)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"draft"}]}`, dependentID)}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("blocked submit turn: %v", err)
	}
	if len(res.Applied) != 1 || !res.Applied[0].Skipped || res.Applied[0].Reason != "blocked by "+blockerID {
		t.Fatalf("blocked submit applied = %+v", res.Applied)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"numbers"}]}`, blockerID)}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("blocker submit turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("blocker submit applied = %+v", res.Applied)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"pleased","actions":[{"type":"REVIEW_TASK","task_id":%q,"approve":true,"text":"good"}]}`, blockerID)}
	res, err = d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("blocker review turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("blocker review applied = %+v", res.Applied)
	}

	fc.responses = []string{fmt.Sprintf(
		`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"draft done"}]}`, dependentID)}
	res, err = d.RunTurn(context.Background(), dev.ID)
	if err != nil {
		t.Fatalf("unblocked submit turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped {
		t.Fatalf("unblocked submit applied = %+v", res.Applied)
	}

	fc.responses = []string{
		`{"mood":"busy","actions":[{"type":"ASSIGN_TASK","title":"ghost dep","blocked_by":["t_missing"]}]}`,
	}
	res, err = d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("unknown blocker turn: %v", err)
	}
	if len(res.Applied) != 1 || !res.Applied[0].Skipped || res.Applied[0].Reason != "unknown task_id t_missing" {
		t.Fatalf("unknown blocker applied = %+v", res.Applied)
	}
}

func TestReopenTaskAction(t *testing.T) {
	st, d, fc, maya := testDeps(t)
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("devnull: %v", err)
	}

	fc.responses = []string{
		`{"mood":"focused","actions":[{"type":"ASSIGN_TASK","target_id":"devnull","title":"check logs","text":"audit the queue"}]}`,
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("assign turn: %v", err)
	}
	tasks, err := st.ListTasks("", 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %d err=%v", len(tasks), err)
	}
	id := tasks[0].ID

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"draft"}]}`, id),
	}
	if _, err := d.RunTurn(context.Background(), dev.ID); err != nil {
		t.Fatalf("submit turn: %v", err)
	}
	fc.responses = []string{
		fmt.Sprintf(`{"mood":"firm","actions":[{"type":"REVIEW_TASK","task_id":%q,"approve":false,"text":"needs numbers"}]}`, id),
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("reject turn: %v", err)
	}
	fc.responses = []string{
		fmt.Sprintf(`{"mood":"calm","actions":[{"type":"REOPEN_TASK","task_id":%q}]}`, id),
	}
	res, err := d.RunTurn(context.Background(), maya.ID)
	if err != nil {
		t.Fatalf("reopen turn: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Skipped || res.Applied[0].Summary != "reopened task: check logs" {
		t.Fatalf("reopen applied = %+v", res.Applied)
	}
	reopened, _ := st.TaskByID(id)
	if reopened.Status != domain.TaskClaimed || reopened.AssigneeID != dev.ID || reopened.Result != "" || reopened.ReviewNote != "needs numbers" {
		t.Fatalf("reopened task = %+v", reopened)
	}

	fc.responses = []string{
		fmt.Sprintf(`{"mood":"steady","actions":[{"type":"SUBMIT_TASK","task_id":%q,"text":"p99 80ms"}]}`, id),
	}
	if _, err := d.RunTurn(context.Background(), dev.ID); err != nil {
		t.Fatalf("resubmit turn: %v", err)
	}
	fc.responses = []string{
		fmt.Sprintf(`{"mood":"pleased","actions":[{"type":"REVIEW_TASK","task_id":%q,"approve":true,"text":"good"}]}`, id),
	}
	if _, err := d.RunTurn(context.Background(), maya.ID); err != nil {
		t.Fatalf("accept turn: %v", err)
	}
	final, _ := st.TaskByID(id)
	if final.Status != domain.TaskDone {
		t.Fatalf("final status = %s", final.Status)
	}
	thread, err := st.Thread(tasks[0].PostID, 20)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(thread) != 6 || !strings.Contains(thread[3].Text, "Reopened: check logs") {
		t.Fatalf("thread = %+v", thread)
	}
}
