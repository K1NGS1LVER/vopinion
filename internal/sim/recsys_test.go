package sim

import (
	"fmt"
	"testing"
	"time"

	"vopinion/internal/domain"
)

func mkPost(id, author string, at time.Time, likes int) domain.PostView {
	return domain.PostView{
		Post: domain.Post{
			ID:        id,
			AuthorID:  author,
			Kind:      domain.PostPost,
			Text:      "post about inference queues " + id,
			CreatedAt: at,
			LikeCount: likes,
		},
		RowID:       1,
		Handle:      author,
		AccountKind: domain.KindAgent,
	}
}

func TestRecsysChronological(t *testing.T) {
	now := time.Now()
	posts := []domain.PostView{
		mkPost("p1", "a", now.Add(-3*time.Hour), 0),
		mkPost("p2", "b", now.Add(-1*time.Hour), 0),
		mkPost("p3", "c", now.Add(-2*time.Hour), 0),
	}
	got := Chronological{}.Rank(posts, RankContext{Now: now, Limit: 10})
	want := []string{"p2", "p3", "p1"}
	for i := range want {
		if got[i].Post.ID != want[i] {
			t.Fatalf("order = %v, want %v", ids(got), want)
		}
	}
}

func TestRecsysHotPrefersEngagement(t *testing.T) {
	now := time.Now()
	posts := []domain.PostView{
		mkPost("quiet", "a", now, 0),
		mkPost("loud", "b", now.Add(-30*time.Minute), 40),
		mkPost("old", "c", now.Add(-20*time.Hour), 100),
	}
	got := Hot{}.Rank(posts, RankContext{Now: now, Limit: 10})
	if got[0].Post.ID != "loud" {
		t.Fatalf("top = %s, want loud (%v)", got[0].Post.ID, ids(got))
	}
}

func TestRecsysAffinityBoostsFollowed(t *testing.T) {
	now := time.Now()
	posts := []domain.PostView{
		mkPost("from-friend", "friend", now.Add(-30*time.Minute), 0),
		mkPost("from-stranger", "stranger", now.Add(-30*time.Minute), 0),
	}
	ctx := RankContext{
		Following: map[string]bool{"friend": true},
		Now:       now,
		Limit:     10,
	}
	got := Mixed{}.Rank(posts, ctx)
	if got[0].Post.ID != "from-friend" {
		t.Fatalf("top = %s, want from-friend", got[0].Post.ID)
	}
}

func TestRecsysInterestKeywordOverlap(t *testing.T) {
	now := time.Now()
	posts := []domain.PostView{
		{
			Post: domain.Post{ID: "relevant", AuthorID: "a", Kind: domain.PostPost,
				Text: "inference latency and queue scheduling", CreatedAt: now},
			Handle: "a", AccountKind: domain.KindAgent,
		},
		{
			Post: domain.Post{ID: "irrelevant", AuthorID: "b", Kind: domain.PostPost,
				Text: "my cat is asleep again", CreatedAt: now},
			Handle: "b", AccountKind: domain.KindAgent,
		},
	}
	ctx := RankContext{
		Persona: domain.Persona{Occupation: "inference engineer", Skills: []string{"scheduling"}},
		Now:     now,
		Limit:   10,
	}
	got := Interest{}.Rank(posts, ctx)
	if got[0].Post.ID != "relevant" {
		t.Fatalf("top = %s, want relevant", got[0].Post.ID)
	}
	if got[0].Parts["interest"] <= got[1].Parts["interest"] {
		t.Fatalf("interest scores not ordered: %v vs %v", got[0].Parts, got[1].Parts)
	}
}

