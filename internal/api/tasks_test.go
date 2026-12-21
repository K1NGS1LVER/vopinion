package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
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
