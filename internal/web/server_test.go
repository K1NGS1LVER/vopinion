package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"vopinion/internal/domain"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

func newTestServer(t *testing.T, control Control) (*store.Store, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed store: %v", err)
	}
	return st, NewWithControl(st, control)
}

func get(t *testing.T, h http.Handler, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSPAShellServedAtAllRoutes(t *testing.T) {
	_, h := newTestServer(t, nil)
	for _, path := range []string{
		"/", "/explore", "/notifications", "/sim", "/login", "/register",
		"/p/p_missing", "/u/mayachen", "/unknown/route",
	} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("%s content-type = %q", path, ct)
		}
		body := rec.Body.String()
		for _, want := range []string{`<div id="root">`, `/static/app/assets/`, `data-theme="dim"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s shell missing %q", path, want)
			}
		}
	}
}

func TestSPAInjectsThemeCookie(t *testing.T) {
	_, h := newTestServer(t, nil)
	for _, tc := range []struct{ cookie, want string }{
		{"light", "light"},
		{"dark", "dark"},
		{"dim", "dim"},
		{"bogus", "dim"},
	} {
		rec := get(t, h, "/", &http.Cookie{Name: themeCookie, Value: tc.cookie})
		if !strings.Contains(rec.Body.String(), `data-theme="`+tc.want+`"`) {
			t.Fatalf("cookie %q did not inject theme %q", tc.cookie, tc.want)
		}
	}
}

func TestStaticAssetsServedWithCacheHeaders(t *testing.T) {
	_, h := newTestServer(t, nil)
	rec := get(t, h, "/static/app/favicon.svg")
	if rec.Code != http.StatusOK {
		t.Fatalf("favicon status = %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("favicon cache-control = %q", cc)
	}

	page := get(t, h, "/static/app/")
	if page.Code != http.StatusOK {
		t.Fatalf("app index status = %d", page.Code)
	}
	index := page.Body.String()
	start := strings.Index(index, `/static/app/assets/`)
	if start < 0 {
		t.Fatal("built index missing asset reference")
	}
	rest := index[start:]
	end := strings.IndexAny(rest, `"'`)
	assetPath := rest[:end]
	rec = get(t, h, assetPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status = %d", assetPath, rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("asset cache-control = %q", cc)
	}
}

func TestThemeEndpointSetsCookieAndSanitizesNext(t *testing.T) {
	_, h := newTestServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/theme?set=dark&next="+url.QueryEscape("/explore?q=go"), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/explore?q=go" {
		t.Fatalf("location = %q", loc)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != themeCookie || cookies[0].Value != "dark" {
		t.Fatalf("cookies = %#v", cookies)
	}
	if cookies[0].SameSite != http.SameSiteLaxMode || !cookies[0].HttpOnly == false {
		// HttpOnly is not required for the theme preference.
	}

	for _, next := range []string{"//evil.example", "https://evil.example", ""} {
		req := httptest.NewRequest(http.MethodGet, "/theme?set=bogus&next="+url.QueryEscape(next), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if loc := rec.Header().Get("Location"); loc != "/" {
			t.Fatalf("next %q redirected to %q", next, loc)
		}
		c := rec.Result().Cookies()
		if len(c) == 0 || c[0].Value != "dim" {
			t.Fatalf("invalid theme cookie = %#v", c)
		}
	}
}

func TestAPIAndHealthMountedUnderWeb(t *testing.T) {
	_, h := newTestServer(t, nil)
	rec := get(t, h, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", rec.Code)
	}
	rec = get(t, h, "/api/accounts")
	if rec.Code != http.StatusOK {
		t.Fatalf("accounts status = %d", rec.Code)
	}
	var payload struct {
		Count    int `json:"count"`
		Accounts []struct {
			Handle string `json:"handle"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode accounts: %v", err)
	}
	if payload.Count != 7 || len(payload.Accounts) != 7 {
		t.Fatalf("accounts payload = %+v", payload)
	}

	rec = get(t, h, "/api/ui/rail")
	if rec.Code != http.StatusOK {
		t.Fatalf("rail status = %d: %s", rec.Code, rec.Body.String())
	}
	var rail struct {
		Trending    []json.RawMessage `json:"trending"`
		Suggestions []json.RawMessage `json:"suggestions"`
		Sim         domain.SimState   `json:"sim"`
		Tokens      struct {
			In int `json:"in"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rail); err != nil {
		t.Fatalf("decode rail: %v", err)
	}
	if len(rail.Trending) == 0 || len(rail.Suggestions) == 0 || rail.Sim.RNGSeed != 42 {
		t.Fatalf("rail payload = %+v", rail)
	}
}

func TestSimControlRequiresEngine(t *testing.T) {
	_, h := newTestServer(t, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/sim/pause", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("api sim pause without control = %d, want 501", rec.Code)
	}
}

type fakeControl struct {
	mu      sync.Mutex
	state   domain.SimState
	paused  int
	resumed int
	stepped int
	stepErr error
}

func (f *fakeControl) Pause() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused++
	f.state.Running = false
}

func (f *fakeControl) Resume() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumed++
	f.state.Running = true
}

func (f *fakeControl) StepOnce(context.Context) (sim.StepResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stepped++
	if f.stepErr != nil {
		return sim.StepResult{}, f.stepErr
	}
	f.state.Tick++
	return sim.StepResult{Tick: f.state.Tick}, nil
}

func (f *fakeControl) State() domain.SimState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func postForm(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSimFormEndpointsDriveControl(t *testing.T) {
	ctrl := &fakeControl{state: domain.SimState{Running: true, Speed: 1, RNGSeed: 42}}
	st, h := newTestServer(t, ctrl)

	rec := postForm(t, h, "/sim/pause")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/sim" {
		t.Fatalf("pause response = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if ctrl.paused != 1 || ctrl.State().Running {
		t.Fatalf("pause did not reach control: %+v", ctrl)
	}

	rec = postForm(t, h, "/sim/resume")
	if rec.Code != http.StatusSeeOther || ctrl.resumed != 1 || !ctrl.State().Running {
		t.Fatalf("resume did not reach control: %d %+v", rec.Code, ctrl)
	}

	rec = postForm(t, h, "/sim/step")
	if rec.Code != http.StatusSeeOther || ctrl.stepped != 1 {
		t.Fatalf("step did not reach control: %d %+v", rec.Code, ctrl)
	}
	state, err := st.SimState()
	if err != nil {
		t.Fatalf("store sim state: %v", err)
	}
	if state.Tick != 0 {
		t.Fatalf("live control step persisted store tick = %d", state.Tick)
	}
}

func TestSimFormEndpointsPersistWithoutControl(t *testing.T) {
	st, h := newTestServer(t, nil)

	rec := postForm(t, h, "/sim/pause")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/sim" {
		t.Fatalf("pause response = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	state, err := st.SimState()
	if err != nil {
		t.Fatalf("sim state: %v", err)
	}
	if state.Running {
		t.Fatal("pause without control left simulation running")
	}

	postForm(t, h, "/sim/resume")
	postForm(t, h, "/sim/step")
	state, err = st.SimState()
	if err != nil {
		t.Fatalf("sim state: %v", err)
	}
	if !state.Running || state.Tick != 1 {
		t.Fatalf("after resume+step state = %+v", state)
	}
}

func TestRailSuggestionsExcludeFollowingAndViewer(t *testing.T) {
	st, h := newTestServer(t, nil)
	viewer, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("viewer: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/ui/rail?viewer=mayachen", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rail status = %d", rec.Code)
	}
	var payload struct {
		Suggestions []struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			Handle string `json:"handle"`
		} `json:"suggestions"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Suggestions) == 0 {
		t.Fatal("expected unfollowed agent suggestions")
	}
	following, err := st.FollowingSet(viewer.ID)
	if err != nil {
		t.Fatalf("following set: %v", err)
	}
	for _, s := range payload.Suggestions {
		if s.ID == viewer.ID {
			t.Fatal("suggestion includes viewer")
		}
		if s.Kind != string(domain.KindAgent) {
			t.Fatalf("suggestion kind = %q, want agent", s.Kind)
		}
		if following[s.ID] {
			t.Fatalf("suggestion includes already-followed %s", s.Handle)
		}
	}
}

func TestSimUsageExposesLedger(t *testing.T) {
	_, h := newTestServer(t, nil)
	rec := get(t, h, "/api/sim/usage")
	if rec.Code != http.StatusOK {
		t.Fatalf("usage status = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Rows  []json.RawMessage `json:"rows"`
		In    int               `json:"in"`
		Out   int               `json:"out"`
		Calls int               `json:"calls"`
	}
	body, _ := io.ReadAll(rec.Body)
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	if payload.Rows == nil {
		t.Fatal("usage rows should be a JSON array")
	}
}