func TestRecsysMixedIsDeterministic(t *testing.T) {
	now := time.Now()
	var posts []domain.PostView
	for i := 0; i < 30; i++ {
		posts = append(posts, mkPost(fmt.Sprintf("p%02d", i), fmt.Sprintf("a%d", i%4), now.Add(-time.Duration(i)*time.Minute), i%5))
	}
	ctx := RankContext{Now: now, Limit: 20, Seed: 7}

	first := Mixed{}.Rank(posts, ctx)
	second := Mixed{}.Rank(posts, ctx)
	if len(first) != len(second) {
		t.Fatal("length mismatch")
	}
	for i := range first {
		if first[i].Post.ID != second[i].Post.ID {
			t.Fatalf("diverged at %d: %s vs %s", i, first[i].Post.ID, second[i].Post.ID)
		}
	}
}

func TestRecsysMixedIncludesOutOfNetwork(t *testing.T) {
	now := time.Now()
	following := map[string]bool{"in1": true, "in2": true, "in3": true}

	var posts []domain.PostView
	for i := 0; i < 24; i++ {
		author := "in1"
		switch i % 3 {
		case 1:
			author = "in2"
		case 2:
			author = "in3"
		}
		posts = append(posts, mkPost(fmt.Sprintf("in%02d", i), author, now.Add(-time.Duration(i)*time.Minute), 0))
	}
	for i := 0; i < 6; i++ {
		posts = append(posts, mkPost(fmt.Sprintf("out%02d", i), fmt.Sprintf("out%d", i), now.Add(-time.Duration(i)*time.Minute), 0))
	}

	got := Mixed{}.Rank(posts, RankContext{Following: following, Now: now, Limit: 20, Seed: 1})
	if len(got) != 20 {
		t.Fatalf("len = %d, want 20", len(got))
	}
	outCount := 0
	for _, s := range got {
		if !following[s.Post.AuthorID] {
			outCount++
		}
	}
	if outCount < 3 {
		t.Fatalf("out-of-network posts = %d, want at least 3 (15%% of 20)", outCount)
	}
}

func TestRecsysDiversityAvoidsRuns(t *testing.T) {
	now := time.Now()
	var posts []domain.PostView
	for i := 0; i < 6; i++ {
		posts = append(posts, mkPost(fmt.Sprintf("a%02d", i), "author-a", now.Add(-time.Duration(i)*time.Second), 0))
	}
	for i := 0; i < 6; i++ {
		posts = append(posts, mkPost(fmt.Sprintf("b%02d", i), "author-b", now.Add(-time.Duration(i+6)*time.Second), 0))
	}

	got := Mixed{}.Rank(posts, RankContext{Now: now, Limit: 12})
	last := ""
	run := 0
	for _, s := range got {
		if s.Post.AuthorID == last {
			run++
		} else {
			last = s.Post.AuthorID
			run = 1
		}
		if run > 2 {
			t.Fatalf("more than 2 consecutive posts by %s", last)
		}
	}
	if len(got) != 12 {
		t.Fatalf("lost posts: %d", len(got))
	}
}

func TestRecsysUnknownStrategy(t *testing.T) {
	if _, err := NewRecsys("gaming"); err == nil {
		t.Fatal("expected error for unknown strategy")
	}
	for _, name := range []string{"", "mixed", "hot", "chronological", "chrono", "random", "interest"} {
		if _, err := NewRecsys(name); err != nil {
			t.Fatalf("strategy %q: %v", name, err)
		}
	}
}

func TestRecsysLimit(t *testing.T) {
	now := time.Now()
	var posts []domain.PostView
	for i := 0; i < 50; i++ {
		posts = append(posts, mkPost(fmt.Sprintf("p%02d", i), "a", now, 0))
	}
	for _, r := range []Recsys{Mixed{}, Hot{}, Interest{}, Chronological{}, Random{}} {
		if got := r.Rank(posts, RankContext{Now: now, Limit: 5}); len(got) != 5 {
			t.Fatalf("%s returned %d, want 5", r.Name(), len(got))
		}
	}
}

func ids(s []ScoredPost) []string {
	out := make([]string, len(s))
	for i := range s {
		out[i] = s[i].Post.ID
	}
	return out
}
