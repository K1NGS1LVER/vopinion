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
