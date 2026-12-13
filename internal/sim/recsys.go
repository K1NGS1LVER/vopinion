package sim

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"time"

	"vopinion/internal/domain"
)

type ScoredPost struct {
	Post  domain.PostView
	Score float64
	Parts map[string]float64
}

type RankContext struct {
	ViewerID  string
	Following map[string]bool
	Affinity  map[string]float64
	Persona   domain.Persona
	Now       time.Time
	Limit     int
	Seed      int64
}

type Recsys interface {
	Name() string
	Rank(posts []domain.PostView, ctx RankContext) []ScoredPost
}

func NewRecsys(name string) (Recsys, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "mixed":
		return Mixed{}, nil
	case "hot":
		return Hot{}, nil
	case "chronological", "chrono":
		return Chronological{}, nil
	case "random":
		return Random{}, nil
	case "interest":
		return Interest{}, nil
	default:
		return nil, fmt.Errorf("recsys: unknown strategy %q", name)
	}
}

const (
	recencyHalfLife = 2 * time.Hour
	engagementScale = 50.0
)

func recencyScore(t, now time.Time) float64 {
	hours := now.Sub(t).Hours()
	if hours < 0 {
		hours = 0
	}
	return math.Pow(0.5, hours/recencyHalfLife.Hours())
}

func engagementScore(p domain.PostView) float64 {
	raw := float64(p.LikeCount*2 + p.RepostCount*3 + p.ReplyCount*4)
	if raw <= 0 {
		return 0
	}
	return math.Log1p(raw) / math.Log1p(engagementScale)
}

func affinityScore(authorID string, ctx RankContext) float64 {
	score := 0.0
	if ctx.Following[authorID] {
		score = 1
	}
	if a, ok := ctx.Affinity[authorID]; ok && a > 0 {
		score += math.Min(1, a/5)
	}
	if score > 1 {
		score = 1
	}
	return score
}

func interestScore(text string, p domain.Persona) float64 {
	keywords := map[string]bool{}
	addWords := func(s string) {
		for _, t := range words(s) {
			keywords[t] = true
		}
	}
	addWords(p.Occupation)
	for _, s := range p.Skills {
		addWords(s)
	}
	for _, s := range p.Goals {
		addWords(s)
	}
	for topic := range p.Stances {
		addWords(strings.ReplaceAll(topic, "_", " "))
	}
	if len(keywords) == 0 {
		return 0
	}
	tokens := words(text)
	if len(tokens) == 0 {
		return 0
	}
	hit := 0
	for _, t := range tokens {
		if keywords[t] {
			hit++
		}
	}
	if hit == 0 {
		return 0
	}
	return math.Min(1, float64(hit)/3)
}

func words(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	out := fields[:0]
	for _, f := range fields {
		if len(f) >= 3 {
			out = append(out, f)
		}
	}
	return out
}

func sortScored(scored []ScoredPost) {
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score == scored[j].Score {
			return scored[i].Post.ID < scored[j].Post.ID
		}
		return scored[i].Score > scored[j].Score
	})
}

type Mixed struct{}

func (Mixed) Name() string { return "mixed" }

func (Mixed) Rank(posts []domain.PostView, ctx RankContext) []ScoredPost {
	scored := make([]ScoredPost, 0, len(posts))
	for _, p := range posts {
		parts := map[string]float64{
			"recency":    recencyScore(p.CreatedAt, ctx.Now),
			"affinity":   affinityScore(p.AuthorID, ctx),
			"engagement": engagementScore(p),
			"interest":   interestScore(p.Text, ctx.Persona),
		}
		score := 0.45*parts["recency"] + 0.25*parts["affinity"] +
			0.20*parts["engagement"] + 0.10*parts["interest"]
		scored = append(scored, ScoredPost{Post: p, Score: score, Parts: parts})
	}
	sortScored(scored)
	scored = applyDiversity(scored)
	scored = applyDiscovery(scored, ctx)
	return truncate(scored, ctx.Limit)
}

type Hot struct{}

func (Hot) Name() string { return "hot" }

func (Hot) Rank(posts []domain.PostView, ctx RankContext) []ScoredPost {
	scored := make([]ScoredPost, 0, len(posts))
	for _, p := range posts {
		parts := map[string]float64{
			"recency":    recencyScore(p.CreatedAt, ctx.Now),
			"engagement": engagementScore(p),
		}
		score := 0.7*parts["engagement"] + 0.3*parts["recency"]
		scored = append(scored, ScoredPost{Post: p, Score: score, Parts: parts})
	}
	sortScored(scored)
	return truncate(scored, ctx.Limit)
}

