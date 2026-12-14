package web

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
	"unicode"

	"vopinion/internal/domain"
)

const themeCookie = "vp_theme"

type navItem struct {
	Label  string
	Href   string
	Icon   string
	Active bool
}

type railData struct {
	Trending    []domain.PostView
	Suggestions []domain.Account
	Sim         domain.SimState
	TokensIn    int
	TokensOut   int
	Calls       int
}

type pageData struct {
	User   *domain.Account
	Active string
	Theme  string
	Nav    []navItem
	Rail   railData
}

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

func absoluteTime(t time.Time) string {
	return t.Format("3:04 PM · Jan 2, 2006")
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

func navClass(active bool) string {
	if active {
		return "nav-item active"
	}
	return "nav-item"
}

func themeFromCookie(value string) string {
	switch value {
	case "light", "dim", "dark":
		return value
	}
	return "dim"
}

func avatarClass(handle string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(handle)))
	return fmt.Sprintf("av-%d", int(h.Sum32())%6)
}

func initials(name, handle string) string {
	fields := strings.Fields(name)
	var out []rune
	for _, f := range fields {
		for _, r := range f {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				out = append(out, unicode.ToUpper(r))
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		r := []rune(strings.ToUpper(handle))
		if len(r) >= 2 {
			return string(r[:2])
		}
		if len(r) == 1 {
			return string(r)
		}
		return "?"
	}
	return string(out)
}

func formatCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 10_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	default:
		return fmt.Sprint(n)
	}
}

func clipText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func profileHref(user *domain.Account) string {
	if user == nil {
		return "/login"
	}
	return "/u/" + user.Handle
}
