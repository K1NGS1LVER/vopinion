package sim

import "sync"

type Rails struct {
	TargetCooldownTicks int64

	mu   sync.Mutex
	last map[string]int64
}

func NewRails(targetCooldownTicks int64) *Rails {
	return &Rails{
		TargetCooldownTicks: targetCooldownTicks,
		last:                make(map[string]int64),
	}
}

func (r *Rails) Allow(target string, tick int64) (bool, string) {
	if target == "" || r.TargetCooldownTicks <= 0 {
		return true, ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.last[target]; ok && tick-last < r.TargetCooldownTicks {
		return false, "target cooldown"
	}
	return true, ""
}

func (r *Rails) Record(target string, tick int64) {
	if target == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last[target] = tick
}

func (r *Rails) LastTouch(target string) (int64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.last[target]
	return v, ok
}