type Interest struct{}

func (Interest) Name() string { return "interest" }

func (Interest) Rank(posts []domain.PostView, ctx RankContext) []ScoredPost {
	scored := make([]ScoredPost, 0, len(posts))
	for _, p := range posts {
		parts := map[string]float64{
			"affinity": affinityScore(p.AuthorID, ctx),
			"interest": interestScore(p.Text, ctx.Persona),
		}
		score := 0.5*parts["affinity"] + 0.5*parts["interest"]
		scored = append(scored, ScoredPost{Post: p, Score: score, Parts: parts})
	}
	sortScored(scored)
	return truncate(scored, ctx.Limit)
}

type Chronological struct{}

func (Chronological) Name() string { return "chronological" }

func (Chronological) Rank(posts []domain.PostView, ctx RankContext) []ScoredPost {
	scored := make([]ScoredPost, 0, len(posts))
	for _, p := range posts {
		scored = append(scored, ScoredPost{Post: p, Score: float64(p.CreatedAt.Unix())})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Post.CreatedAt.Equal(scored[j].Post.CreatedAt) {
			return scored[i].Post.RowID > scored[j].Post.RowID
		}
		return scored[i].Post.CreatedAt.After(scored[j].Post.CreatedAt)
	})
	return truncate(scored, ctx.Limit)
}

type Random struct{}

func (Random) Name() string { return "random" }

func (Random) Rank(posts []domain.PostView, ctx RankContext) []ScoredPost {
	scored := make([]ScoredPost, 0, len(posts))
	for _, p := range posts {
		h := fnv.New64a()
		_, _ = fmt.Fprintf(h, "%s:%d", p.ID, ctx.Seed)
		scored = append(scored, ScoredPost{Post: p, Score: float64(h.Sum64() % 1_000_000)})
	}
	sortScored(scored)
	return truncate(scored, ctx.Limit)
}

func applyDiversity(in []ScoredPost) []ScoredPost {
	if len(in) < 3 {
		return in
	}

	order := make([]string, 0, len(in))
	queues := make(map[string][]ScoredPost, len(in))
	for _, s := range in {
		author := s.Post.AuthorID
		if _, ok := queues[author]; !ok {
			order = append(order, author)
		}
		queues[author] = append(queues[author], s)
	}

	out := make([]ScoredPost, 0, len(in))
	last := ""
	run := 0

	for len(out) < len(in) {
		best := ""
		bestRemaining := -1
		for _, author := range order {
			remaining := len(queues[author])
			if remaining == 0 {
				continue
			}
			if author == last && run >= 2 {
				continue
			}
			if remaining > bestRemaining {
				best = author
				bestRemaining = remaining
			}
		}
		if best == "" {
			for _, author := range order {
				if len(queues[author]) > 0 {
					best = author
					break
				}
			}
		}

		s := queues[best][0]
		queues[best] = queues[best][1:]

		if best == last {
			run++
		} else {
			last = best
			run = 1
		}
		out = append(out, s)
	}
	return out
}

func applyDiscovery(in []ScoredPost, ctx RankContext) []ScoredPost {
	limit := ctx.Limit
	if limit <= 0 || len(ctx.Following) == 0 {
		return in
	}
	target := int(math.Ceil(float64(limit) * 0.15))
	if target == 0 {
		return in
	}

	var inNet, outNet []ScoredPost
	for _, s := range in {
		if ctx.Following[s.Post.AuthorID] {
			inNet = append(inNet, s)
		} else {
			outNet = append(outNet, s)
		}
	}
	if len(inNet) == 0 || len(outNet) == 0 {
		return in
	}

	step := limit / target
	if step < 1 {
		step = 1
	}
	out := make([]ScoredPost, 0, len(in))
	used := 0
	for i, s := range inNet {
		if used < target && used < len(outNet) && i%step == step-1 {
			out = append(out, outNet[used])
			used++
		}
		out = append(out, s)
	}
	for used < target && used < len(outNet) {
		out = append(out, outNet[used])
		used++
	}
	for _, s := range outNet[used:] {
		out = append(out, s)
	}
	return out
}

func truncate(s []ScoredPost, limit int) []ScoredPost {
	if limit > 0 && len(s) > limit {
		return s[:limit]
	}
	return s
}
