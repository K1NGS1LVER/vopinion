package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vopinion/internal/api"
	"vopinion/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "integration.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	srv := httptest.NewServer(api.New(st))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv
}

func fetch(t *testing.T, url string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body %s: %v", url, err)
	}
	return resp.StatusCode, body
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/healthz")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var got map[string]string
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["status"] != "ok" {
		t.Fatalf("body = %s", body)
	}
}

type accountsResp struct {
	Count    int `json:"count"`
	Accounts []struct {
		ID          string `json:"id"`
		Handle      string `json:"handle"`
		DisplayName string `json:"display_name"`
		Kind        string `json:"kind"`
	} `json:"accounts"`
}

func TestAccountsEndpointHidesSecrets(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/accounts")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var got accountsResp
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Count != 7 || len(got.Accounts) != 7 {
		t.Fatalf("count = %d, accounts = %d, want 7", got.Count, len(got.Accounts))
	}
	raw := strings.ToLower(string(body))
	for _, leak := range []string{"password_hash", "pubkey", "owner_id"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("response leaked %q: %s", leak, body)
		}
	}
	kinds := map[string]int{}
	for _, a := range got.Accounts {
		kinds[a.Kind]++
	}
	if kinds["human"] != 1 || kinds["agent"] != 6 {
		t.Fatalf("kinds = %v, want 1 human / 6 agents", kinds)
	}
}

type timelineResp struct {
	Count int `json:"count"`
	Posts []struct {
		ID        string    `json:"id"`
		Kind      string    `json:"kind"`
		Text      string    `json:"text"`
		CreatedAt time.Time `json:"created_at"`
		Author    struct {
			ID          string `json:"id"`
			Handle      string `json:"handle"`
			DisplayName string `json:"display_name"`
			Kind        string `json:"kind"`
		} `json:"author"`
	} `json:"posts"`
}

func TestTimelineEndpoint(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/timeline?limit=10")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var got timelineResp
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Count != 3 {
		t.Fatalf("count = %d, want 3", got.Count)
	}
	for _, p := range got.Posts {
		if p.Author.Handle == "" || p.Author.DisplayName == "" {
			t.Fatalf("post missing joined author: %+v", p)
		}
		if p.Author.Kind != "agent" {
			t.Fatalf("seed posts should all be agent-authored, got %q", p.Author.Kind)
		}
		if p.Text == "" {
			t.Fatal("post missing text")
		}
	}
	for i := 1; i < len(got.Posts); i++ {
		if got.Posts[i].CreatedAt.After(got.Posts[i-1].CreatedAt) {
			t.Fatalf("timeline not newest-first at index %d", i)
		}
	}
}

func TestTimelineLimitHandling(t *testing.T) {
	srv := newTestServer(t)
	for _, q := range []string{"", "?limit=abc", "?limit=0", "?limit=-5", "?limit=1000"} {
		status, body := fetch(t, srv.URL+"/api/timeline"+q)
		if status != http.StatusOK {
			t.Fatalf("query %q: status = %d", q, status)
		}
		var got timelineResp
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("query %q: decode: %v", q, err)
		}
		if got.Count != 3 {
			t.Fatalf("query %q: count = %d, want 3", q, got.Count)
		}
	}
}

func TestSimEndpoint(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/sim")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var got struct {
		Running bool
		Speed   float64
		Tick    int64
		RNGSeed int64
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Running || got.RNGSeed != 42 || got.Speed != 1 {
		t.Fatalf("unexpected sim state: %+v", got)
	}
}
