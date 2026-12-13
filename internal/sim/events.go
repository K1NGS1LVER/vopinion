package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

type AppliedEvent struct {
	Type        string `json:"type"`
	PostID      string `json:"post_id,omitempty"`
	Skipped     bool   `json:"skipped,omitempty"`
	SummaryHash string `json:"summary_hash,omitempty"`
}

type DecisionEvent struct {
	Tick     int64           `json:"tick"`
	Handle   string          `json:"handle"`
	Decision domain.Decision `json:"decision"`
	Applied  []AppliedEvent  `json:"applied"`
	Warning  string          `json:"warning,omitempty"`
}

type FlatAction struct {
	Tick        int64
	Handle      string
	Type        string
	SummaryHash string
}

func summaryHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

func buildDecisionEvent(tick int64, handle string, res Result) DecisionEvent {
	applied := make([]AppliedEvent, 0, len(res.Applied))
	for _, a := range res.Applied {
		ev := AppliedEvent{
			Type:    string(a.Action.Type),
			PostID:  a.PostID,
			Skipped: a.Skipped,
		}
		if !a.Skipped {
			ev.SummaryHash = summaryHash(a.Summary)
		}
		applied = append(applied, ev)
	}
	return DecisionEvent{
		Tick:     tick,
		Handle:   res.Account.Handle,
		Decision: res.Decision,
		Applied:  applied,
		Warning:  res.Warning,
	}
}

func RecordDecision(st *store.Store, ev DecisionEvent) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("sim: marshal event: %w", err)
	}
	return st.AppendEvent(ev.Tick, "decision", string(payload))
}

func LoadDecisions(st *store.Store, limit int) ([]DecisionEvent, error) {
	events, err := st.EventsByKind("decision", limit)
	if err != nil {
		return nil, err
	}
	out := make([]DecisionEvent, 0, len(events))
	for _, e := range events {
		var ev DecisionEvent
		if err := json.Unmarshal([]byte(e.PayloadJSON), &ev); err != nil {
			return nil, fmt.Errorf("sim: decode event %d: %w", e.ID, err)
		}
		out = append(out, ev)
	}
	return out, nil
}

func FlattenDecisions(events []DecisionEvent) []FlatAction {
	var out []FlatAction
	for _, ev := range events {
		for _, a := range ev.Applied {
			if a.Skipped {
				continue
			}
			out = append(out, FlatAction{
				Tick:        ev.Tick,
				Handle:      ev.Handle,
				Type:        a.Type,
				SummaryHash: a.SummaryHash,
			})
		}
	}
	return out
}
