package llm

import (
	"sync"
	"time"
)

type Limiter struct {
	mu sync.Mutex

	rpm int
	tpm int

	reqWindowStart time.Time
	reqCount       int

	tokWindowStart time.Time
	tokCount       int
}

func NewLimiter(rpm, tpm int) *Limiter {
	return &Limiter{rpm: rpm, tpm: tpm}
}

func (l *Limiter) roll(now time.Time) {
	if l.reqWindowStart.IsZero() || now.Sub(l.reqWindowStart) >= time.Minute {
		l.reqWindowStart = now
		l.reqCount = 0
	}
	if l.tokWindowStart.IsZero() || now.Sub(l.tokWindowStart) >= time.Minute {
		l.tokWindowStart = now
		l.tokCount = 0
	}
}

func (l *Limiter) Allow(tokens int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll(now)
	if l.rpm > 0 && l.reqCount+1 > l.rpm {
		return false
	}
	if l.tpm > 0 && tokens > 0 && l.tokCount+tokens > l.tpm {
		return false
	}
	return true
}

func (l *Limiter) Record(tokens int, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll(now)
	l.reqCount++
	if tokens > 0 {
		l.tokCount += tokens
	}
}

func (l *Limiter) RemainingRequests(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll(now)
	if l.rpm <= 0 {
		return -1
	}
	return l.rpm - l.reqCount
}

func (l *Limiter) RemainingTokens(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll(now)
	if l.tpm <= 0 {
		return -1
	}
	return l.tpm - l.tokCount
}
