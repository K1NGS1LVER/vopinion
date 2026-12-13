package llm

import (
	"strings"
	"testing"

	"vopinion/internal/domain"
)

func TestDecodeDecisionPlain(t *testing.T) {
	raw := `{"mood":"irritated","actions":[{"type":"CREATE_POST","text":"hello"}],"note":"why not"}`
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Mood != "irritated" || len(d.Actions) != 1 || d.Actions[0].Text != "hello" {
		t.Fatalf("decision = %+v", d)
	}
}

func TestDecodeDecisionFenced(t *testing.T) {
	raw := "Sure! Here you go:\n```json\n{\"mood\":\"bored\",\"actions\":[{\"type\":\"LIKE_POST\",\"post_id\":\"p1\"}]}\n```\nHope that helps."
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Mood != "bored" || d.Actions[0].Type != domain.ActionLikePost {
		t.Fatalf("decision = %+v", d)
	}
}

func TestDecodeDecisionTrailingProse(t *testing.T) {
	raw := `{"mood":"calm","actions":[{"type":"DO_NOTHING"}]} and that's my answer, thanks`
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(d.Actions) != 1 || d.Actions[0].Type != domain.ActionDoNothing {
		t.Fatalf("decision = %+v", d)
	}
}

func TestDecodeDecisionDropsInvalidActions(t *testing.T) {
	raw := `{"mood":"chaotic","actions":[
		{"type":"CREATE_POST","text":"valid"},
		{"type":"LIKE_POST"},
		{"type":"SHILL_COIN","text":"moon"}
	]}`
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(d.Actions) != 1 {
		t.Fatalf("want 1 valid action, got %d: %+v", len(d.Actions), d.Actions)
	}
	if d.Actions[0].Type != domain.ActionCreatePost {
		t.Fatalf("kept wrong action: %+v", d.Actions[0])
	}
}

func TestDecodeDecisionAllInvalidBecomesDoNothing(t *testing.T) {
	raw := `{"mood":"confused","actions":[{"type":"LIKE_POST"},{"type":"FOLLOW"}]}`
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(d.Actions) != 1 || d.Actions[0].Type != domain.ActionDoNothing {
		t.Fatalf("expected DO_NOTHING fallback, got %+v", d.Actions)
	}
}

func TestDecodeDecisionErrors(t *testing.T) {
	for _, raw := range []string{"", "   ", "no json here", "{broken", "```\nnot json\n```"} {
		if _, err := DecodeDecision(raw); err == nil {
			t.Fatalf("expected error for %q", raw)
		}
	}
}

func TestExtractJSONObjectHandlesBracesInStrings(t *testing.T) {
	raw := `{"mood":"x","actions":[{"type":"CREATE_POST","text":"a } brace"}]} trailing`
	text := extractJSONObject(raw)
	if !strings.HasSuffix(text, "}") {
		t.Fatalf("extracted = %q", text)
	}
	d, err := DecodeDecision(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Actions[0].Text != "a } brace" {
		t.Fatalf("text = %q", d.Actions[0].Text)
	}
}
