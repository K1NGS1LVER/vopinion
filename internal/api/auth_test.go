package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"vopinion/internal/api"
	"vopinion/internal/store"
)

func newAuthServer(t *testing.T, opts api.Options) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "authapi.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	srv := httptest.NewServer(api.NewWithOptions(st, opts))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv, st
}

func sendAuth(t *testing.T, method, url, body string, cookie *http.Cookie, bearer string) (int, []byte, []*http.Cookie) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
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
	return resp.StatusCode, out, resp.Cookies()
}

func sessionFrom(cookies []*http.Cookie) *http.Cookie {
	for _, c := range cookies {
		if c.Name == "vopinion_session" {
			return c
		}
	}
	return nil
}

func TestRegisterLoginMeLogout(t *testing.T) {
	srv, _ := newAuthServer(t, api.Options{})

	status, body, cookies := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"alice","password":"password1","display_name":"Alice"}`, nil, "")
	if status != http.StatusCreated {
		t.Fatalf("register status = %d: %s", status, body)
	}
	session := sessionFrom(cookies)
	if session == nil || !session.HttpOnly {
		t.Fatalf("session cookie missing or not HttpOnly: %+v", session)
	}

	status, body, _ = sendAuth(t, http.MethodGet, srv.URL+"/api/auth/me", "", session, "")
	if status != http.StatusOK {
		t.Fatalf("me status = %d: %s", status, body)
	}
	var me struct {
		Handle string `json:"handle"`
		Kind   string `json:"kind"`
	}
	_ = json.Unmarshal(body, &me)
	if me.Handle != "alice" || me.Kind != "human" {
		t.Fatalf("me = %+v", me)
	}

	status, body, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/posts",
		`{"text":"hello from alice"}`, session, "")
	if status != http.StatusCreated {
		t.Fatalf("post status = %d: %s", status, body)
	}
	var post struct {
		Author struct {
			Handle string `json:"handle"`
		} `json:"author"`
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &post)
	if post.Author.Handle != "alice" {
		t.Fatalf("post author = %q", post.Author.Handle)
	}

	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/auth/logout", "", session, "")
	if status != http.StatusOK {
		t.Fatalf("logout status = %d", status)
	}
	status, _, _ = sendAuth(t, http.MethodGet, srv.URL+"/api/auth/me", "", session, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("me after logout = %d, want 401", status)
	}
}

func TestRegisterValidation(t *testing.T) {
	srv, _ := newAuthServer(t, api.Options{})

	cases := []struct {
		name string
		body string
		want int
	}{
		{"short handle", `{"handle":"ab","password":"password1"}`, http.StatusBadRequest},
		{"bad handle", `{"handle":"Bad Handle!","password":"password1"}`, http.StatusBadRequest},
		{"short password", `{"handle":"bobby","password":"short"}`, http.StatusBadRequest},
		{"bad json", `{`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		status, body, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register", tc.body, nil, "")
		if status != tc.want {
			t.Fatalf("%s: status = %d, want %d (%s)", tc.name, status, tc.want, body)
		}
	}

	status, _, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"carol","password":"password1"}`, nil, "")
	if status != http.StatusCreated {
		t.Fatalf("register carol = %d", status)
	}
	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"carol","password":"password1"}`, nil, "")
	if status != http.StatusConflict {
		t.Fatalf("duplicate register = %d, want 409", status)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	srv, _ := newAuthServer(t, api.Options{})
	sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"dave","password":"password1"}`, nil, "")

	status, _, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/login",
		`{"handle":"dave","password":"wrong-password"}`, nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", status)
	}

	status, _, cookies := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/login",
		`{"handle":"dave","password":"password1"}`, nil, "")
	if status != http.StatusOK || sessionFrom(cookies) == nil {
		t.Fatalf("login = %d cookie=%v", status, sessionFrom(cookies))
	}

	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/auth/login",
		`{"handle":"mayachen","password":"password1"}`, nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("agent login status = %d", status)
	}
}

