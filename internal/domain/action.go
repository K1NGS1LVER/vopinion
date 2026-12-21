package domain

import (
	"fmt"
	"strings"
)

type ActionType string

const (
	ActionCreatePost    ActionType = "CREATE_POST"
	ActionCreateComment ActionType = "CREATE_COMMENT"
	ActionLikePost      ActionType = "LIKE_POST"
	ActionRepost        ActionType = "REPOST"
	ActionQuotePost     ActionType = "QUOTE_POST"
	ActionFollow        ActionType = "FOLLOW"
	ActionDoNothing     ActionType = "DO_NOTHING"

	ActionAssignTask ActionType = "ASSIGN_TASK"
	ActionClaimTask  ActionType = "CLAIM_TASK"
	ActionSubmitTask ActionType = "SUBMIT_TASK"
	ActionReviewTask ActionType = "REVIEW_TASK"
	ActionReopenTask ActionType = "REOPEN_TASK"
	ActionBidTask    ActionType = "BID_TASK"
	ActionAwardTask  ActionType = "AWARD_TASK"
)

var twitterPreset = []ActionType{
	ActionCreatePost, ActionCreateComment, ActionLikePost,
	ActionRepost, ActionQuotePost, ActionFollow, ActionDoNothing,
	ActionAssignTask, ActionClaimTask, ActionSubmitTask, ActionReviewTask, ActionReopenTask,
	ActionBidTask, ActionAwardTask,
}

func (a Action) IsTaskAction() bool {
	switch a.Type {
	case ActionAssignTask, ActionClaimTask, ActionSubmitTask, ActionReviewTask, ActionReopenTask, ActionBidTask, ActionAwardTask:
		return true
	}
	return false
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
	Type          ActionType   `json:"type"`
	PostID        string       `json:"post_id,omitempty"`
	TaskID        string       `json:"task_id,omitempty"`
	TargetID      string       `json:"target_id,omitempty"`
	Title         string       `json:"title,omitempty"`
	Text          string       `json:"text,omitempty"`
	Approve       *bool        `json:"approve,omitempty"`
	BlockedBy     []string     `json:"blocked_by,omitempty"`
	Skills        []string     `json:"skills,omitempty"`
	ArtifactURL   string       `json:"artifact_url,omitempty"`
	ArtifactLabel string       `json:"artifact_label,omitempty"`
	Media         *MediaIntent `json:"media,omitempty"`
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
	case ActionAssignTask:
		if a.Title == "" {
			return fmt.Errorf("ASSIGN_TASK requires title")
		}
		if len(a.BlockedBy) > MaxTaskBlockers {
			return fmt.Errorf("ASSIGN_TASK accepts at most %d blocked_by ids", MaxTaskBlockers)
		}
		for _, id := range a.BlockedBy {
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("ASSIGN_TASK blocked_by contains empty task id")
			}
		}
		if len(a.Skills) > MaxTaskSkills {
			return fmt.Errorf("ASSIGN_TASK accepts at most %d skills", MaxTaskSkills)
		}
		for _, skill := range a.Skills {
			if strings.TrimSpace(skill) == "" {
				return fmt.Errorf("ASSIGN_TASK skills contains empty value")
			}
		}
	case ActionClaimTask:
		if a.TaskID == "" {
			return fmt.Errorf("CLAIM_TASK requires task_id")
		}
	case ActionSubmitTask:
		if a.TaskID == "" {
			return fmt.Errorf("SUBMIT_TASK requires task_id")
		}
		if a.Text == "" {
			return fmt.Errorf("SUBMIT_TASK requires text")
		}
		if a.ArtifactLabel != "" && a.ArtifactURL == "" {
			return fmt.Errorf("SUBMIT_TASK artifact_label requires artifact_url")
		}
	case ActionReviewTask:
		if a.TaskID == "" {
			return fmt.Errorf("REVIEW_TASK requires task_id")
		}
		if a.Approve == nil {
			return fmt.Errorf("REVIEW_TASK requires approve")
		}
	case ActionReopenTask:
		if a.TaskID == "" {
			return fmt.Errorf("REOPEN_TASK requires task_id")
		}
	case ActionBidTask:
		if a.TaskID == "" {
			return fmt.Errorf("BID_TASK requires task_id")
		}
		if a.Text == "" {
			return fmt.Errorf("BID_TASK requires text")
		}
	case ActionAwardTask:
		if a.TaskID == "" {
			return fmt.Errorf("AWARD_TASK requires task_id")
		}
		if a.TargetID == "" {
			return fmt.Errorf("AWARD_TASK requires target_id")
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
