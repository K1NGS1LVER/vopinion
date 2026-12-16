package eval_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/eval"
)

func TestEvalFlagsUnsignedAgentPosts(t *testing.T) {
	st, _, rec := setup(t, &postCompleter{})
	acct, err := st.AccountByHandle("mayachen")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	p := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  acct.ID,
		Kind:      domain.PostPost,
		Text:      "unsigned agent post",
		CreatedAt: time.Now(),
	}
	p.RootID = p.ID
	if err := st.CreatePost(p); err != nil {
		t.Fatalf("post: %v", err)
	}
	report, err := eval.Run(context.Background(), st, nil, rec, 0)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Metrics.UnverifiedAgentPosts != 1 {
		t.Fatalf("unverified = %d, want 1", report.Metrics.UnverifiedAgentPosts)
	}
	var failed bool
	for _, c := range report.Checks {
		if c.Name == "unverified_agent_posts" && !c.Pass {
			failed = true
		}
	}
	if !failed {
		t.Fatalf("unverified_agent_posts check missing or passing:\n%s", report.Table())
	}
}

func TestEvalMeasuresAmplificationConcentration(t *testing.T) {
	cases := []struct {
		name     string
		spread   bool
		wantFail bool
	}{
		{name: "pile on one post", wantFail: true},
		{name: "spread across posts", spread: true, wantFail: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _, rec := setup(t, &postCompleter{})
			acct, err := st.AccountByHandle("mayachen")
			if err != nil {
				t.Fatalf("account: %v", err)
			}
			roots := []domain.Post{}
			for i := 0; i < 2; i++ {
				root := domain.Post{
					ID:        domain.NewID("p"),
					AuthorID:  acct.ID,
					Kind:      domain.PostPost,
					Text:      fmt.Sprintf("root %d", i),
					CreatedAt: time.Now(),
				}
				root.RootID = root.ID
				if err := st.CreateSignedPost(root); err != nil {
					t.Fatalf("root: %v", err)
				}
				roots = append(roots, root)
			}
			for i := 0; i < 4; i++ {
				target := roots[0]
				if tc.spread {
					target = roots[i%2]
				}
				kind := domain.PostRepost
				if i%2 == 1 {
					kind = domain.PostQuote
				}
				amp := domain.Post{
					ID:        domain.NewID("p"),
					AuthorID:  acct.ID,
					Kind:      kind,
					Text:      fmt.Sprintf("amp %d", i),
					QuotedID:  target.ID,
					CreatedAt: time.Now(),
				}
				amp.RootID = amp.ID
				if err := st.CreateSignedPost(amp); err != nil {
					t.Fatalf("amp: %v", err)
				}
			}
			report, err := eval.Run(context.Background(), st, nil, rec, 0)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if report.Metrics.AmplificationConcentration <= 0 {
				t.Fatal("amplification concentration not computed")
			}
			var found bool
			var pass bool
			for _, c := range report.Checks {
				if c.Name == "amplification_concentration" {
					found = true
					pass = c.Pass
				}
			}
			if !found {
				t.Fatalf("amplification check missing:\n%s", report.Table())
			}
			if tc.wantFail && pass {
				t.Fatalf("expected concentration to fail:\n%s", report.Table())
			}
			if !tc.wantFail && !pass {
				t.Fatalf("expected concentration to pass:\n%s", report.Table())
			}
			if !tc.wantFail && !report.Pass {
				t.Fatalf("spread amplification should pass:\n%s", report.Table())
			}
		})
	}
}
