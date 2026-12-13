package media

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Command struct {
	Bin  string
	Args []string
	Dir  string
}

func (c Command) Name() string { return "local" }

func (c Command) Generate(ctx context.Context, prompt string) (Result, error) {
	if c.Bin == "" {
		return Result{}, fmt.Errorf("local: no command configured")
	}

	dir := c.Dir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, err
	}
	tmp, err := os.MkdirTemp(dir, "run-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmp)

	out := filepath.Join(tmp, "out.png")
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		a = strings.ReplaceAll(a, "{prompt}", prompt)
		a = strings.ReplaceAll(a, "{out}", out)
		args[i] = a
	}

	cmd := exec.CommandContext(ctx, c.Bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Result{}, fmt.Errorf("local: %v: %s", err, clip(stderr.String(), 200))
	}

	data, err := os.ReadFile(out)
	if err != nil {
		return Result{}, fmt.Errorf("local: read output: %w", err)
	}
	return Result{
		Bytes:     data,
		Mime:      mimeForExt(out),
		Generator: "local",
		Width:     1024,
		Height:    1024,
	}, nil
}

func mimeForExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg":
		return "image/svg+xml"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
