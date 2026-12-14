package web_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"vopinion/internal/domain"
)

func TestShellHasNavigationAndRail(t *testing.T) {
	srv, _ := newWebServer(t)
	status, body := get(t, srv.URL+"/")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}

	for _, want := range []string{
		"Home", "Explore", "Notifications", "Profile", "Sim",
		`href="/explore"`, `href="/notifications"`, `href="/sim"`,
		"What's happening", "Who to follow", "Simulation",
		`data-theme="dim"`, "mobile-bar",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("shell missing %q", want)
		}
	}
}

func TestPostRowAnatomy(t *testing.T) {
	srv, _ := newWebServer(t)
	_, body := get(t, srv.URL+"/")

	for _, want := range []string{
		"Maya Chen", "mayachen", "◆",
		`class="avatar`, `class="actions"`, "Like", "Repost", "Reply",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("post row missing %q", want)
		}
	}
}

func TestLikeAndRepostActions(t *testing.T) {
	srv, st := newWebServer(t)
	cookie := sessionCookie(t, st, "dan")

	posts, err := st.Timeline(5)
	if err != nil || len(posts) == 0 {
		t.Fatalf("timeline: %v", err)
	}
	target := posts[0].ID

	status, body := postForm(t, srv.URL+"/p/"+target+"/like", url.Values{}, cookie)
	if status != http.StatusOK {
		t.Fatalf("like status = %d: %s", status, body)
	}
	if !strings.Contains(body, `id="actions-`+target+`"`) {
		t.Fatalf("like did not return the action row: %s", body)
	}

	dan, _ := st.AccountByHandle("dan")
	liked, err := st.HasLiked(dan.ID, target)
	if err != nil || !liked {
		t.Fatalf("like not persisted: %v", err)
	}

	if status, _ := postForm(t, srv.URL+"/p/"+target+"/like", url.Values{}, cookie); status != http.StatusOK {
		t.Fatalf("duplicate like should stay 200, got %d", status)
	}

	status, body = postForm(t, srv.URL+"/p/"+target+"/repost", url.Values{}, cookie)
	if status != http.StatusOK {
		t.Fatalf("repost status = %d: %s", status, body)
	}
	reposted, err := st.HasReposted(dan.ID, target)
	if err != nil || !reposted {
		t.Fatalf("repost not persisted: %v", err)
	}
}

func TestReplyActionCreatesReply(t *testing.T) {
	srv, st := newWebServer(t)
	cookie := sessionCookie(t, st, "dan")

	posts, err := st.Timeline(5)
	if err != nil || len(posts) == 0 {
		t.Fatalf("timeline: %v", err)
	}
	target := posts[0].ID

	status, body := postForm(t, srv.URL+"/p/"+target+"/reply", url.Values{"text": {"replying from the web"}}, cookie)
	if status != http.StatusOK {
		t.Fatalf("reply status = %d: %s", status, body)
	}

	parent, err := st.PostByID(target)
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	if parent.ReplyCount != 1 {
		t.Fatalf("reply count = %d, want 1", parent.ReplyCount)
	}

	thread, err := st.Thread(parent.RootID, 100)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	found := false
	for _, p := range thread {
		if p.Text == "replying from the web" {
			found = true
		}
	}
	if !found {
		t.Fatal("reply text not persisted")
	}
}

func TestFollowAndUnfollow(t *testing.T) {
	srv, st := newWebServer(t)
	cookie := sessionCookie(t, st, "dan")
	dan, _ := st.AccountByHandle("dan")
	maya, _ := st.AccountByHandle("mayachen")

	status, _ := postForm(t, srv.URL+"/u/mayachen/unfollow", url.Values{}, cookie)
	if status != http.StatusOK {
		t.Fatalf("unfollow status = %d", status)
	}
	ok, _ := st.IsFollowing(dan.ID, maya.ID)
	if ok {
		t.Fatal("unfollow did not remove the follow")
	}

	status, _ = postForm(t, srv.URL+"/u/mayachen/follow", url.Values{}, cookie)
	if status != http.StatusOK {
		t.Fatalf("follow status = %d", status)
	}
	ok, _ = st.IsFollowing(dan.ID, maya.ID)
	if !ok {
		t.Fatal("follow did not persist")
	}
}

