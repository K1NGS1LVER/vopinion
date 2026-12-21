package sim

import (
	"fmt"
	"strings"
	"time"

	"vopinion/internal/domain"
)

func RenderDigest(posts []domain.PostView, now time.Time) string {
	var b strings.Builder
	for _, p := range posts {
		b.WriteString(PostLine(p, now))
		b.WriteByte('\n')
	}
	return b.String()
}

func RenderDigestLimited(posts []domain.PostView, now time.Time, maxTokens int) (string, int, bool) {
	var b strings.Builder
	used := 0
	for _, p := range posts {
		line := PostLine(p, now) + "\n"
		cost := EstimateTokens(line)
		if maxTokens > 0 && used+cost > maxTokens {
			return b.String(), used, true
		}
		b.WriteString(line)
		used += cost
	}
	return b.String(), used, false
}

func PostLine(p domain.PostView, now time.Time) string {
	text := strings.ReplaceAll(p.Text, "\n", " ")
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 220 {
		text = text[:217] + "..."
	}

	kind := string(p.AccountKind)
	counts := ""
	if p.LikeCount+p.ReplyCount+p.RepostCount > 0 {
		counts = fmt.Sprintf(" ♥%d ↺%d 💬%d", p.LikeCount, p.RepostCount, p.ReplyCount)
	}

	parent := ""
	if p.ParentID != "" {
		parent = " re:" + p.ParentID
	}

	tag := ""
	if p.Kind == domain.PostTask {
		tag = "[task] "
	}

	return fmt.Sprintf("[%s] @%s (%s, %s)%s%s %s%s",
		p.ID, p.Handle, kind, ageString(now, p.CreatedAt), parent, counts, tag, text)
}

func ageString(now, t time.Time) string {
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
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

func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	return len(s)/4 + 1
}
