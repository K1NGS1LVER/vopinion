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

func TestTaskDependenciesAndStats(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	now := time.Now()
	blocker := domain.Task{
		ID:        "t_blocker",
		CreatorID: maya.ID,
		Title:     "gather numbers",
		Status:    domain.TaskOpen,
		CreatedAt: now,
	}
	if err := st.CreateTask(blocker); err != nil {
		t.Fatalf("create blocker: %v", err)
	}
	dependent := domain.Task{
		ID:        "t_dep",
		CreatorID: maya.ID,
		BlockedBy: []string{blocker.ID, blocker.ID},
		Title:     "write report",
		Status:    domain.TaskOpen,
		CreatedAt: now.Add(time.Second),
	}
	if err := st.CreateTask(dependent); err != nil {
		t.Fatalf("create dependent: %v", err)
	}
	got, err := st.TaskByID(dependent.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if !got.IsBlocked() || len(got.BlockedBy) != 1 || got.BlockedBy[0] != blocker.ID {
		t.Fatalf("dependent blocked_by = %v", got.BlockedBy)
	}
	blockers, err := st.TaskBlockers(dependent.ID)
	if err != nil {
		t.Fatalf("blockers: %v", err)
	}
	if len(blockers) != 1 || blockers[0].ID != blocker.ID {
		t.Fatalf("blockers = %+v", blockers)
	}
	dependents, err := st.TaskDependents(blocker.ID)
	if err != nil {
		t.Fatalf("dependents: %v", err)
	}
	if len(dependents) != 1 || dependents[0].ID != dependent.ID {
		t.Fatalf("dependents = %+v", dependents)
	}
	depends, err := st.TaskDependsOn(dependent.ID, blocker.ID)
	if err != nil || !depends {
		t.Fatalf("depends = %v err=%v", depends, err)
	}
	reverse, err := st.TaskDependsOn(blocker.ID, dependent.ID)
	if err != nil || reverse {
		t.Fatalf("reverse depends = %v err=%v", reverse, err)
	}

	inbox, err := st.TaskInbox(maya.ID, 10)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if len(inbox) != 2 || inbox[0].ID != blocker.ID || !inbox[1].IsBlocked() {
		t.Fatalf("inbox = %+v", inbox)
	}

	stats, err := st.TaskStats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Blocked != 1 || stats.Ready != 1 || stats.DependencyViolations != 0 {
		t.Fatalf("stats = %+v", stats)
	}

	blocker.Status = domain.TaskDone
	blocker.UpdatedAt = now
	if err := st.UpdateTask(blocker); err != nil {
		t.Fatalf("complete blocker: %v", err)
	}
	got, err = st.TaskByID(dependent.ID)
	if err != nil {
		t.Fatalf("by id after complete: %v", err)
	}
	if got.IsBlocked() {
		t.Fatalf("dependent still blocked by %v", got.BlockedBy)
	}
	blockers, err = st.TaskBlockers(dependent.ID)
	if err != nil {
		t.Fatalf("blockers after complete: %v", err)
	}
	if len(blockers) != 1 || blockers[0].Status != domain.TaskDone {
		t.Fatalf("blockers after complete = %+v", blockers)
	}
	stats, err = st.TaskStats()
	if err != nil {
		t.Fatalf("stats after complete: %v", err)
	}
	if stats.Blocked != 0 || stats.Ready != 1 || stats.DependencyViolations != 0 {
		t.Fatalf("stats after complete = %+v", stats)
	}
}

func TestTaskStatsCountsDependencyViolations(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	now := time.Now()
	blocker := domain.Task{ID: "t_blocker", CreatorID: maya.ID, Title: "blocker", Status: domain.TaskOpen, CreatedAt: now}
	if err := st.CreateTask(blocker); err != nil {
		t.Fatalf("create blocker: %v", err)
	}
	dependent := domain.Task{
		ID:         "t_dep",
		CreatorID:  maya.ID,
		AssigneeID: maya.ID,
		BlockedBy:  []string{blocker.ID},
		Title:      "dependent",
		Status:     domain.TaskSubmitted,
		CreatedAt:  now.Add(time.Second),
		UpdatedAt:  now.Add(time.Second),
	}
	if err := st.CreateTask(dependent); err != nil {
		t.Fatalf("create dependent: %v", err)
	}
	stats, err := st.TaskStats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.DependencyViolations != 1 || stats.Blocked != 0 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestTaskSkillsAndCandidates(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	now := time.Now()
	cu := domain.Task{
		ID:        "t_cuda",
		CreatorID: dan.ID,
		Title:     "optimize kernels",
		Skills:    []string{"CUDA", "cuda", " Go "},
		Status:    domain.TaskOpen,
		CreatedAt: now,
	}
	if err := st.CreateTask(cu); err != nil {
		t.Fatalf("create cuda task: %v", err)
	}
	other := domain.Task{
		ID:        "t_other",
		CreatorID: dan.ID,
		Title:     "write a haiku",
		Status:    domain.TaskOpen,
		CreatedAt: now.Add(time.Second),
	}
	if err := st.CreateTask(other); err != nil {
		t.Fatalf("create other task: %v", err)
	}
	got, err := st.TaskByID(cu.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if len(got.Skills) != 2 || got.Skills[0] != "CUDA" || got.Skills[1] != "Go" {
		t.Fatalf("skills = %v", got.Skills)
	}
	inbox, err := st.TaskInbox(maya.ID, 10)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if len(inbox) != 2 || inbox[0].ID != cu.ID || inbox[1].ID != other.ID {
		t.Fatalf("inbox order = %+v", inbox)
	}
	if len(inbox[0].MatchSkills) != 2 || inbox[0].MatchSkills[0] != "CUDA" || inbox[0].MatchSkills[1] != "Go" {
		t.Fatalf("match skills = %v", inbox[0].MatchSkills)
	}

	candidates, err := st.TaskCandidates(got, 5)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if len(candidates) == 0 || candidates[0].Handle != "mayachen" {
		t.Fatalf("candidates = %+v", candidates)
	}
	if len(candidates[0].MatchedSkills) != 2 || candidates[0].MatchedSkills[0] != "CUDA" || candidates[0].MatchedSkills[1] != "Go" {
		t.Fatalf("candidate matches = %v", candidates[0].MatchedSkills)
	}
	for _, c := range candidates {
		if c.AccountID == dan.ID {
			t.Fatal("creator should not be a candidate")
		}
	}
}

func TestTaskBidsAndNotifications(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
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
	now := time.Now()
	task := domain.Task{ID: "t_open", CreatorID: dan.ID, Title: "write report", Status: domain.TaskOpen, CreatedAt: now}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := st.UpsertTaskBid(domain.TaskBid{
		ID: "b_1", TaskID: task.ID, BidderID: maya.ID, Pitch: "first pitch",
		Status: domain.TaskBidOpen, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("bid: %v", err)
	}
	got, err := st.TaskByID(task.ID)
	if err != nil || got.BidCount != 1 {
		t.Fatalf("task bid count = %+v err=%v", got, err)
	}
	notifs, err := st.TaskNotifications(dan.ID, 10)
	if err != nil {
		t.Fatalf("notifications: %v", err)
	}
	if len(notifs) != 1 || notifs[0].ID != task.ID || notifs[0].BidCount != 1 {
		t.Fatalf("bid notifications = %+v", notifs)
	}
	bid, err := st.TaskBidByTaskAndBidder(task.ID, maya.ID)
	if err != nil || bid.BidderHandle != "mayachen" || bid.Pitch != "first pitch" {
		t.Fatalf("bid view = %+v err=%v", bid, err)
	}
	got.AssigneeID = maya.ID
	got.Status = domain.TaskClaimed
	got.UpdatedAt = now
	if err := st.AwardTaskBid(got.Task, bid.ID); err != nil {
		t.Fatalf("award: %v", err)
	}
	bid, err = st.TaskBidByTaskAndBidder(task.ID, maya.ID)
	if err != nil || bid.Status != domain.TaskBidAwarded {
		t.Fatalf("awarded bid = %+v err=%v", bid, err)
	}
	got, err = st.TaskByID(task.ID)
	if err != nil || got.Status != domain.TaskClaimed || got.BidCount != 0 {
		t.Fatalf("awarded task = %+v err=%v", got, err)
	}
}

func TestTaskArtifactsStore(t *testing.T) {
	st := openTest(t)
	if err := Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	maya, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("maya: %v", err)
	}
	now := time.Now()
	task := domain.Task{ID: "t_art", CreatorID: maya.ID, Title: "report", Status: domain.TaskClaimed, AssigneeID: maya.ID, CreatedAt: now}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := st.SaveTaskArtifact(task.ID, "https://example.com/report", "report", now); err != nil {
		t.Fatalf("save artifact: %v", err)
	}
	got, err := st.TaskByID(task.ID)
	if err != nil || got.ArtifactURL != "https://example.com/report" || got.ArtifactLabel != "report" {
		t.Fatalf("artifact task = %+v err=%v", got, err)
	}
	if err := st.SaveTaskArtifact(task.ID, "https://example.com/final", "final", now.Add(time.Second)); err != nil {
		t.Fatalf("update artifact: %v", err)
	}
	got, err = st.TaskByID(task.ID)
	if err != nil || got.ArtifactURL != "https://example.com/final" || got.ArtifactLabel != "final" {
		t.Fatalf("updated artifact task = %+v err=%v", got, err)
	}
	if err := st.DeleteTaskArtifact(task.ID); err != nil {
		t.Fatalf("delete artifact: %v", err)
	}
	got, err = st.TaskByID(task.ID)
	if err != nil || got.ArtifactURL != "" || got.ArtifactLabel != "" {
		t.Fatalf("cleared artifact task = %+v err=%v", got, err)
	}
}
