package domain

import "testing"

func boolPtr(v bool) *bool { return &v }

func TestActionValidate(t *testing.T) {
	cases := []struct {
		name    string
		action  Action
		wantErr bool
	}{
		{"post ok", Action{Type: ActionCreatePost, Text: "hi"}, false},
		{"post no text", Action{Type: ActionCreatePost}, true},
		{"comment ok", Action{Type: ActionCreateComment, PostID: "p1", Text: "hi"}, false},
		{"comment no post", Action{Type: ActionCreateComment, Text: "hi"}, true},
		{"comment no text", Action{Type: ActionCreateComment, PostID: "p1"}, true},
		{"like ok", Action{Type: ActionLikePost, PostID: "p1"}, false},
		{"like no post", Action{Type: ActionLikePost}, true},
		{"repost ok", Action{Type: ActionRepost, PostID: "p1"}, false},
		{"quote ok", Action{Type: ActionQuotePost, PostID: "p1", Text: "hm"}, false},
		{"quote no text", Action{Type: ActionQuotePost, PostID: "p1"}, true},
		{"follow ok", Action{Type: ActionFollow, TargetID: "a1"}, false},
		{"follow no target", Action{Type: ActionFollow}, true},
		{"assign task ok", Action{Type: ActionAssignTask, Title: "ship it"}, false},
		{"assign task blocked ok", Action{Type: ActionAssignTask, Title: "ship it", BlockedBy: []string{"t1"}}, false},
		{"assign task too many blockers", Action{Type: ActionAssignTask, Title: "ship it", BlockedBy: []string{"1", "2", "3", "4", "5", "6"}}, true},
		{"assign task empty blocker", Action{Type: ActionAssignTask, Title: "ship it", BlockedBy: []string{" "}}, true},
		{"assign task skills ok", Action{Type: ActionAssignTask, Title: "ship it", Skills: []string{"Go", "CUDA"}}, false},
		{"assign task too many skills", Action{Type: ActionAssignTask, Title: "ship it", Skills: []string{"1", "2", "3", "4", "5", "6"}}, true},
		{"assign task empty skill", Action{Type: ActionAssignTask, Title: "ship it", Skills: []string{" "}}, true},
		{"assign task no title", Action{Type: ActionAssignTask}, true},
		{"claim task ok", Action{Type: ActionClaimTask, TaskID: "t1"}, false},
		{"claim task no id", Action{Type: ActionClaimTask}, true},
		{"submit task ok", Action{Type: ActionSubmitTask, TaskID: "t1", Text: "done"}, false},
		{"submit task no text", Action{Type: ActionSubmitTask, TaskID: "t1"}, true},
		{"submit task artifact ok", Action{Type: ActionSubmitTask, TaskID: "t1", Text: "done", ArtifactURL: "https://example.com/report", ArtifactLabel: "report"}, false},
		{"submit task artifact label no url", Action{Type: ActionSubmitTask, TaskID: "t1", Text: "done", ArtifactLabel: "report"}, true},
		{"review task ok", Action{Type: ActionReviewTask, TaskID: "t1", Approve: boolPtr(true)}, false},
		{"review task no approve", Action{Type: ActionReviewTask, TaskID: "t1"}, true},
		{"bid task ok", Action{Type: ActionBidTask, TaskID: "t1", Text: "I can do it"}, false},
		{"bid task no text", Action{Type: ActionBidTask, TaskID: "t1"}, true},
		{"award task ok", Action{Type: ActionAwardTask, TaskID: "t1", TargetID: "mayachen"}, false},
		{"award task no bidder", Action{Type: ActionAwardTask, TaskID: "t1"}, true},
		{"do nothing", Action{Type: ActionDoNothing}, false},
		{"unknown", Action{Type: "SHILL_COIN"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.action.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestDecisionValidate(t *testing.T) {
	good := Decision{Actions: []Action{
		{Type: ActionCreatePost, Text: "hi"},
		{Type: ActionLikePost, PostID: "p1"},
	}}
	if err := good.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	bad := Decision{Actions: []Action{
		{Type: ActionCreatePost, Text: "hi"},
		{Type: ActionLikePost},
	}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error for invalid action in decision")
	}
}

func TestTwitterPresetIsCopy(t *testing.T) {
	preset := TwitterPreset()
	if len(preset) != 14 {
		t.Fatalf("preset len = %d, want 14", len(preset))
	}
	preset[0] = "MUTATED"
	if TwitterPreset()[0] == "MUTATED" {
		t.Fatal("TwitterPreset leaked its backing array")
	}
}
