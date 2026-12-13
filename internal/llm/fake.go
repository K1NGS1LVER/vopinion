package llm

import (
	"context"
	"sync"
)

type Fake struct {
	Name      string
	Responses []Response
	Errors    []error

	mu    sync.Mutex
	Calls int
}

func (f *Fake) Provider() string { return f.Name }

func (f *Fake) Complete(ctx context.Context, req Request) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	i := f.Calls
	f.Calls++

	if i < len(f.Errors) && f.Errors[i] != nil {
		return Response{}, f.Errors[i]
	}

	var resp Response
	switch {
	case i < len(f.Responses):
		resp = f.Responses[i]
	case len(f.Responses) > 0:
		resp = f.Responses[len(f.Responses)-1]
	default:
		resp = Response{
			Text:  `{"mood":"neutral","actions":[{"type":"DO_NOTHING"}]}`,
			Usage: Usage{InputTokens: 10, OutputTokens: 4},
		}
	}
	if resp.Provider == "" {
		resp.Provider = f.Name
	}
	if resp.Model == "" {
		resp.Model = req.Model
	}
	return resp, nil
}

func (f *Fake) CallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Calls
}
