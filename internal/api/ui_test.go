package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

type postFlags struct {
	ID          string `json:"id"`
	RowID       int64  `json:"row_id"`
	Kind        string `json:"kind"`
	QuotedID    string `json:"quoted_id"`
	LikeCount   int    `json:"like_count"`
	RepostCount int    `json:"repost_count"`
	Liked       bool   `json:"liked"`
	Reposted    bool   `json:"reposted"`
}

func TestViewerFlagsOnReads(t *testing.T) {
	srv := newTestServer(t)
	ids := timelinePosts(t, srv)
	target := ids[0]

	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts/"+target+"/like?as=dan", ""); status != http.StatusOK {
		t.Fatalf("like status = %d: %s", status, body)
	}

	status, body := fetch(t, srv.URL+"/api/timeline?limit=10&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("timeline status = %d: %s", status, body)
	}
	var timeline struct {
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &timeline); err != nil {
		t.Fatalf("decode timeline: %v", err)
	}
	seen := false
	for _, p := range timeline.Posts {
		if p.ID == target {
			seen = true
			if !p.Liked || p.Reposted {
				t.Fatalf("viewer flags = %+v, want liked only", p)
			}
		}
	}
	if !seen {
		t.Fatal("target post missing from timeline")
	}

	status, body = fetch(t, srv.URL+"/api/posts/"+target+"?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("post status = %d: %s", status, body)
	}
	var single postFlags
	if err := json.Unmarshal(body, &single); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if !single.Liked {
		t.Fatalf("single post liked = %+v", single)
	}

	status, body = fetch(t, srv.URL+"/api/feed?limit=10&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("feed status = %d: %s", status, body)
	}
	var feed struct {
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &feed); err != nil {
		t.Fatalf("decode feed: %v", err)
	}
	seen = false
	for _, p := range feed.Posts {
		if p.ID == target {
			seen = true
			if !p.Liked {
				t.Fatalf("feed post liked = %+v", p)
			}
		}
	}
	if !seen {
		t.Fatal("target post missing from feed")
	}

	status, _ = fetch(t, srv.URL+"/api/timeline?limit=10")
	if status != http.StatusOK {
		t.Fatalf("anonymous timeline status = %d", status)
	}
}

