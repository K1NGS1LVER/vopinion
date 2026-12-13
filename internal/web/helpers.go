package web

import (
	"fmt"
	"time"
)

func age(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func strategies() []string {
	return []string{"mixed", "hot", "chronological", "random", "interest"}
}

func stateWord(running bool) string {
	if running {
		return "running"
	}
	return "paused"
}
