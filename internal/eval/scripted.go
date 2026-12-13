package eval

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"vopinion/internal/llm"
)

var scriptedPostID = regexp.MustCompile(`\[(p_[0-9a-f]+)\]`)

type Scripted struct {
	mu    sync.Mutex
	calls int
}

func NewScripted() *Scripted { return &Scripted{} }

func (s *Scripted) Complete(_ context.Context, req llm.Request, _ llm.CallOptions) (llm.Response, error) {
	s.mu.Lock()
	s.calls++
	n := s.calls
	s.mu.Unlock()

	prompt := ""
	if len(req.Messages) > 0 {
		prompt = req.Messages[len(req.Messages)-1].Content
	}
	ids := scriptedPostID.FindAllStringSubmatch(prompt, 6)

	actions := []string{
		fmt.Sprintf(
			`{"type":"CREATE_POST","text":"scripted note %d: latency is a queueing problem, not a model problem"}`, n),
	}

	if len(ids) > 0 {
		actions = append(actions,
			fmt.Sprintf(`{"type":"LIKE_POST","post_id":%q}`, ids[n%len(ids)][1]))
	}
	if len(ids) > 1 && n%3 == 0 {
		actions = append(actions,
			fmt.Sprintf(`{"type":"CREATE_COMMENT","post_id":%q,"text":"scripted reply %d, with a different take"}`, ids[(n+1)%len(ids)][1], n))
	}
	if len(ids) > 2 && n%5 == 0 {
		actions = append(actions,
			fmt.Sprintf(`{"type":"QUOTE_POST","post_id":%q,"text":"quoting this because it deserves a wider audience"}`, ids[(n+2)%len(ids)][1]))
	}

	text := fmt.Sprintf(`{"mood":"steady","actions":[%s],"note":"scripted"}`, strings.Join(actions, ","))
	return llm.Response{
		Text:     text,
		Usage:    llm.Usage{InputTokens: 420, OutputTokens: 64},
		Provider: "scripted",
		Model:    "scripted-v1",
	}, nil
}
