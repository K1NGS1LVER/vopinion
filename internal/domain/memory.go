package domain

import "time"

type MemoryKind string

const (
	MemoryObservation MemoryKind = "observation"
	MemoryAction      MemoryKind = "action"
	MemoryReflection  MemoryKind = "reflection"
)

type Memory struct {
	ID          string
	AccountID   string
	Kind        MemoryKind
	Text        string
	PostID      string
	Importance  float64
	Embedding   []float32
	Tick        int64
	CreatedAt   time.Time
	LastAccess  time.Time
	AccessCount int
}
