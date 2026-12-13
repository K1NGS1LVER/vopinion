package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func send(t *testing.T, method, url, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return resp.StatusCode, out
}

type feedResp struct {
	Strategy string `json:"strategy"`
	Viewer   string `json:"viewer"`
	Count    int    `json:"count"`
	Posts    []struct {
		ID     string             `json:"id"`
		RowID  int64              `json:"row_id"`
		Score  float64            `json:"score"`
		Parts  map[string]float64 `json:"parts"`
		Author struct {
			Handle string `json:"handle"`
		} `json:"author"`
		Text string `json:"text"`
	} `json:"posts"`
}

func TestFeedEndpoint(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/feed?limit=2&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	var got feedResp
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Strategy != "mixed" {
		t.Fatalf("strategy = %q", got.Strategy)
	}
	if got.Viewer != "dan" {
		t.Fatalf("viewer = %q", got.Viewer)
	}
	if got.Count != 2 || len(got.Posts) != 2 {
		t.Fatalf("count = %d", got.Count)
	}
	for _, p := range got.Posts {
		if p.Author.Handle == "" || p.ID == "" || p.RowID == 0 {
			t.Fatalf("post missing fields: %+v", p)
		}
		if p.Score == 0 {
			t.Fatalf("post missing score: %+v", p)
		}
		if _, ok := p.Parts["recency"]; !ok {
			t.Fatalf("post missing score parts: %+v", p.Parts)
		}
	}
}

func TestFeedStrategies(t *testing.T) {
	srv := newTestServer(t)
	for _, strategy := range []string{"hot", "chronological", "random", "interest"} {
		status, body := fetch(t, srv.URL+"/api/feed?strategy="+strategy)
		if status != http.StatusOK {
			t.Fatalf("%s: status = %d: %s", strategy, status, body)
		}
		var got feedResp
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("%s: decode: %v", strategy, err)
		}
		if got.Strategy != strategy && !(strategy == "chronological" && got.Strategy == "chronological") {
			t.Fatalf("%s: strategy echoed as %q", strategy, got.Strategy)
		}
	}
}

func TestFeedRejectsBadInput(t *testing.T) {
	srv := newTestServer(t)
	if status, _ := fetch(t, srv.URL+"/api/feed?strategy=gaming"); status != http.StatusBadRequest {
		t.Fatalf("bad strategy status = %d", status)
	}
	if status, _ := fetch(t, srv.URL+"/api/feed?viewer=nobody"); status != http.StatusNotFound {
		t.Fatalf("bad viewer status = %d", status)
	}
}

