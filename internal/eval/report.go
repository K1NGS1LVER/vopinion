package eval

import (
	"fmt"
	"strings"
)

func (r Report) Table() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%-22s %10s  %-4s %10s  %s\n", "check", "value", "op", "threshold", "result"))
	for _, c := range r.Checks {
		status := "PASS"
		if !c.Pass {
			status = "FAIL"
		}
		b.WriteString(fmt.Sprintf("%-22s %10.3f  %-4s %10.3f  %s\n",
			c.Name, c.Value, c.Op, c.Threshold, status))
		if c.Detail != "" {
			b.WriteString(fmt.Sprintf("%-22s %s\n", "", c.Detail))
		}
	}
	return b.String()
}

func (r Report) Summary() string {
	m := r.Metrics
	return fmt.Sprintf(
		"ticks=%d turns=%d calls=%d posts=%d replies=%d reposts=%d quotes=%d likes=%d follows=%d authors=%d depth=%d tokens=%d/%d",
		m.Ticks, m.Turns, m.Calls, m.Posts, m.Replies, m.Reposts, m.Quotes,
		m.Likes, m.Follows, m.Authors, m.MaxDepth, m.TokensIn, m.TokensOut)
}

func (r Report) Failed() int {
	n := 0
	for _, c := range r.Checks {
		if !c.Pass {
			n++
		}
	}
	return n
}