func TestRepostEndpoint(t *testing.T) {
	srv := newTestServer(t)
	target := timelinePosts(t, srv)[0]

	status, body := send(t, http.MethodPost, srv.URL+"/api/posts/"+target+"/repost?as=dan", "")
	if status != http.StatusOK {
		t.Fatalf("repost status = %d: %s", status, body)
	}
	var got struct {
		Reposted    bool   `json:"reposted"`
		PostID      string `json:"post_id"`
		RepostCount int    `json:"repost_count"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode repost: %v", err)
	}
	if !got.Reposted || got.PostID != target || got.RepostCount != 1 {
		t.Fatalf("repost payload = %+v", got)
	}

	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts/"+target+"/repost?as=dan", ""); status != http.StatusConflict {
		t.Fatalf("duplicate repost status = %d, want 409", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts/p_missing/repost?as=dan", ""); status != http.StatusNotFound {
		t.Fatalf("unknown repost status = %d, want 404", status)
	}
	if status, _ := send(t, http.MethodPost, srv.URL+"/api/posts/"+target+"/repost", ""); status != http.StatusBadRequest {
		t.Fatalf("anonymous repost status = %d, want 400", status)
	}

	status, body = fetch(t, srv.URL+"/api/posts/"+target+"?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("post status = %d: %s", status, body)
	}
	var post postFlags
	if err := json.Unmarshal(body, &post); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if !post.Reposted || post.RepostCount != 1 {
		t.Fatalf("target after repost = %+v", post)
	}

	status, body = fetch(t, srv.URL+"/api/timeline?limit=20&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("timeline status = %d: %s", status, body)
	}
	var timeline struct {
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &timeline); err != nil {
		t.Fatalf("decode timeline: %v", err)
	}
	foundRepost := false
	for _, p := range timeline.Posts {
		if p.Kind == "repost" && p.QuotedID == target {
			foundRepost = true
		}
	}
	if !foundRepost {
		t.Fatal("timeline missing repost entry")
	}
}

func TestFeedCursorPagination(t *testing.T) {
	srv := newTestServer(t)
	for i := 0; i < 4; i++ {
		if status, body := send(t, http.MethodPost, srv.URL+"/api/posts?as=dan", `{"text":"cursor post"}`); status != http.StatusCreated {
			t.Fatalf("create post %d status = %d: %s", i, status, body)
		}
	}

	status, body := fetch(t, srv.URL+"/api/feed?strategy=chronological&limit=4&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("feed status = %d: %s", status, body)
	}
	var first struct {
		Count int         `json:"count"`
		Next  int64       `json:"next"`
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &first); err != nil {
		t.Fatalf("decode feed: %v", err)
	}
	if first.Count != 4 || len(first.Posts) != 4 {
		t.Fatalf("first page count = %d", first.Count)
	}
	if first.Next <= 0 {
		t.Fatalf("first page next = %d, want positive cursor", first.Next)
	}
	for _, p := range first.Posts {
		if p.RowID < first.Next {
			t.Fatalf("first page contains row %d below cursor %d", p.RowID, first.Next)
		}
	}

	status, body = fetch(t, srv.URL+"/api/feed?strategy=chronological&before="+itoa(first.Next)+"&limit=4")
	if status != http.StatusOK {
		t.Fatalf("cursor page status = %d: %s", status, body)
	}
	var second struct {
		Count int         `json:"count"`
		Next  int64       `json:"next"`
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &second); err != nil {
		t.Fatalf("decode second page: %v", err)
	}
	if second.Count == 0 {
		t.Fatal("cursor page empty")
	}
	seen := map[string]bool{}
	for _, p := range first.Posts {
		seen[p.ID] = true
	}
	for _, p := range second.Posts {
		if p.RowID >= first.Next {
			t.Fatalf("older page returned row %d >= cursor %d", p.RowID, first.Next)
		}
		if seen[p.ID] {
			t.Fatalf("older page repeated %s", p.ID)
		}
	}

	for _, bad := range []string{"abc", "0", "-2"} {
		if status, _ := fetch(t, srv.URL+"/api/feed?before="+bad); status != http.StatusBadRequest {
			t.Fatalf("before=%s status = %d, want 400", bad, status)
		}
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func TestTrendingAndRailEndpoints(t *testing.T) {
	srv := newTestServer(t)
	ids := timelinePosts(t, srv)
	liked := ids[len(ids)-1]
	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts/"+liked+"/like?as=mayachen", ""); status != http.StatusOK {
		t.Fatalf("like status = %d: %s", status, body)
	}

	status, body := fetch(t, srv.URL+"/api/trending?limit=2&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("trending status = %d: %s", status, body)
	}
	var trend struct {
		Count int         `json:"count"`
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &trend); err != nil {
		t.Fatalf("decode trending: %v", err)
	}
	if trend.Count != 2 || len(trend.Posts) != 2 {
		t.Fatalf("trending count = %d", trend.Count)
	}
	if trend.Posts[0].ID != liked || trend.Posts[0].LikeCount != 1 {
		t.Fatalf("trending top = %+v, want liked post %s first", trend.Posts[0], liked)
	}

	status, body = fetch(t, srv.URL+"/api/ui/rail?viewer=mayachen")
	if status != http.StatusOK {
		t.Fatalf("rail status = %d: %s", status, body)
	}
	var rail struct {
		Trending []postFlags `json:"trending"`
		Suggests []struct {
			Handle    string `json:"handle"`
			Kind      string `json:"kind"`
			Following bool   `json:"following"`
		} `json:"suggestions"`
		Sim struct {
			RNGSeed int `json:"RNGSeed"`
		} `json:"sim"`
		Tokens struct {
			In    int `json:"in"`
			Out   int `json:"out"`
			Calls int `json:"calls"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(body, &rail); err != nil {
		t.Fatalf("decode rail: %v", err)
	}
	if len(rail.Trending) == 0 || len(rail.Suggests) == 0 || rail.Suggests[0].Kind != "agent" {
		t.Fatalf("rail payload = %+v", rail)
	}
	for _, s := range rail.Suggests {
		if s.Handle == "mayachen" || s.Following {
			t.Fatalf("rail suggested viewer/followed account %+v", s)
		}
	}
}

func TestProfileFollowingAndSimUsage(t *testing.T) {
	srv := newTestServer(t)
	status, body := fetch(t, srv.URL+"/api/accounts/mayachen?viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("profile status = %d: %s", status, body)
	}
	var profile struct {
		Account struct {
			Handle    string `json:"handle"`
			Following bool   `json:"following"`
		} `json:"account"`
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	if profile.Account.Handle != "mayachen" || !profile.Account.Following {
		t.Fatalf("profile = %+v", profile)
	}

	status, body = fetch(t, srv.URL+"/api/accounts/mayachen")
	if status != http.StatusOK {
		t.Fatalf("anonymous profile status = %d: %s", status, body)
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	if profile.Account.Following {
		t.Fatal("anonymous profile should not have following=true")
	}

	status, body = fetch(t, srv.URL+"/api/sim/usage")
	if status != http.StatusOK {
		t.Fatalf("sim usage status = %d: %s", status, body)
	}
	var usage struct {
		Rows  []json.RawMessage `json:"rows"`
		In    int               `json:"in"`
		Out   int               `json:"out"`
		Calls int               `json:"calls"`
	}
	if err := json.Unmarshal(body, &usage); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	if usage.Rows == nil {
		t.Fatal("sim usage rows must be a JSON array")
	}
}

func TestSearchPeopleAndPostsViewerFlags(t *testing.T) {
	srv := newTestServer(t)
	ids := timelinePosts(t, srv)
	if status, body := send(t, http.MethodPost, srv.URL+"/api/posts/"+ids[0]+"/like?as=dan", ""); status != http.StatusOK {
		t.Fatalf("like status = %d: %s", status, body)
	}
	status, body := fetch(t, srv.URL+"/api/search?q=backup&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("search status = %d: %s", status, body)
	}
	var result struct {
		Posts []postFlags `json:"posts"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if len(result.Posts) == 0 {
		t.Fatal("search returned no posts")
	}
	seen := false
	for _, p := range result.Posts {
		if p.ID == ids[0] {
			seen = true
			if !p.Liked {
				t.Fatalf("search post missing liked flag: %+v", p)
			}
		}
	}
	if !seen {
		t.Fatal("liked post missing from search results")
	}

	status, body = fetch(t, srv.URL+"/api/search?q=maya&viewer=dan")
	if status != http.StatusOK {
		t.Fatalf("people search status = %d: %s", status, body)
	}
	var people struct {
		People []struct {
			Handle    string `json:"handle"`
			Following bool   `json:"following"`
		} `json:"people"`
	}
	if err := json.Unmarshal(body, &people); err != nil {
		t.Fatalf("decode people: %v", err)
	}
	if len(people.People) == 0 || people.People[0].Handle != "mayachen" || !people.People[0].Following {
		t.Fatalf("people = %+v", people.People)
	}
}
