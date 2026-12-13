package sim

import (
	"context"
	"fmt"
	"sort"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

var replayBase = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func ReplayTime(tick int64) time.Time {
	return replayBase.Add(time.Duration(tick) * time.Minute)
}

func Replay(ctx context.Context, source, target *store.Store, deps *Deps) ([]DecisionEvent, error) {
	if source == nil || target == nil || deps == nil {
		return nil, fmt.Errorf("sim: replay requires source, target, and deps")
	}

	events, err := LoadDecisions(source, 100000)
	if err != nil {
		return nil, err
	}

	postMap := buildPostMap(source, target)
	accountMap := buildAccountMap(source, target)

	out := make([]DecisionEvent, 0, len(events))
	for _, ev := range events {
		if err := ctx.Err(); err != nil {
			return out, err
		}

		acct, err := target.AccountByHandle(ev.Handle)
		if err != nil {
			continue
		}

		decision := translateDecision(ev.Decision, postMap, accountMap)

		index := 0
		deps.Allow = func(domain.Action) (bool, string) {
			i := index
			index++
			if i < len(ev.Applied) && ev.Applied[i].Skipped {
				return false, "replay: skipped in original run"
			}
			return true, ""
		}

		now := ReplayTime(ev.Tick)
		deps.Now = func() time.Time { return now }

		applied, err := deps.ApplyDecision(ctx, acct, decision, now)
		if err != nil {
			return out, err
		}

		for i := range applied {
			if i >= len(ev.Applied) {
				break
			}
			original := ev.Applied[i].PostID
			if original != "" && applied[i].PostID != "" {
				postMap[original] = applied[i].PostID
			}
		}

		result := Result{Account: acct, Decision: decision, Applied: applied}
		out = append(out, buildDecisionEvent(ev.Tick, acct.Handle, result))
	}

	return out, nil
}

func translateDecision(d domain.Decision, postMap, accountMap map[string]string) domain.Decision {
	out := domain.Decision{Mood: d.Mood, Note: d.Note, Actions: make([]domain.Action, 0, len(d.Actions))}
	for _, a := range d.Actions {
		if a.PostID != "" {
			if mapped, ok := postMap[a.PostID]; ok {
				a.PostID = mapped
			}
		}
		if a.TargetID != "" {
			if mapped, ok := accountMap[a.TargetID]; ok {
				a.TargetID = mapped
			}
		}
		out.Actions = append(out.Actions, a)
	}
	return out
}

func CompareDecisions(original, replayed []DecisionEvent) error {
	a := FlattenDecisions(original)
	b := FlattenDecisions(replayed)
	if len(a) != len(b) {
		return fmt.Errorf("sim: replay diverged: original %d actions, replay %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			return fmt.Errorf("sim: replay diverged at action %d: %+v vs %+v", i, a[i], b[i])
		}
	}
	return nil
}

func buildPostMap(source, target *store.Store) map[string]string {
	srcPosts, err := source.Timeline(100000)
	if err != nil {
		return map[string]string{}
	}
	dstPosts, err := target.Timeline(100000)
	if err != nil {
		return map[string]string{}
	}

	key := func(p domain.PostView) string {
		return p.Handle + "|" + string(p.Kind) + "|" + p.Text
	}

	byKey := map[string][]string{}
	for i := len(dstPosts) - 1; i >= 0; i-- {
		k := key(dstPosts[i])
		byKey[k] = append(byKey[k], dstPosts[i].ID)
	}

	used := map[string]int{}
	out := map[string]string{}
	for i := len(srcPosts) - 1; i >= 0; i-- {
		k := key(srcPosts[i])
		idx := used[k]
		if idx < len(byKey[k]) {
			out[srcPosts[i].ID] = byKey[k][idx]
			used[k]++
		}
	}
	return out
}

func buildAccountMap(source, target *store.Store) map[string]string {
	srcAccounts, err := source.ListAccounts()
	if err != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	for _, a := range srcAccounts {
		if t, err := target.AccountByHandle(a.Handle); err == nil {
			out[a.ID] = t.ID
		}
	}
	return out
}

func SortedHandles(events []DecisionEvent) []string {
	seen := map[string]bool{}
	var out []string
	for _, ev := range events {
		if !seen[ev.Handle] {
			seen[ev.Handle] = true
			out = append(out, ev.Handle)
		}
	}
	sort.Strings(out)
	return out
}
