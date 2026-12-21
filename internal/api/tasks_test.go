package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type tasksResp struct {
	Count int `json:"count"`
	Tasks []struct {
		ID             string   `json:"id"`
		CreatorHandle  string   `json:"creator_handle"`
		AssigneeHandle string   `json:"assignee_handle"`
		Title          string   `json:"title"`
		Status         string   `json:"status"`
		Blocked        bool     `json:"blocked"`
		BlockedBy      []string `json:"blocked_by"`
		Skills         []string `json:"skills"`
		BidCount       int      `json:"bid_count"`
		ParentID       string   `json:"parent_id"`
		ParentTitle    string   `json:"parent_title"`
		PostID         string   `json:"post_id"`
	} `json:"tasks"`
}

func TestTasksCreateAndList(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"check the queue","body":"look at p99","assignee":"mayachen"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.PostID == "" {
		t.Fatalf("created task missing post_id: %s", body)
	}
	status, postBody := fetch(t, srv.URL+"/api/posts/"+created.PostID)
	if status != http.StatusOK {
		t.Fatalf("task post status = %d body=%s", status, postBody)
	}
	var post struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(postBody, &post); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if post.Kind != "task" || !strings.Contains(post.Text, "check the queue") {
		t.Fatalf("task post = %s", postBody)
	}

	status, body = fetch(t, srv.URL+"/api/tasks")
	if status != http.StatusOK {
		t.Fatalf("list status = %d", status)
	}
	var got tasksResp
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Count != 1 || got.Tasks[0].Title != "check the queue" {
		t.Fatalf("tasks = %s", body)
	}
	if got.Tasks[0].Status != "claimed" || got.Tasks[0].AssigneeHandle != "mayachen" {
		t.Fatalf("task = %+v", got.Tasks[0])
	}
	if got.Tasks[0].CreatorHandle != "dan" {
		t.Fatalf("creator = %q", got.Tasks[0].CreatorHandle)
	}
	if got.Tasks[0].PostID == "" {
		t.Fatalf("task missing post_id: %+v", got.Tasks[0])
	}

	status, body = fetch(t, srv.URL+"/api/notifications?viewer=mayachen")
	if status != http.StatusOK {
		t.Fatalf("notifications status = %d body=%s", status, body)
	}
	var notifs struct {
		Tasks []struct {
			Title  string `json:"title"`
			Status string `json:"status"`
			PostID string `json:"post_id"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(body, &notifs); err != nil {
		t.Fatalf("decode notifications: %v", err)
	}
	if len(notifs.Tasks) != 1 || notifs.Tasks[0].Title != "check the queue" || notifs.Tasks[0].PostID == "" {
		t.Fatalf("task notifications = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"open task"}`)
	if status != http.StatusCreated {
		t.Fatalf("open create status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"self","assignee":"dan"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("self-assign status = %d body=%s", status, body)
	}
	status, body = fetch(t, srv.URL+"/api/tasks?status=open")
	if status != http.StatusOK {
		t.Fatalf("filter status = %d", status)
	}
	var open tasksResp
	if err := json.Unmarshal(body, &open); err != nil {
		t.Fatalf("decode open: %v", err)
	}
	if open.Count != 1 || open.Tasks[0].Status != "open" {
		t.Fatalf("open tasks = %s", body)
	}
	if strings.Contains(string(body), "self") {
		t.Fatalf("unexpected self task in %s", body)
	}
}

func TestTaskDetailWithSubtask(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"ship latency fix","body":"p99 under 100ms"}`)
	if status != http.StatusCreated {
		t.Fatalf("create root status = %d body=%s", status, body)
	}
	var root struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("decode root: %v", err)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=mayachen",
		`{"title":"add benchmark","body":"compare before and after","assignee":"devnull","parent_id":"`+root.ID+`"}`)
	if status != http.StatusCreated {
		t.Fatalf("create subtask status = %d body=%s", status, body)
	}
	var child struct {
		ID          string `json:"id"`
		ParentID    string `json:"parent_id"`
		ParentTitle string `json:"parent_title"`
	}
	if err := json.Unmarshal(body, &child); err != nil {
		t.Fatalf("decode child: %v", err)
	}
	if child.ParentID != root.ID || child.ParentTitle != "ship latency fix" {
		t.Fatalf("child = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+child.ID)
	if status != http.StatusOK {
		t.Fatalf("child detail status = %d body=%s", status, body)
	}
	var detail struct {
		ID     string `json:"id"`
		Parent *struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"parent"`
		Children []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"children"`
		ChildrenDone  int `json:"children_done"`
		ChildrenTotal int `json:"children_total"`
		Blockers      []struct {
			ID string `json:"id"`
		} `json:"blockers"`
		Blocking []struct {
			ID string `json:"id"`
		} `json:"blocking"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode child detail: %v", err)
	}
	if detail.ID != child.ID || detail.Parent == nil || detail.Parent.ID != root.ID || detail.Parent.Title != "ship latency fix" {
		t.Fatalf("child detail = %s", body)
	}
	if detail.Children == nil || len(detail.Children) != 0 {
		t.Fatalf("child children = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+root.ID)
	if status != http.StatusOK {
		t.Fatalf("root detail status = %d body=%s", status, body)
	}
	var rootDetail struct {
		ID     string `json:"id"`
		Parent *struct {
			ID string `json:"id"`
		} `json:"parent"`
		Children []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"children"`
	}
	if err := json.Unmarshal(body, &rootDetail); err != nil {
		t.Fatalf("decode root detail: %v", err)
	}
	if rootDetail.ID != root.ID || rootDetail.Parent != nil || len(rootDetail.Children) != 1 || rootDetail.Children[0].ID != child.ID || rootDetail.Children[0].Title != "add benchmark" {
		t.Fatalf("root detail = %s", body)
	}
	if detail.ChildrenDone != 0 || detail.ChildrenTotal != 0 || len(detail.Blockers) != 0 || len(detail.Blocking) != 0 {
		t.Fatalf("child detail extras = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+child.ID+"/submit?as=devnull",
		`{"text":"benchmark shipped"}`)
	if status != http.StatusOK {
		t.Fatalf("subtask submit status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+child.ID+"/review?as=mayachen",
		`{"approve":true,"text":"good"}`)
	if status != http.StatusOK {
		t.Fatalf("subtask review status = %d body=%s", status, body)
	}
	status, body = fetch(t, srv.URL+"/api/tasks/"+root.ID)
	if status != http.StatusOK {
		t.Fatalf("root detail after child done status = %d body=%s", status, body)
	}
	var progressed struct {
		ChildrenDone  int `json:"children_done"`
		ChildrenTotal int `json:"children_total"`
	}
	if err := json.Unmarshal(body, &progressed); err != nil {
		t.Fatalf("decode progress: %v", err)
	}
	if progressed.ChildrenDone != 1 || progressed.ChildrenTotal != 1 {
		t.Fatalf("root progress = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/t_missing")
	if status != http.StatusNotFound {
		t.Fatalf("unknown task detail status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"orphan","parent_id":"t_missing"}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "unknown task_id") {
		t.Fatalf("unknown parent status = %d body=%s", status, body)
	}
}

func TestTaskDependenciesUnblock(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"gather numbers","body":"metrics for the report"}`)
	if status != http.StatusCreated {
		t.Fatalf("create blocker status = %d body=%s", status, body)
	}
	var blocker struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &blocker); err != nil {
		t.Fatalf("decode blocker: %v", err)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"write report","blocked_by":["`+blocker.ID+`"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create dependent status = %d body=%s", status, body)
	}
	var dependent struct {
		ID        string   `json:"id"`
		Blocked   bool     `json:"blocked"`
		BlockedBy []string `json:"blocked_by"`
	}
	if err := json.Unmarshal(body, &dependent); err != nil {
		t.Fatalf("decode dependent: %v", err)
	}
	if !dependent.Blocked || len(dependent.BlockedBy) != 1 || dependent.BlockedBy[0] != blocker.ID {
		t.Fatalf("dependent = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"assigned report","assignee":"devnull","blocked_by":["`+blocker.ID+`"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create assigned status = %d body=%s", status, body)
	}
	var assigned struct {
		ID      string `json:"id"`
		Blocked bool   `json:"blocked"`
	}
	if err := json.Unmarshal(body, &assigned); err != nil {
		t.Fatalf("decode assigned: %v", err)
	}
	if !assigned.Blocked {
		t.Fatalf("assigned task should be blocked: %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks?status=open")
	if status != http.StatusOK {
		t.Fatalf("list status = %d body=%s", status, body)
	}
	var listed tasksResp
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	for _, task := range listed.Tasks {
		switch task.ID {
		case blocker.ID:
			if task.Blocked || len(task.BlockedBy) != 0 {
				t.Fatalf("blocker should be ready: %+v", task)
			}
		case dependent.ID:
			if !task.Blocked || len(task.BlockedBy) != 1 || task.BlockedBy[0] != blocker.ID {
				t.Fatalf("dependent list task = %+v", task)
			}
		}
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+dependent.ID+"/claim?as=mayachen", `{}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "blocked by "+blocker.ID) {
		t.Fatalf("claim blocked status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+assigned.ID+"/submit?as=devnull",
		`{"text":"premature"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "blocked by "+blocker.ID) {
		t.Fatalf("submit blocked status = %d body=%s", status, body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+dependent.ID)
	if status != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", status, body)
	}
	var detail struct {
		Blocked   bool     `json:"blocked"`
		BlockedBy []string `json:"blocked_by"`
		Blockers  []struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			Status string `json:"status"`
		} `json:"blockers"`
		Blocking []struct {
			ID string `json:"id"`
		} `json:"blocking"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if !detail.Blocked || len(detail.Blockers) != 1 || detail.Blockers[0].ID != blocker.ID ||
		detail.Blockers[0].Title != "gather numbers" || detail.Blockers[0].Status != "open" || len(detail.Blocking) != 0 {
		t.Fatalf("dependent detail = %s", body)
	}
	status, body = fetch(t, srv.URL+"/api/tasks/"+blocker.ID)
	if status != http.StatusOK {
		t.Fatalf("blocker detail status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode blocker detail: %v", err)
	}
	if detail.Blocked || len(detail.Blockers) != 0 || len(detail.Blocking) != 2 {
		t.Fatalf("blocker detail = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"bad dependency","blocked_by":["t_missing"]}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "unknown task_id t_missing") {
		t.Fatalf("unknown blocker status = %d body=%s", status, body)
	}

	for _, step := range []struct {
		path string
		body string
	}{
		{"/api/tasks/" + blocker.ID + "/claim?as=mayachen", `{}`},
		{"/api/tasks/" + blocker.ID + "/submit?as=mayachen", `{"text":"numbers collected"}`},
		{"/api/tasks/" + blocker.ID + "/review?as=dan", `{"approve":true,"text":"good"}`},
	} {
		status, body = send(t, http.MethodPost, srv.URL+step.path, step.body)
		if status != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", step.path, status, body)
		}
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+dependent.ID)
	if status != http.StatusOK {
		t.Fatalf("unblocked detail status = %d body=%s", status, body)
	}
	detail = struct {
		Blocked   bool     `json:"blocked"`
		BlockedBy []string `json:"blocked_by"`
		Blockers  []struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			Status string `json:"status"`
		} `json:"blockers"`
		Blocking []struct {
			ID string `json:"id"`
		} `json:"blocking"`
	}{}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode unblocked detail: %v", err)
	}
	if detail.Blocked || len(detail.BlockedBy) != 0 || len(detail.Blockers) != 1 || detail.Blockers[0].Status != "done" {
		t.Fatalf("unblocked detail = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+dependent.ID+"/claim?as=mayachen", `{}`)
	if status != http.StatusOK {
		t.Fatalf("claim unblocked status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+assigned.ID+"/submit?as=devnull",
		`{"text":"report written"}`)
	if status != http.StatusOK {
		t.Fatalf("submit unblocked status = %d body=%s", status, body)
	}
}

func TestTaskSkillsAndCandidatesAPI(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"optimize kernels","body":"p99 latency","skills":["CUDA","Go","cuda"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID     string   `json:"id"`
		Skills []string `json:"skills"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if len(created.Skills) != 2 || created.Skills[0] != "CUDA" || created.Skills[1] != "Go" {
		t.Fatalf("created skills = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"too skilled","skills":["1","2","3","4","5","6"]}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "too many skills") {
		t.Fatalf("too many skills status = %d body=%s", status, body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks?status=open")
	if status != http.StatusOK {
		t.Fatalf("list status = %d body=%s", status, body)
	}
	var listed tasksResp
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listed.Count != 1 || len(listed.Tasks[0].Skills) != 2 || listed.Tasks[0].Skills[0] != "CUDA" {
		t.Fatalf("listed tasks = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+created.ID+"/candidates?limit=3")
	if status != http.StatusOK {
		t.Fatalf("candidates status = %d body=%s", status, body)
	}
	var candidates struct {
		TaskID string `json:"task_id"`
		Count  int    `json:"count"`
		List   []struct {
			AccountID     string   `json:"account_id"`
			Handle        string   `json:"handle"`
			DisplayName   string   `json:"display_name"`
			MatchedSkills []string `json:"matched_skills"`
			ActiveTasks   int      `json:"active_tasks"`
			DoneTasks     int      `json:"done_tasks"`
			Score         int      `json:"score"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &candidates); err != nil {
		t.Fatalf("decode candidates: %v", err)
	}
	if candidates.TaskID != created.ID || candidates.Count == 0 || len(candidates.List) != candidates.Count {
		t.Fatalf("candidates response = %s", body)
	}
	top := candidates.List[0]
	if top.Handle != "mayachen" || len(top.MatchedSkills) != 2 || top.MatchedSkills[0] != "CUDA" || top.MatchedSkills[1] != "Go" {
		t.Fatalf("top candidate = %+v", top)
	}
	if top.ActiveTasks != 0 || top.DoneTasks != 0 || top.Score != 20 {
		t.Fatalf("top candidate stats = %+v", top)
	}
	for _, c := range candidates.List {
		if c.Handle == "dan" {
			t.Fatalf("creator listed as candidate: %s", body)
		}
	}

	status, body = fetch(t, srv.URL+"/api/tasks/t_missing/candidates")
	if status != http.StatusNotFound {
		t.Fatalf("unknown candidates status = %d body=%s", status, body)
	}
}

func TestTaskBidsAndAwardAPI(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"write report","body":"summarize metrics"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	type bidResp struct {
		ID           string `json:"id"`
		TaskID       string `json:"task_id"`
		BidderHandle string `json:"bidder_handle"`
		Pitch        string `json:"pitch"`
		Status       string `json:"status"`
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/bid?as=mayachen",
		`{"text":"I know the metrics pipeline"}`)
	if status != http.StatusOK {
		t.Fatalf("bid status = %d body=%s", status, body)
	}
	var bid bidResp
	if err := json.Unmarshal(body, &bid); err != nil {
		t.Fatalf("decode bid: %v", err)
	}
	if bid.ID == "" || bid.TaskID != created.ID || bid.BidderHandle != "mayachen" || bid.Status != "open" {
		t.Fatalf("bid = %s", body)
	}
	firstBidID := bid.ID

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/bid?as=mayachen",
		`{"text":"Updated pitch"}`)
	if status != http.StatusOK {
		t.Fatalf("update bid status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &bid); err != nil {
		t.Fatalf("decode updated bid: %v", err)
	}
	if bid.ID != firstBidID || bid.Pitch != "Updated pitch" {
		t.Fatalf("updated bid = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/bid?as=dan",
		`{"text":"own task"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "creator cannot bid") {
		t.Fatalf("own bid status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/bid?as=devnull",
		`{"text":"   "}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "empty bid pitch") {
		t.Fatalf("empty bid status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/bid?as=devnull",
		`{"text":"I have the logs"}`)
	if status != http.StatusOK {
		t.Fatalf("dev bid status = %d body=%s", status, body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+created.ID)
	if status != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", status, body)
	}
	var detail struct {
		BidCount int       `json:"bid_count"`
		Bids     []bidResp `json:"bids"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.BidCount != 2 || len(detail.Bids) != 2 || detail.Bids[0].Pitch != "Updated pitch" || detail.Bids[1].BidderHandle != "devnull" {
		t.Fatalf("detail bids = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/notifications?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("notifications status = %d body=%s", status, body)
	}
	var notifs struct {
		Tasks []struct {
			ID       string `json:"id"`
			BidCount int    `json:"bid_count"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(body, &notifs); err != nil {
		t.Fatalf("decode notifications: %v", err)
	}
	foundBidNotice := false
	for _, task := range notifs.Tasks {
		if task.ID == created.ID && task.BidCount == 2 {
			foundBidNotice = true
		}
	}
	if !foundBidNotice {
		t.Fatalf("bid notification missing: %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/award?as=mayachen",
		`{"bidder":"devnull"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "only the creator can award") {
		t.Fatalf("non-creator award status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/award?as=dan",
		`{"bidder":"sk8rboi"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "no bid from @sk8rboi") {
		t.Fatalf("non-bidder award status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/award?as=dan",
		`{"bidder":"mayachen"}`)
	if status != http.StatusOK {
		t.Fatalf("award status = %d body=%s", status, body)
	}
	var awarded struct {
		Status         string `json:"status"`
		AssigneeHandle string `json:"assignee_handle"`
		BidCount       int    `json:"bid_count"`
	}
	if err := json.Unmarshal(body, &awarded); err != nil {
		t.Fatalf("decode award: %v", err)
	}
	if awarded.Status != "claimed" || awarded.AssigneeHandle != "mayachen" || awarded.BidCount != 0 {
		t.Fatalf("awarded = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+created.ID)
	if status != http.StatusOK {
		t.Fatalf("awarded detail status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode awarded detail: %v", err)
	}
	if detail.BidCount != 0 || len(detail.Bids) != 2 || detail.Bids[0].Status != "awarded" || detail.Bids[1].Status != "lost" {
		t.Fatalf("awarded detail = %s", body)
	}
	status, body = fetch(t, srv.URL+"/api/posts/"+created.PostID+"/thread")
	if status != http.StatusOK {
		t.Fatalf("thread status = %d body=%s", status, body)
	}
	var thread struct {
		Count int `json:"count"`
		Posts []struct {
			Text string `json:"text"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(body, &thread); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if thread.Count != 2 || !strings.Contains(thread.Posts[1].Text, "Awarded to @mayachen: Updated pitch") {
		t.Fatalf("award thread = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/award?as=dan",
		`{"bidder":"mayachen"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "task is not open") {
		t.Fatalf("double award status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/t_missing/bid?as=mayachen",
		`{"text":"ghost"}`)
	if status != http.StatusNotFound {
		t.Fatalf("unknown task bid status = %d body=%s", status, body)
	}
}

func TestTaskArtifactSubmissionAPI(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"audit p99","body":"write up findings","assignee":"mayachen"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=mayachen",
		`{"text":"done","artifact_url":"javascript:alert(1)","artifact_label":"bad"}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "invalid artifact_url") {
		t.Fatalf("javascript artifact status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=mayachen",
		`{"text":"done","artifact_label":"label only"}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "artifact label requires artifact_url") {
		t.Fatalf("label only status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=mayachen",
		`{"text":"p99 audit complete","artifact_url":"https://example.com/report","artifact_label":"Benchmark report"}`)
	if status != http.StatusOK {
		t.Fatalf("submit artifact status = %d body=%s", status, body)
	}
	var submitted struct {
		Status        string `json:"status"`
		ArtifactURL   string `json:"artifact_url"`
		ArtifactLabel string `json:"artifact_label"`
	}
	if err := json.Unmarshal(body, &submitted); err != nil {
		t.Fatalf("decode submitted: %v", err)
	}
	if submitted.Status != "submitted" || submitted.ArtifactURL != "https://example.com/report" || submitted.ArtifactLabel != "Benchmark report" {
		t.Fatalf("submitted = %s", body)
	}

	status, body = fetch(t, srv.URL+"/api/tasks/"+created.ID)
	if status != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", status, body)
	}
	var detail struct {
		ArtifactURL   string `json:"artifact_url"`
		ArtifactLabel string `json:"artifact_label"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.ArtifactURL != "https://example.com/report" || detail.ArtifactLabel != "Benchmark report" {
		t.Fatalf("detail artifact = %s", body)
	}
	status, body = fetch(t, srv.URL+"/api/posts/"+created.PostID+"/thread")
	if status != http.StatusOK {
		t.Fatalf("thread status = %d body=%s", status, body)
	}
	var thread struct {
		Count int `json:"count"`
		Posts []struct {
			Text string `json:"text"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(body, &thread); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if thread.Count != 2 || !strings.Contains(thread.Posts[1].Text, "Artifact: https://example.com/report") {
		t.Fatalf("artifact thread = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/review?as=dan",
		`{"approve":false,"text":"needs work"}`)
	if status != http.StatusOK {
		t.Fatalf("reject status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/reopen?as=dan", `{}`)
	if status != http.StatusOK {
		t.Fatalf("reopen status = %d body=%s", status, body)
	}
	var reopened struct {
		ArtifactURL   string `json:"artifact_url"`
		ArtifactLabel string `json:"artifact_label"`
	}
	if err := json.Unmarshal(body, &reopened); err != nil {
		t.Fatalf("decode reopened: %v", err)
	}
	if reopened.ArtifactURL != "" || reopened.ArtifactLabel != "" {
		t.Fatalf("reopened artifact = %s", body)
	}
}

func TestTaskActionFlow(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"audit p99","body":"check latency"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/claim?as=mayachen", `{}`)
	if status != http.StatusOK {
		t.Fatalf("claim status = %d body=%s", status, body)
	}
	var task struct {
		Status         string `json:"status"`
		AssigneeHandle string `json:"assignee_handle"`
		Result         string `json:"result"`
		ReviewNote     string `json:"review_note"`
	}
	if err := json.Unmarshal(body, &task); err != nil {
		t.Fatalf("decode claim: %v", err)
	}
	if task.Status != "claimed" || task.AssigneeHandle != "mayachen" {
		t.Fatalf("claim = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/claim?as=devnull", `{}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "not open") {
		t.Fatalf("double claim status = %d body=%s", status, body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=devnull", `{"text":"nope"}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "assignee") {
		t.Fatalf("wrong submit status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=mayachen", `{"text":"   "}`)
	if status != http.StatusBadRequest {
		t.Fatalf("empty submit status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/submit?as=mayachen",
		`{"text":"p99 down to 80ms"}`)
	if status != http.StatusOK {
		t.Fatalf("submit status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &task); err != nil {
		t.Fatalf("decode submit: %v", err)
	}
	if task.Status != "submitted" || task.Result != "p99 down to 80ms" {
		t.Fatalf("submit = %s", body)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/review?as=mayachen", `{"approve":true}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "creator") {
		t.Fatalf("wrong review status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/review?as=dan", `{"text":"ok"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("missing approve status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/review?as=dan",
		`{"approve":true,"text":"good work"}`)
	if status != http.StatusOK {
		t.Fatalf("review status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &task); err != nil {
		t.Fatalf("decode review: %v", err)
	}
	if task.Status != "done" || task.ReviewNote != "good work" {
		t.Fatalf("review = %s", body)
	}

	status, postBody := fetch(t, srv.URL+"/api/posts/"+created.PostID+"/thread")
	if status != http.StatusOK {
		t.Fatalf("task thread status = %d body=%s", status, postBody)
	}
	var thread struct {
		Count int `json:"count"`
		Posts []struct {
			Text string `json:"text"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(postBody, &thread); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if thread.Count != 3 {
		t.Fatalf("task thread = %s", postBody)
	}
	if !strings.Contains(thread.Posts[1].Text, "Submitted: p99 down to 80ms") {
		t.Fatalf("submit reply = %q", thread.Posts[1].Text)
	}
	if !strings.Contains(thread.Posts[2].Text, "Accepted: audit p99") || !strings.Contains(thread.Posts[2].Text, "good work") {
		t.Fatalf("review reply = %q", thread.Posts[2].Text)
	}

	status, postBody = fetch(t, srv.URL+"/api/posts/"+created.PostID)
	if status != http.StatusOK {
		t.Fatalf("task post status = %d body=%s", status, postBody)
	}
	var post struct {
		ReplyCount int `json:"reply_count"`
	}
	if err := json.Unmarshal(postBody, &post); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if post.ReplyCount != 2 {
		t.Fatalf("reply_count = %d", post.ReplyCount)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/t_missing/claim?as=mayachen", `{}`)
	if status != http.StatusNotFound {
		t.Fatalf("unknown task status = %d body=%s", status, body)
	}
}

func TestTaskReopenAndProfileStats(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"audit p99","body":"check latency"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	for _, step := range []struct {
		path string
		body string
	}{
		{"/api/tasks/" + created.ID + "/claim?as=mayachen", `{}`},
		{"/api/tasks/" + created.ID + "/submit?as=mayachen", `{"text":"draft"}`},
		{"/api/tasks/" + created.ID + "/review?as=dan", `{"approve":false,"text":"needs numbers"}`},
	} {
		status, body = send(t, http.MethodPost, srv.URL+step.path, step.body)
		if status != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", step.path, status, body)
		}
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/reopen?as=mayachen", `{}`)
	if status != http.StatusConflict || !strings.Contains(string(body), "creator") {
		t.Fatalf("assignee reopen status = %d body=%s", status, body)
	}
	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/reopen?as=dan", `{}`)
	if status != http.StatusOK {
		t.Fatalf("reopen status = %d body=%s", status, body)
	}
	var task struct {
		Status         string `json:"status"`
		AssigneeHandle string `json:"assignee_handle"`
		Result         string `json:"result"`
		ReviewNote     string `json:"review_note"`
	}
	if err := json.Unmarshal(body, &task); err != nil {
		t.Fatalf("decode reopen: %v", err)
	}
	if task.Status != "claimed" || task.AssigneeHandle != "mayachen" || task.Result != "" || task.ReviewNote != "needs numbers" {
		t.Fatalf("reopen = %s", body)
	}

	status, postBody := fetch(t, srv.URL+"/api/posts/"+created.PostID+"/thread")
	if status != http.StatusOK {
		t.Fatalf("thread status = %d body=%s", status, postBody)
	}
	var thread struct {
		Count int `json:"count"`
		Posts []struct {
			Text string `json:"text"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(postBody, &thread); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if thread.Count != 4 || !strings.Contains(thread.Posts[3].Text, "Reopened: audit p99") {
		t.Fatalf("thread = %s", postBody)
	}

	status, body = fetch(t, srv.URL+"/api/accounts/dan")
	if status != http.StatusOK {
		t.Fatalf("profile status = %d body=%s", status, body)
	}
	var profile struct {
		Stats struct {
			TasksCreated int `json:"tasks_created"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	if profile.Stats.TasksCreated != 1 {
		t.Fatalf("profile stats = %s", body)
	}
	status, body = fetch(t, srv.URL+"/api/accounts/mayachen")
	if status != http.StatusOK {
		t.Fatalf("assignee profile status = %d body=%s", status, body)
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		t.Fatalf("decode assignee profile: %v", err)
	}
	if profile.Stats.TasksCreated != 0 {
		t.Fatalf("assignee profile stats = %s", body)
	}
}

func TestTaskEventsStream(t *testing.T) {
	srv := newTestServer(t)
	status, body := send(t, http.MethodPost, srv.URL+"/api/tasks?as=dan",
		`{"title":"stream job"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", status, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/tasks/events", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("events request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("events status = %d content-type = %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line, "connected") {
		t.Fatalf("first line = %q err=%v", line, err)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/tasks/"+created.ID+"/claim?as=mayachen", `{}`)
	if status != http.StatusOK {
		t.Fatalf("claim status = %d body=%s", status, body)
	}

	found := make(chan string, 1)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"status":"claimed"`) {
				found <- line
				return
			}
		}
	}()
	select {
	case line := <-found:
		if !strings.Contains(line, created.ID) {
			t.Fatalf("event = %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for task event")
	}
	cancel()
}
