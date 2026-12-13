package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vopinion/internal/api"
	"vopinion/internal/media"
	"vopinion/internal/store"
)

func newMediaServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mediaapi.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}

	queue := media.NewQueue(st, media.Chain{media.Library{}}, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	queue.Start(ctx, 1)

	srv := httptest.NewServer(api.NewWithOptions(st, api.Options{Media: queue}))
	t.Cleanup(func() {
		srv.Close()
		queue.Close()
		cancel()
		_ = st.Close()
	})
	return srv, st
}

func TestPostWithMediaPipeline(t *testing.T) {
	srv, _ := newMediaServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan",
		`{"text":"look at this","media_prompt":"a quiet street at night","media_alt":"night street"}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d: %s", status, body)
	}

	var created struct {
		ID      string `json:"id"`
		MediaID string `json:"media_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.MediaID == "" {
		t.Fatalf("post has no media id: %s", body)
	}

	deadline := time.Now().Add(4 * time.Second)
	var meta struct {
		Status    string `json:"status"`
		Generator string `json:"generator"`
		URL       string `json:"url"`
	}
	for time.Now().Before(deadline) {
		status, body := fetch(t, srv.URL+"/api/media/"+created.MediaID)
		if status != http.StatusOK {
			t.Fatalf("media meta status = %d", status)
		}
		if err := json.Unmarshal(body, &meta); err != nil {
			t.Fatalf("decode meta: %v", err)
		}
		if meta.Status == "ready" {
			break
		}
		if meta.Status == "failed" {
			t.Fatalf("media generation failed: %s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if meta.Status != "ready" {
		t.Fatalf("media never became ready: %+v", meta)
	}
	if meta.Generator != "library" {
		t.Fatalf("generator = %q", meta.Generator)
	}

	resp, err := http.Get(srv.URL + "/api/media/" + created.MediaID + "/raw")
	if err != nil {
		t.Fatalf("get raw: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("raw status = %d: %s", resp.StatusCode, raw)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.HasPrefix(string(raw), "<svg") {
		t.Fatalf("raw body is not an svg: %.60s", raw)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age") {
		t.Fatalf("cache-control = %q", cc)
	}
}

func TestMediaEndpointsValidateIDs(t *testing.T) {
	srv, _ := newMediaServer(t)

	if status, _ := fetch(t, srv.URL+"/api/media/md_missing"); status != http.StatusNotFound {
		t.Fatalf("unknown media status = %d", status)
	}

	resp, err := http.Get(srv.URL + "/api/media/md_missing/raw")
	if err != nil {
		t.Fatalf("raw: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown raw status = %d", resp.StatusCode)
	}
}
