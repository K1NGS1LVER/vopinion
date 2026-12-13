package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Cloudflare struct {
	AccountID string
	Token     string
	HTTP      *http.Client
}

func (c Cloudflare) Name() string { return "cloudflare" }

func (c Cloudflare) Generate(ctx context.Context, prompt string) (Result, error) {
	if c.AccountID == "" || c.Token == "" {
		return Result{}, fmt.Errorf("cloudflare: missing account id or token")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 90 * time.Second}
	}

	payload, err := json.Marshal(map[string]any{"prompt": prompt})
	if err != nil {
		return Result{}, err
	}
	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/run/@cf/black-forest-labs/flux-1-schnell",
		c.AccountID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := hc.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("cloudflare: request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Result{}, fmt.Errorf("cloudflare: read: %w", err)
	}
	if resp.StatusCode >= 400 {
		return Result{}, fmt.Errorf("cloudflare: status %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	if len(body) == 0 {
		return Result{}, fmt.Errorf("cloudflare: empty image")
	}

	mime := resp.Header.Get("Content-Type")
	if mime == "" || mime == "application/json" {
		mime = "image/png"
	}
	return Result{Bytes: body, Mime: mime, Generator: "cloudflare", Width: 1024, Height: 1024}, nil
}

type Together struct {
	APIKey string
	Model  string
	HTTP   *http.Client
}

func (t Together) Name() string { return "together" }

func (t Together) Generate(ctx context.Context, prompt string) (Result, error) {
	if t.APIKey == "" {
		return Result{}, fmt.Errorf("together: missing api key")
	}
	model := t.Model
	if model == "" {
		model = "black-forest-labs/FLUX.1-schnell"
	}
	hc := t.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 120 * time.Second}
	}

	payload, err := json.Marshal(map[string]any{
		"model":           model,
		"prompt":          prompt,
		"width":           1024,
		"height":          1024,
		"steps":           4,
		"n":               1,
		"response_format": "b64_json",
	})
	if err != nil {
		return Result{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.together.xyz/v1/images/generations", bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.APIKey)

	resp, err := hc.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("together: request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		return Result{}, fmt.Errorf("together: read: %w", err)
	}
	if resp.StatusCode >= 400 {
		return Result{}, fmt.Errorf("together: status %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var parsed struct {
		Data []struct {
			B64      string `json:"b64_json"`
			MimeType string `json:"mime_type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Result{}, fmt.Errorf("together: decode: %w", err)
	}
	if len(parsed.Data) == 0 || parsed.Data[0].B64 == "" {
		return Result{}, fmt.Errorf("together: empty image")
	}

	decoded, err := decodeBase64(parsed.Data[0].B64)
	if err != nil {
		return Result{}, fmt.Errorf("together: base64: %w", err)
	}
	mime := parsed.Data[0].MimeType
	if mime == "" {
		mime = "image/png"
	}
	return Result{Bytes: decoded, Mime: mime, Generator: "together", Width: 1024, Height: 1024}, nil
}

func decodeBase64(s string) ([]byte, error) {
	if idx := strings.Index(s, "base64,"); idx >= 0 {
		s = s[idx+len("base64,"):]
	}
	return base64.StdEncoding.DecodeString(s)
}
