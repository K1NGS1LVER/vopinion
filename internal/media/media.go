package media

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
)

type Result struct {
	Bytes     []byte
	Mime      string
	Generator string
	Width     int
	Height    int
}

type Generator interface {
	Name() string
	Generate(ctx context.Context, prompt string) (Result, error)
}

type Chain []Generator

func (c Chain) Generate(ctx context.Context, prompt string) (Result, error) {
	var lastErr error
	for _, g := range c {
		res, err := g.Generate(ctx, prompt)
		if err == nil && len(res.Bytes) > 0 {
			if res.Mime == "" {
				res.Mime = "application/octet-stream"
			}
			if res.Generator == "" {
				res.Generator = g.Name()
			}
			return res, nil
		}
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", g.Name(), err)
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no generators configured")
	}
	return Result{}, fmt.Errorf("media: all generators failed: %w", lastErr)
}

var palettes = [][3]string{
	{"#0b1020", "#4f7cff", "#ffcf6b"},
	{"#101a17", "#3ddc97", "#f2f7f5"},
	{"#1a0f14", "#ff6b8a", "#ffd479"},
	{"#121212", "#9b8cff", "#e6e8ec"},
	{"#0f1a1f", "#41c7d9", "#ffb347"},
}

type Library struct{}

func (Library) Name() string { return "library" }

func (Library) Generate(_ context.Context, prompt string) (Result, error) {
	sum := fnv.New32a()
	_, _ = sum.Write([]byte(prompt))
	seed := sum.Sum32()
	palette := palettes[int(seed)%len(palettes)]

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">`)
	fmt.Fprintf(&b, `<rect width="1024" height="1024" fill="%s"/>`, palette[0])

	for i := 0; i < 14; i++ {
		x := int(seed>>uint(i%24)) % 1024
		y := int(seed>>uint((i+7)%24)) % 900
		r := 40 + int(seed>>uint((i+3)%20))%180
		color := palette[1]
		if i%3 == 0 {
			color = palette[2]
		}
		opacity := 0.12 + float64(int(seed>>uint(i%16))%60)/100
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%d" fill="%s" opacity="%.2f"/>`,
			x, y, r, color, opacity)
	}

	fmt.Fprintf(&b, `<text x="48" y="972" font-family="ui-monospace, monospace" font-size="26" fill="#ffffff" opacity="0.8">%s</text>`,
		escapeXML(clip(prompt, 64)))
	b.WriteString(`</svg>`)

	return Result{
		Bytes:     []byte(b.String()),
		Mime:      "image/svg+xml",
		Generator: "library",
		Width:     1024,
		Height:    1024,
	}, nil
}

func escapeXML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