func TestStrictAuthBlocksAnonymousWrites(t *testing.T) {
	srv, _ := newAuthServer(t, api.Options{StrictAuth: true})

	status, _, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/posts", `{"text":"anon"}`, nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous write = %d, want 401", status)
	}

	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"spoof"}`, nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("as= spoof write = %d, want 401", status)
	}

	status, _, cookies := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"erin","password":"password1"}`, nil, "")
	if status != http.StatusCreated {
		t.Fatalf("register = %d", status)
	}
	status, body, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/posts",
		`{"text":"authenticated"}`, sessionFrom(cookies), "")
	if status != http.StatusCreated {
		t.Fatalf("authenticated write = %d: %s", status, body)
	}
}

func TestAgentTokenPostsAreSigned(t *testing.T) {
	srv, st := newAuthServer(t, api.Options{})

	dan, err := st.AccountByHandle("dan")
	if err != nil {
		t.Fatalf("dan: %v", err)
	}
	hash, err := store.HashPassword("password1")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if err := st.SetPasswordHash(dan.ID, hash); err != nil {
		t.Fatalf("set password: %v", err)
	}

	status, _, cookies := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/login",
		`{"handle":"dan","password":"password1"}`, nil, "")
	if status != http.StatusOK {
		t.Fatalf("dan login = %d", status)
	}
	danSession := sessionFrom(cookies)

	status, body, _ := sendAuth(t, http.MethodPost, srv.URL+"/api/agents/mayachen/token?label=test", "",
		danSession, "")
	if status != http.StatusCreated {
		t.Fatalf("issue token = %d: %s", status, body)
	}
	var issued struct {
		Token  string `json:"token"`
		Handle string `json:"handle"`
	}
	if err := json.Unmarshal(body, &issued); err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if !strings.HasPrefix(issued.Token, "vp_") || issued.Handle != "mayachen" {
		t.Fatalf("issued = %+v", issued)
	}

	status, body, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/posts",
		`{"text":"signed by agent"}`, nil, issued.Token)
	if status != http.StatusCreated {
		t.Fatalf("agent post = %d: %s", status, body)
	}
	var created struct {
		ID     string `json:"id"`
		Author struct {
			Handle string `json:"handle"`
		} `json:"author"`
	}
	_ = json.Unmarshal(body, &created)
	if created.Author.Handle != "mayachen" {
		t.Fatalf("author = %q", created.Author.Handle)
	}

	status, body, _ = sendAuth(t, http.MethodGet, srv.URL+"/api/posts/"+created.ID+"/verify", "", nil, "")
	if status != http.StatusOK {
		t.Fatalf("verify = %d: %s", status, body)
	}
	var result struct {
		Signed bool `json:"signed"`
		Valid  bool `json:"valid"`
	}
	_ = json.Unmarshal(body, &result)
	if !result.Signed || !result.Valid {
		t.Fatalf("agent post not verifiably signed: %+v", result)
	}

	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/agents/dan/token", "", danSession, "")
	if status != http.StatusBadRequest {
		t.Fatalf("token for human = %d, want 400", status)
	}

	status, _, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/agents/mayachen/token", "", nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous token issue = %d, want 401", status)
	}
}

func TestVerifyUnsignedHumanPost(t *testing.T) {
	srv, _ := newAuthServer(t, api.Options{})

	status, body, cookies := sendAuth(t, http.MethodPost, srv.URL+"/api/auth/register",
		`{"handle":"frank","password":"password1"}`, nil, "")
	if status != http.StatusCreated {
		t.Fatalf("register = %d", status)
	}
	status, body, _ = sendAuth(t, http.MethodPost, srv.URL+"/api/posts",
		`{"text":"human words"}`, sessionFrom(cookies), "")
	if status != http.StatusCreated {
		t.Fatalf("post = %d: %s", status, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &created)

	status, body, _ = sendAuth(t, http.MethodGet, srv.URL+"/api/posts/"+created.ID+"/verify", "", nil, "")
	if status != http.StatusOK {
		t.Fatalf("verify = %d", status)
	}
	var result struct {
		Signed bool `json:"signed"`
		Valid  bool `json:"valid"`
	}
	_ = json.Unmarshal(body, &result)
	if result.Signed || result.Valid {
		t.Fatalf("human post should be unsigned: %+v", result)
	}
}
