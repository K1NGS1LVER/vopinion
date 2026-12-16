package tui

import (
	"fmt"
	"hash/fnv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

type theme struct {
	name                                  string
	text, muted, border, accent           string
	like, repost, danger, hover, avatarBg string
}

var themes = []theme{
	{
		name: "dim", text: "#f7f9f9", muted: "#8b98a5", border: "#38444d",
		accent: "#1d9bf0", like: "#f91880", repost: "#00ba7c", danger: "#f4212e",
		hover: "#1e2732",
	},
	{
		name: "light", text: "#0f1419", muted: "#536471", border: "#cfd9de",
		accent: "#1d9bf0", like: "#f91880", repost: "#00ba7c", danger: "#f4212e",
		hover: "#eff3f4",
	},
	{
		name: "dark", text: "#e7e9ea", muted: "#71767b", border: "#2f3336",
		accent: "#1d9bf0", like: "#f91880", repost: "#00ba7c", danger: "#f4212e",
		hover: "#16181c",
	},
}

var avatarPalette = []string{"#1d9bf0", "#00ba7c", "#f91880", "#ff7a00", "#7856ff", "#e0245e"}

func avatarColor(handle string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(handle)))
	return avatarPalette[int(h.Sum32())%len(avatarPalette)]
}

func initials(name, handle string) string {
	var out []rune
	for _, f := range strings.Fields(name) {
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
		if len(r) > 2 {
			r = r[:2]
		}
		out = r
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

func (t theme) fg(c string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c))
}

func (t theme) textStyle() lipgloss.Style  { return t.fg(t.text) }
func (t theme) mutedStyle() lipgloss.Style { return t.fg(t.muted) }
func (t theme) accentStyle() lipgloss.Style {
	return t.fg(t.accent).Bold(true)
}
func (t theme) boldText() lipgloss.Style {
	return t.fg(t.text).Bold(true)
}

func (t theme) avatar(handle, name string) string {
	label := fmt.Sprintf(" %-2s ", initials(name, handle))
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#0f1419")).
		Background(lipgloss.Color(avatarColor(handle))).
		Bold(true).
		Render(label)
}

func hexRGB(hex string) (int, int, int) {
	hex = strings.TrimPrefix(hex, "#")
	var r, g, b int
	if len(hex) == 6 {
		_, _ = fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b)
	}
	return r, g, b
}

func tintLine(s, hex string, w int) string {
	r, g, b := hexRGB(hex)
	bg := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
	s = strings.ReplaceAll(s, "\x1b[m", "\x1b[0m")
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+bg)
	s = bg + s
	if lipgloss.Width(s) > w {
		s = lipgloss.NewStyle().MaxWidth(w).Render(s)
	}
	if d := w - lipgloss.Width(s); d > 0 {
		s += strings.Repeat(" ", d)
	}
	return s + "\x1b[0m"
}
