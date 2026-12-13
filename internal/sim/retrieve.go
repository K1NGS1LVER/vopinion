package sim

import (
	"math"
	"sort"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
)

type Scored struct {
	Memory domain.Memory
	Score  float64
}

const (
	recencyDecay     = 0.995
	recencyWeight    = 1.0
	importanceWeight = 1.0
	relevanceWeight  = 1.0
)

func Retrieve(memories []domain.Memory, query []float32, now time.Time, k int) []Scored {
	if k <= 0 {
		k = 10
	}
	scored := make([]Scored, 0, len(memories))
	for _, m := range memories {
		scored = append(scored, Scored{Memory: m, Score: ScoreMemory(m, query, now)})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score == scored[j].Score {
			return scored[i].Memory.CreatedAt.After(scored[j].Memory.CreatedAt)
		}
		return scored[i].Score > scored[j].Score
	})
	if len(scored) > k {
		scored = scored[:k]
	}
	return scored
}

func ScoreMemory(m domain.Memory, query []float32, now time.Time) float64 {
	ref := m.LastAccess
	if ref.IsZero() {
		ref = m.CreatedAt
	}
	hours := now.Sub(ref).Hours()
	if hours < 0 {
		hours = 0
	}
	recency := math.Pow(recencyDecay, hours)

	importance := m.Importance / 10
	if importance < 0 {
		importance = 0
	}
	if importance > 1 {
		importance = 1
	}

	relevance := embed.Cosine(query, m.Embedding)

	return recencyWeight*recency + importanceWeight*importance + relevanceWeight*relevance
}