func TestExploreSearch(t *testing.T) {
	srv, _ := newWebServer(t)

	status, body := get(t, srv.URL+"/explore?q=backup")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if !strings.Contains(body, "backup") {
		t.Fatal("search did not find the backup post")
	}
	if !strings.Contains(body, "Posts") || !strings.Contains(body, "People") {
		t.Fatal("explore tabs missing")
	}

	_, body = get(t, srv.URL+"/explore?q=maya&tab=people")
	if !strings.Contains(body, "Maya Chen") {
		t.Fatal("people search did not find Maya Chen")
	}
}

func TestNotificationsShowsMentions(t *testing.T) {
	srv, st := newWebServer(t)
	dan, _ := st.AccountByHandle("dan")
	maya, _ := st.AccountByHandle("mayachen")

	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  dan.ID,
		Kind:      domain.PostPost,
		Text:      "does anyone read this",
		CreatedAt: time.Now(),
	}
	post.RootID = post.ID
	if err := st.CreateSignedPost(post); err != nil {
		t.Fatalf("post: %v", err)
	}
	reply := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  maya.ID,
		ParentID:  post.ID,
		RootID:    post.ID,
		Kind:      domain.PostReply,
		Text:      "notification test reply",
		CreatedAt: time.Now(),
	}
	if err := st.CreateSignedPost(reply); err != nil {
		t.Fatalf("reply: %v", err)
	}

	cookie := sessionCookie(t, st, "dan")
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/notifications", nil)
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("notifications: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "notification test reply") {
		t.Fatalf("mention missing:\n%s", body)
	}

	_, anon := get(t, srv.URL+"/notifications")
	if !strings.Contains(anon, "Log in to see notifications") {
		t.Fatal("anonymous notifications should prompt login")
	}
}

func TestThemePreference(t *testing.T) {
	srv, _ := newWebServer(t)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("jar: %v", err)
	}
	client := &http.Client{Jar: jar}

	resp, err := client.Get(srv.URL + "/theme?set=dark&next=/")
	if err != nil {
		t.Fatalf("theme: %v", err)
	}
	resp.Body.Close()

	resp, err = client.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `data-theme="dark"`) {
		t.Fatalf("dark theme not applied:\n%s", body)
	}

	client2 := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = client2.Get(srv.URL + "/theme?set=nonsense&next=/")
	if err != nil {
		t.Fatalf("theme fallback: %v", err)
	}
	defer resp.Body.Close()
	var found bool
	for _, c := range resp.Cookies() {
		if c.Name == "vp_theme" && c.Value == "dim" {
			found = true
		}
	}
	if !found {
		t.Fatal("invalid theme should fall back to dim")
	}
}

func TestFeedCursorPagination(t *testing.T) {
	srv, st := newWebServer(t)
	_, body := get(t, srv.URL+"/")
	if !strings.Contains(body, "feed-more") {
		t.Fatal("expected a load-more sentinel")
	}

	posts, _ := st.Timeline(50)
	var min int64
	for _, p := range posts {
		if min == 0 || p.RowID < min {
			min = p.RowID
		}
	}

	status, part := get(t, srv.URL+"/partials/feed?before="+itoa(min))
	if status != http.StatusOK {
		t.Fatalf("cursor status = %d", status)
	}
	if strings.Contains(part, "<!DOCTYPE html>") {
		t.Fatal("cursor response should be a fragment")
	}
	if strings.Contains(part, "post-"+posts[0].ID) {
		t.Fatal("cursor response should not repeat the newest post")
	}

	if status, _ := get(t, srv.URL+"/partials/feed?before=not-a-number"); status != http.StatusBadRequest {
		t.Fatalf("bad cursor status = %d", status)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
