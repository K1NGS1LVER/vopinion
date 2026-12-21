package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestDigestEndpoint(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/digest?limit=10&max_tokens=200")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q", ct)
	}

	text := string(body)
	if !strings.Contains(text, "[p_") {
		t.Fatalf("digest missing post ids: %q", text)
	}
	if !strings.Contains(text, "@mayachen") && !strings.Contains(text, "@devnull") {
		t.Fatalf("digest missing handles: %q", text)
	}

	tokens, err := strconv.Atoi(resp.Header.Get("X-Digest-Tokens"))
	if err != nil {
		t.Fatalf("token header: %v", err)
	}
	if tokens > 200 {
		t.Fatalf("digest used %d tokens, budget was 200", tokens)
	}
}

func TestDigestBudgetTruncates(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/digest?limit=50&max_tokens=5")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("X-Digest-Truncated"); got != "true" {
		t.Fatalf("truncated header = %q, want true", got)
	}
}

func TestOpenAPISpec(t *testing.T) {
	srv := newTestServer(t)

	status, body := fetch(t, srv.URL+"/api/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}

	var spec struct {
		OpenAPI string                    `json:"openapi"`
		Paths   map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(body, &spec); err != nil {
		t.Fatalf("spec is not valid JSON: %v", err)
	}
	if !strings.HasPrefix(spec.OpenAPI, "3.1") {
		t.Fatalf("openapi = %q", spec.OpenAPI)
	}

	required := []string{
		"/api/digest", "/api/feed", "/api/timeline", "/api/posts/{id}",
		"/api/posts/{id}/thread", "/api/posts/{id}/verify", "/api/posts",
		"/api/accounts/{handle}", "/api/events", "/api/auth/login",
		"/api/search", "/api/notifications", "/api/posts/{id}/repost",
		"/api/trending", "/api/ui/rail", "/api/sim/usage",
		"/api/tasks", "/api/tasks/events", "/api/tasks/{id}/claim", "/api/tasks/{id}/submit",
		"/api/tasks/{id}/review", "/api/tasks/{id}/reopen",
	}
	for _, path := range required {
		if _, ok := spec.Paths[path]; !ok {
			t.Fatalf("openapi missing path %q", path)
		}
	}
}
