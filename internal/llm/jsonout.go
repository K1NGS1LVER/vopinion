package llm

import (
	"encoding/json"
	"fmt"
	"strings"

	"vopinion/internal/domain"
)

func DecodeDecision(raw string) (domain.Decision, error) {
	text := extractJSONObject(raw)
	if text == "" {
		return domain.Decision{}, fmt.Errorf("llm: no JSON object found in response")
	}

	var d domain.Decision
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return domain.Decision{}, fmt.Errorf("llm: decode decision: %w", err)
	}

	valid := make([]domain.Action, 0, len(d.Actions))
	for _, a := range d.Actions {
		if err := a.Validate(); err == nil {
			valid = append(valid, a)
		}
	}
	d.Actions = valid
	if len(d.Actions) == 0 {
		d.Actions = []domain.Action{{Type: domain.ActionDoNothing}}
	}
	return d, nil
}

func extractJSONObject(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	if idx := strings.Index(s, "```"); idx >= 0 {
		s = s[idx+3:]
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	}

	start := strings.IndexByte(s, '{')
	if start < 0 {
		return ""
	}

	dec := json.NewDecoder(strings.NewReader(s[start:]))
	var v json.RawMessage
	if err := dec.Decode(&v); err != nil {
		return ""
	}
	return string(v)
}
