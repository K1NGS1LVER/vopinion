package domain

import "fmt"

type ActionType string

const (
	ActionCreatePost    ActionType = "CREATE_POST"
	ActionCreateComment ActionType = "CREATE_COMMENT"
	ActionLikePost      ActionType = "LIKE_POST"
	ActionRepost        ActionType = "REPOST"
	ActionQuotePost     ActionType = "QUOTE_POST"
	ActionFollow        ActionType = "FOLLOW"
	ActionDoNothing     ActionType = "DO_NOTHING"
)

var twitterPreset = []ActionType{
	ActionCreatePost, ActionCreateComment, ActionLikePost,
	ActionRepost, ActionQuotePost, ActionFollow, ActionDoNothing,
}

func TwitterPreset() []ActionType {
	out := make([]ActionType, len(twitterPreset))
	copy(out, twitterPreset)
	return out
}

type MediaIntent struct {
	Prompt string `json:"prompt"`
	Alt    string `json:"alt"`
}

type Action struct {
	Type     ActionType   `json:"type"`
	PostID   string       `json:"post_id,omitempty"`
	TargetID string       `json:"target_id,omitempty"`
	Text     string       `json:"text,omitempty"`
	Media    *MediaIntent `json:"media,omitempty"`
}

type Decision struct {
	Mood    string   `json:"mood"`
	Actions []Action `json:"actions"`
	Note    string   `json:"note,omitempty"`
}

func (a Action) Validate() error {
	switch a.Type {
	case ActionCreatePost:
		if a.Text == "" {
			return fmt.Errorf("CREATE_POST requires text")
		}
	case ActionCreateComment:
		if a.PostID == "" {
			return fmt.Errorf("CREATE_COMMENT requires post_id")
		}
		if a.Text == "" {
			return fmt.Errorf("CREATE_COMMENT requires text")
		}
	case ActionLikePost, ActionRepost:
		if a.PostID == "" {
			return fmt.Errorf("%s requires post_id", a.Type)
		}
	case ActionQuotePost:
		if a.PostID == "" {
			return fmt.Errorf("QUOTE_POST requires post_id")
		}
		if a.Text == "" {
			return fmt.Errorf("QUOTE_POST requires text")
		}
	case ActionFollow:
		if a.TargetID == "" {
			return fmt.Errorf("FOLLOW requires target_id")
		}
	case ActionDoNothing:
		return nil
	default:
		return fmt.Errorf("unknown action type %q", a.Type)
	}
	return nil
}

func (d Decision) Validate() error {
	for i, a := range d.Actions {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("action %d: %w", i, err)
		}
	}
	return nil
}
