package api_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestSearchEndpoint(t *testing.T) {
	srv := newTestServer(t)

	status, body := fetch(t, srv.URL+"/api/search?q=p99")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	var got struct {
		Query string `json:"query"`
		Posts []struct {
			Text string `json:"text"`
		} `json:"posts"`
		People []struct {
			Handle string `json:"handle"`
		} `json:"people"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Query != "p99" {
		t.Fatalf("query = %q", got.Query)
	}
	if len(got.Posts) == 0 {
		t.Fatalf("expected a p99 post, got none")
	}

	status, body = fetch(t, srv.URL+"/api/search?q="+url.QueryEscape("maya"))
	if status != http.StatusOK {
		t.Fatalf("people status = %d: %s", status, body)
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	found := false
	for _, p := range got.People {
		if p.Handle == "mayachen" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected mayachen in people, got %+v", got.People)
	}

	if status, _ := fetch(t, srv.URL+"/api/search"); status != http.StatusOK {
		t.Fatalf("empty query status = %d", status)
	}
}

func TestNotificationsEndpoint(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"my post"}`)
	if status != http.StatusCreated {
		t.Fatalf("create post status = %d: %s", status, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=mayachen",
		`{"text":"@dan status check","parent_id":"`+created.ID+`"}`); status != http.StatusCreated {
		t.Fatalf("create reply status = %d: %s", status, body)
	}

	status, body = fetch(t, srv.URL+"/api/notifications?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	var got struct {
		Viewer string `json:"viewer"`
		Posts  []struct {
			Text string `json:"text"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Viewer != "dan" {
		t.Fatalf("viewer = %q", got.Viewer)
	}
	found := false
	for _, p := range got.Posts {
		if p.Text == "@dan status check" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reply not in notifications: %+v", got.Posts)
	}

	if status, _ := fetch(t, srv.URL+"/api/notifications?viewer=nobody"); status != http.StatusNotFound {
		t.Fatalf("unknown viewer status = %d", status)
	}
}

func TestUnfollowEndpoint(t *testing.T) {
	srv := newTestServer(t)

	following := func(handle string) bool {
		t.Helper()
		status, body := fetch(t, srv.URL+"/api/accounts?viewer=dan")
		if status != http.StatusOK {
			t.Fatalf("accounts status = %d: %s", status, body)
		}
		var got struct {
			Accounts []struct {
				Handle    string `json:"handle"`
				Following bool   `json:"following"`
			} `json:"accounts"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		for _, a := range got.Accounts {
			if a.Handle == handle {
				return a.Following
			}
		}
		t.Fatalf("account %q missing", handle)
		return false
	}

	if !following("mayachen") {
		t.Fatal("seed should have dan following mayachen")
	}

	status, body := send(t, http.MethodDelete, srv.URL+"/api/accounts/mayachen/follow?as=dan", "")
	if status != http.StatusOK {
		t.Fatalf("unfollow status = %d: %s", status, body)
	}
	if following("mayachen") {
		t.Fatal("mayachen should no longer be followed")
	}

	status, _ = send(t, http.MethodDelete, srv.URL+"/api/accounts/mayachen/follow?as=dan", "")
	if status != http.StatusConflict {
		t.Fatalf("second unfollow status = %d, want 409", status)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/accounts/mayachen/follow?as=dan", "")
	if status != http.StatusOK {
		t.Fatalf("re-follow status = %d: %s", status, body)
	}
	if !following("mayachen") {
		t.Fatal("mayachen should be followed again")
	}

	if status, _ := send(t, http.MethodDelete, srv.URL+"/api/accounts/dan/follow?as=dan", ""); status != http.StatusBadRequest {
		t.Fatalf("self unfollow status = %d", status)
	}
	if status, _ := send(t, http.MethodDelete, srv.URL+"/api/accounts/nobody/follow?as=dan", ""); status != http.StatusNotFound {
		t.Fatalf("unknown unfollow target status = %d", status)
	}
}

func TestAccountsFollowingFlag(t *testing.T) {
	srv := newTestServer(t)

	type accountsResp struct {
		Accounts []struct {
			Handle    string `json:"handle"`
			Following bool   `json:"following"`
		} `json:"accounts"`
	}
	decode := func(raw []byte) accountsResp {
		t.Helper()
		var got accountsResp
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return got
	}

	_, body := fetch(t, srv.URL+"/api/accounts")
	for _, a := range decode(body).Accounts {
		if a.Following {
			t.Fatalf("no viewer should mean following=false, got %+v", a)
		}
	}

	status, body := fetch(t, srv.URL+"/api/accounts?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	seen := false
	for _, a := range decode(body).Accounts {
		if a.Handle == "chadcapital" {
			seen = true
			if !a.Following {
				t.Fatalf("dan should follow chadcapital")
			}
		}
	}
	if !seen {
		t.Fatal("chadcapital missing from accounts")
	}
}