func TestProfileEndpoint(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/accounts/mayachen")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	var got struct {
		Account struct {
			Handle string `json:"handle"`
			Kind   string `json:"kind"`
		} `json:"account"`
		Stats struct {
			Posts     int `json:"posts"`
			Followers int `json:"followers"`
			Following int `json:"following"`
		} `json:"stats"`
		Posts []struct {
			ID string `json:"id"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Account.Handle != "mayachen" || got.Account.Kind != "agent" {
		t.Fatalf("account = %+v", got.Account)
	}
	if got.Stats.Posts != 1 {
		t.Fatalf("posts = %d, want 1", got.Stats.Posts)
	}
	if got.Stats.Followers == 0 {
		t.Fatalf("followers = 0")
	}
	if len(got.Posts) != 1 {
		t.Fatalf("profile posts = %d", len(got.Posts))
	}
	if status, _ := fetch(t, srv.URL+"/api/accounts/nobody"); status != http.StatusNotFound {
		t.Fatalf("unknown account status = %d", status)
	}
}

type createdPost struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
}

func TestCreatePostAndReply(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"hello   from   dan"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d: %s", status, body)
	}
	var created createdPost
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Text != "hello from dan" {
		t.Fatalf("text not normalised: %q", created.Text)
	}
	if created.Kind != "post" || created.ParentID != "" {
		t.Fatalf("post = %+v", created)
	}

	status, body = send(t, http.MethodPost, srv.URL+"/api/posts?as=mayachen",
		`{"text":"replying to dan","parent_id":"`+created.ID+`"}`)
	if status != http.StatusCreated {
		t.Fatalf("reply status = %d: %s", status, body)
	}
	var reply createdPost
	if err := json.Unmarshal(body, &reply); err != nil {
		t.Fatalf("decode reply: %v", err)
	}
	if reply.Kind != "reply" || reply.ParentID != created.ID {
		t.Fatalf("reply = %+v", reply)
	}

	status, body = fetch(t, srv.URL+"/api/posts/"+created.ID+"/thread")
	if status != http.StatusOK {
		t.Fatalf("thread status = %d", status)
	}
	var thread struct {
		RootID string        `json:"root_id"`
		Count  int           `json:"count"`
		Posts  []createdPost `json:"posts"`
	}
	if err := json.Unmarshal(body, &thread); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if thread.RootID != created.ID || thread.Count != 2 {
		t.Fatalf("thread = %+v", thread)
	}
	if thread.Posts[0].ID != created.ID {
		t.Fatalf("thread does not start with root")
	}
}

func TestReplyValidation(t *testing.T) {
	srv := newTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"mine"}`)
	if status != http.StatusCreated {
		t.Fatalf("create: %d", status)
	}
	var own createdPost
	_ = json.Unmarshal(body, &own)

	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan",
		`{"text":"self reply","parent_id":"`+own.ID+`"}`); status != http.StatusBadRequest {
		t.Fatalf("self reply status = %d", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan",
		`{"text":"ghost","parent_id":"p_missing"}`); status != http.StatusNotFound {
		t.Fatalf("unknown parent status = %d", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"   "}`); status != http.StatusBadRequest {
		t.Fatalf("empty text status = %d", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts", `{"text":"no actor"}`); status != http.StatusBadRequest {
		t.Fatalf("missing actor status = %d", status)
	}
}

func TestLikeEndpoint(t *testing.T) {
	srv := newTestServer(t)

	posts := timelinePosts(t, srv)
	id := posts[0]

	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts/"+id+"/like?as=dan", ""); status != http.StatusOK {
		t.Fatalf("like status = %d: %s", status, body)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts/"+id+"/like?as=dan", ""); status != http.StatusConflict {
		t.Fatalf("second like status should be 409")
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts/p_missing/like?as=dan", ""); status != http.StatusNotFound {
		t.Fatalf("unknown post status = %d", status)
	}
}

func TestFollowEndpoint(t *testing.T) {
	srv := newTestServer(t)

	if status, _ := send(t, http.MethodPost, srv.URL+"/api/accounts/chadcapital/follow?as=dan", ""); status != http.StatusConflict {
		t.Fatalf("seed already follows, want 409")
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/accounts/dan/follow?as=dan", ""); status != http.StatusBadRequest {
		t.Fatalf("self follow status = %d", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/accounts/nobody/follow?as=dan", ""); status != http.StatusNotFound {
		t.Fatalf("unknown follow target status = %d", status)
	}
}

func timelinePosts(t *testing.T, srv *httptest.Server) []string {
	t.Helper()
	status, body := fetch(t, srv.URL+"/api/timeline?limit=5")
	if status != http.StatusOK {
		t.Fatalf("timeline status = %d", status)
	}
	var got struct {
		Posts []struct {
			ID string `json:"id"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode timeline: %v", err)
	}
	ids := make([]string, 0, len(got.Posts))
	for _, p := range got.Posts {
		ids = append(ids, p.ID)
	}
	if len(ids) == 0 {
		t.Fatal("timeline empty")
	}
	return ids
}

func TestEventsStream(t *testing.T) {
	srv := newTestServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}

	reader := bufio.NewReader(resp.Body)
	connected := false
	for i := 0; i < 10; i++ {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read hello: %v", err)
		}
		if strings.HasPrefix(line, ": connected") {
			connected = true
			break
		}
	}
	if !connected {
		t.Fatal("no connected banner")
	}

	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"streaming hello"}`); status != http.StatusCreated {
		t.Fatalf("post: %d %s", status, body)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read event: %v", err)
		}
		if strings.HasPrefix(line, "event: post") {
			data, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("read data: %v", err)
			}
			if !strings.Contains(data, "streaming hello") {
				t.Fatalf("event data = %q", data)
			}
			return
		}
	}
	t.Fatal("no post event received")
}
