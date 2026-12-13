package domain

import "testing"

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
	if len(preset) != 7 {
		t.Fatalf("preset len = %d, want 7", len(preset))
	}
	preset[0] = "MUTATED"
	if TwitterPreset()[0] == "MUTATED" {
		t.Fatal("TwitterPreset leaked its backing array")
	}
}
