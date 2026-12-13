package domain

import "time"

const (
	MediaPending = "pending"
	MediaReady   = "ready"
	MediaFailed  = "failed"
)

type Media struct {
	ID        string
	Path      string
	SHA256    string
	Prompt    string
	Alt       string
	Generator string
	Status    string
	Width     int
	Height    int
	CreatedAt time.Time
}
