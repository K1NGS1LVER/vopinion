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

// Mirrors the web oklch tokens in web/src/index.css.
var themes = []theme{
	{
		name: "dim", text: "#eff2f5", muted: "#9ea5af", border: "#394049",
		accent: "#439bf7", like: "#ed68ae", repost: "#47b777", danger: "#e85854",
		hover: "#2a3c52",
	},
	{
		name: "light", text: "#11161f", muted: "#5b616a", border: "#dadee4",
		accent: "#0462d3", like: "#bc267f", repost: "#007a3a", danger: "#d02b31",
		hover: "#e0ecfd",
	},
	{
		name: "dark", text: "#eceff2", muted: "#969ca4", border: "#272c32",
		accent: "#51a2f8", like: "#f46eb4", repost: "#4ebe7d", danger: "#f3625d",
		hover: "#162537",
	},
}

var avatarPalette = []string{"#2389e2", "#db6ea5", "#4ab074", "#e6ac3d", "#956ed2", "#eb7c33"}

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
		Foreground(lipgloss.Color("#0c121a")).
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
