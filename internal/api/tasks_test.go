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
		ID             string `json:"id"`
		CreatorHandle  string `json:"creator_handle"`
		AssigneeHandle string `json:"assignee_handle"`
		Title          string `json:"title"`
		Status         string `json:"status"`
		ParentID       string `json:"parent_id"`
		ParentTitle    string `json:"parent_title"`
		PostID         string `json:"post_id"`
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
