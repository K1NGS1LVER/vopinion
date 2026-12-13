package sim

import (
	"container/heap"
	"math/rand/v2"
	"sort"
)

type AgentSpec struct {
	ID           string
	Handle       string
	Extraversion float64
}

type schedEntry struct {
	spec  AgentSpec
	due   int64
	index int
}

type schedHeap []*schedEntry

func (h schedHeap) Len() int { return len(h) }
func (h schedHeap) Less(i, j int) bool {
	if h[i].due == h[j].due {
		return h[i].spec.ID < h[j].spec.ID
	}
	return h[i].due < h[j].due
}
func (h schedHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *schedHeap) Push(x any) {
	e := x.(*schedEntry)
	e.index = len(*h)
	*h = append(*h, e)
}
func (h *schedHeap) Pop() any {
	old := *h
	n := len(old)
	e := old[n-1]
	old[n-1] = nil
	*h = old[:n-1]
	return e
}

type Scheduler struct {
	specs     []AgentSpec
	h         schedHeap
	rng       *rand.Rand
	baseTicks int
}

func NewScheduler(specs []AgentSpec, seed int64, baseTicks int) *Scheduler {
	if baseTicks <= 0 {
		baseTicks = 45
	}
	s := &Scheduler{
		specs:     append([]AgentSpec(nil), specs...),
		rng:       rand.New(rand.NewPCG(uint64(seed), uint64(seed)<<1|1)),
		baseTicks: baseTicks,
	}
	sort.Slice(s.specs, func(i, j int) bool {
		if s.specs[i].Handle == s.specs[j].Handle {
			return s.specs[i].ID < s.specs[j].ID
		}
		return s.specs[i].Handle < s.specs[j].Handle
	})
	for i, spec := range s.specs {
		heap.Push(&s.h, &schedEntry{spec: spec, due: int64(i + 1)})
	}
	return s
}

func (s *Scheduler) Due(tick int64) []AgentSpec {
	var out []AgentSpec
	for s.h.Len() > 0 && s.h[0].due <= tick {
		e := heap.Pop(&s.h).(*schedEntry)
		out = append(out, e.spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Handle == out[j].Handle {
			return out[i].ID < out[j].ID
		}
		return out[i].Handle < out[j].Handle
	})
	return out
}

func (s *Scheduler) Reschedule(spec AgentSpec, tick int64, acted bool) {
	mean := float64(s.baseTicks) * (1.4 - spec.Extraversion)
	if acted {
		mean *= 0.7
	} else {
		mean *= 1.3
	}
	if mean < 1 {
		mean = 1
	}
	jitter := 0.6 + s.rng.Float64()*0.8
	gap := int64(mean * jitter)
	if gap < 1 {
		gap = 1
	}
	heap.Push(&s.h, &schedEntry{spec: spec, due: tick + gap})
}

func (s *Scheduler) Pending() int { return s.h.Len() }
