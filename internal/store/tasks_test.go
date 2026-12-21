package store

import (
	"testing"
	"time"

	"vopinion/internal/domain"
)

func TestTaskLifecycleAndStats(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	dev, err := st.AccountByHandle("devnull")
	if err != nil {
		t.Fatalf("dev: %v", err)
	}
	now := time.Now()
	root := domain.Task{
		ID:        "t_root",
		CreatorID: maya.ID,
		Title:     "root task",
		Status:    domain.TaskOpen,
		CreatedAt: now,
	}
	if err := st.CreateTask(root); err != nil {
		t.Fatalf("create root: %v", err)
	}
	child := domain.Task{
		ID:         "t_child",
		CreatorID:  dev.ID,
		AssigneeID: maya.ID,
		ParentID:   root.ID,
		Title:      "child task",
		Status:     domain.TaskClaimed,
		CreatedAt:  now,
	}
	if err := st.CreateTask(child); err != nil {
		t.Fatalf("create child: %v", err)
	}
	depth, err := st.TaskDepth(child.ID)
	if err != nil {
		t.Fatalf("depth: %v", err)
	}
	if depth != 1 {
		t.Fatalf("depth = %d, want 1", depth)
	}

	got, err := st.TaskByID(child.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if got.CreatorHandle != "devnull" || got.AssigneeHandle != "mayachen" {
		t.Fatalf("handles = %q / %q", got.CreatorHandle, got.AssigneeHandle)
	}
	if got.ParentTitle != "root task" {
		t.Fatalf("parent title = %q, want root task", got.ParentTitle)
	}
	children, err := st.TaskChildren(root.ID)
	if err != nil {
		t.Fatalf("children: %v", err)
	}
	if len(children) != 1 || children[0].ID != child.ID || children[0].ParentTitle != root.Title {
		t.Fatalf("children = %+v", children)
	}

	inbox, err := st.TaskInbox(maya.ID, 10)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if len(inbox) != 2 {
		t.Fatalf("inbox = %d, want 2", len(inbox))
	}

	got.Status = domain.TaskSubmitted
	got.Result = "done"
	got.UpdatedAt = now
	if err := st.UpdateTask(got.Task); err != nil {
		t.Fatalf("update: %v", err)
	}
	stats, err := st.TaskStats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Total != 2 || stats.Open != 1 || stats.Submitted != 1 || stats.Orphans != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.MaxDepth != 1 {
		t.Fatalf("max depth = %d, want 1", stats.MaxDepth)
	}

	devNotifs, err := st.TaskNotifications(dev.ID, 10)
	if err != nil {
		t.Fatalf("dev notifications: %v", err)
	}
	if len(devNotifs) != 1 || devNotifs[0].ID != child.ID {
		t.Fatalf("dev notifications = %+v", devNotifs)
	}
	mayaNotifs, err := st.TaskNotifications(maya.ID, 10)
	if err != nil {
		t.Fatalf("maya notifications: %v", err)
	}
	if len(mayaNotifs) != 0 {
		t.Fatalf("maya notifications = %+v", mayaNotifs)
	}

	got.Status = domain.TaskDone
	got.UpdatedAt = now
	if err := st.UpdateTask(got.Task); err != nil {
		t.Fatalf("update done: %v", err)
	}
	mayaNotifs, err = st.TaskNotifications(maya.ID, 10)
	if err != nil {
		t.Fatalf("maya done notifications: %v", err)
	}
	if len(mayaNotifs) != 1 || mayaNotifs[0].Status != domain.TaskDone {
		t.Fatalf("maya done notifications = %+v", mayaNotifs)
	}
	_, _, _, mayaRep, err := st.AccountStats(maya.ID)
	if err != nil {
		t.Fatalf("maya stats: %v", err)
	}
	if mayaRep != 2 {
		t.Fatalf("maya reputation = %d, want 2", mayaRep)
	}
	_, _, _, devRep, err := st.AccountStats(dev.ID)
	if err != nil {
		t.Fatalf("dev stats: %v", err)
	}
	if devRep != 1 {
		t.Fatalf("dev reputation = %d, want 1", devRep)
	}
	mayaCreated, mayaAssigned, mayaDone, err := st.AccountTaskStats(maya.ID)
	if err != nil {
		t.Fatalf("maya task stats: %v", err)
	}
	if mayaCreated != 1 || mayaAssigned != 1 || mayaDone != 1 {
		t.Fatalf("maya task stats = %d/%d/%d, want 1/1/1", mayaCreated, mayaAssigned, mayaDone)
	}
	devCreated, devAssigned, devDone, err := st.AccountTaskStats(dev.ID)
	if err != nil {
		t.Fatalf("dev task stats: %v", err)
	}
	if devCreated != 1 || devAssigned != 0 || devDone != 0 {
		t.Fatalf("dev task stats = %d/%d/%d, want 1/0/0", devCreated, devAssigned, devDone)
	}
}

func TestTaskInboxRanksSkillMatches(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	now := time.Now()
	tasks := []domain.Task{
		{ID: "t_good", CreatorID: maya.ID, Title: "a good idea", Status: domain.TaskOpen, CreatedAt: now.Add(3 * time.Second)},
		{ID: "t_cuda", CreatorID: maya.ID, Title: "CUDA kernel audit", Status: domain.TaskOpen, CreatedAt: now.Add(2 * time.Second)},
		{ID: "t_go", CreatorID: maya.ID, Title: "tune Go scheduler", Body: "scheduling and capacity planning", Status: domain.TaskOpen, CreatedAt: now},
	}
	for _, task := range tasks {
		if err := st.CreateTask(task); err != nil {
			t.Fatalf("create %s: %v", task.ID, err)
		}
	}
	inbox, err := st.TaskInbox(maya.ID, 3)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if len(inbox) != 3 {
		t.Fatalf("inbox = %d, want 3", len(inbox))
	}
	if inbox[0].ID != "t_go" || len(inbox[0].MatchSkills) != 3 {
		t.Fatalf("first inbox = %s matches=%v, want t_go with 3 matches", inbox[0].ID, inbox[0].MatchSkills)
	}
	if inbox[1].ID != "t_cuda" || len(inbox[1].MatchSkills) != 1 || inbox[1].MatchSkills[0] != "CUDA" {
		t.Fatalf("second inbox = %s matches=%v, want t_cuda with CUDA", inbox[1].ID, inbox[1].MatchSkills)
	}
	if inbox[2].ID != "t_good" || len(inbox[2].MatchSkills) != 0 {
		t.Fatalf("third inbox = %s matches=%v, want t_good with no matches", inbox[2].ID, inbox[2].MatchSkills)
	}
}
