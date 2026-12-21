package sim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/embed"
	"vopinion/internal/llm"
	"vopinion/internal/media"
	"vopinion/internal/store"
)

type Completer interface {
	Complete(ctx context.Context, req llm.Request, opts llm.CallOptions) (llm.Response, error)
}

type Deps struct {
	Store         *store.Store
	LLM           Completer
	Embedder      embed.Embedder
	Media         *media.Queue
	Now           func() time.Time
	Allow         func(domain.Action) (bool, string)
	MaxPerceive   int
	MaxMemories   int
	MaxActions    int
	MaxTokens     int
	MaxReplyDepth int
}

type AppliedAction struct {
	Action  domain.Action
	PostID  string
	Summary string
	Skipped bool
	Reason  string
}

type Result struct {
	Account   domain.Account
	Persona   domain.Persona
	Perceived []domain.PostView
	Digest    string
	Memories  []Scored
	Decision  domain.Decision
	Applied   []AppliedAction
	Usage     llm.Usage
	Warning   string
	TokensEst int
}

func (d *Deps) applyDefaults() {
	if d.MaxPerceive <= 0 {
		d.MaxPerceive = 12
	}
	if d.MaxMemories <= 0 {
		d.MaxMemories = 10
	}
	if d.MaxActions <= 0 {
		d.MaxActions = 3
	}
	if d.MaxTokens <= 0 {
		d.MaxTokens = 400
	}
	if d.MaxReplyDepth <= 0 {
		d.MaxReplyDepth = 4
	}
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Deps) RunTurn(ctx context.Context, accountID string) (Result, error) {
	if d.Store == nil {
		return Result{}, errors.New("sim: nil store")
	}
	if d.LLM == nil {
		return Result{}, errors.New("sim: nil llm")
	}
	d.applyDefaults()
	now := d.now()

	acct, err := d.Store.AccountByID(accountID)
	if err != nil {
		return Result{}, fmt.Errorf("sim: load account: %w", err)
	}

	persona, err := d.Store.PersonaByAccount(accountID)
	if errors.Is(err, sql.ErrNoRows) {
		persona = domain.Persona{AccountID: accountID, Mood: "neutral", Temperature: 0.9, BaseIntervalMin: 45}
	} else if err != nil {
		return Result{}, fmt.Errorf("sim: load persona: %w", err)
	}

	perceived, err := d.perceive(accountID)
	if err != nil {
		return Result{}, fmt.Errorf("sim: perceive: %w", err)
	}
	digest := RenderDigest(perceived, now)

	var queryVec []float32
	if d.Embedder != nil {
		if v, err := d.Embedder.Embed(ctx, digest); err == nil {
			queryVec = v
		}
	}

	all, err := d.Store.MemoriesFor(accountID, 500)
	if err != nil {
		return Result{}, fmt.Errorf("sim: load memories: %w", err)
	}
	retrieved := Retrieve(all, queryVec, now, d.MaxMemories)
	for _, r := range retrieved {
		_ = d.Store.TouchMemory(r.Memory.ID, now)
	}

	tasks, err := d.Store.TaskInbox(accountID, 8)
	if err != nil {
		return Result{}, fmt.Errorf("sim: load tasks: %w", err)
	}

	messages := BuildMessages(acct, persona, digest, retrieved, tasks, now)
	est := 0
	for _, m := range messages {
		est += EstimateTokens(m.Content)
	}

	temp := persona.Temperature
	if temp == 0 {
		temp = 0.9
	}

	result := Result{
		Account:   acct,
		Persona:   persona,
		Perceived: perceived,
		Digest:    digest,
		Memories:  retrieved,
		TokensEst: est,
	}

	resp, err := d.LLM.Complete(ctx, llm.Request{
		Messages:    messages,
		MaxTokens:   d.MaxTokens,
		Temperature: temp,
		JSON:        true,
	}, llm.CallOptions{Stakes: llm.StakesHigh, EstTokens: est})
	if err != nil {
		return result, fmt.Errorf("sim: decide: %w", err)
	}
	result.Usage = resp.Usage

	decision, decodeErr := llm.DecodeDecision(resp.Text)
	if decodeErr != nil {
		decision = domain.Decision{
			Mood:    "neutral",
			Actions: []domain.Action{{Type: domain.ActionDoNothing}},
		}
		result.Warning = decodeErr.Error()
	}
	if len(decision.Actions) > d.MaxActions {
		decision.Actions = decision.Actions[:d.MaxActions]
	}
	result.Decision = decision

	applied, err := d.ApplyDecision(ctx, acct, decision, now)
	if err != nil {
		return result, err
	}
	result.Applied = applied

	d.rememberObservation(ctx, acct.ID, perceived, now)

	return result, nil
}

func (d *Deps) ApplyDecision(ctx context.Context, agent domain.Account, decision domain.Decision, now time.Time) ([]AppliedAction, error) {
	d.applyDefaults()
	applied := make([]AppliedAction, 0, len(decision.Actions))
	taskActions := 0
	for _, a := range decision.Actions {
		if a.IsTaskAction() {
			if taskActions >= 1 {
				applied = append(applied, AppliedAction{Action: a, Skipped: true, Reason: "one task action per turn"})
				continue
			}
			taskActions++
		}
		if d.Allow != nil {
			if ok, reason := d.Allow(a); !ok {
				applied = append(applied, AppliedAction{Action: a, Skipped: true, Reason: reason})
				continue
			}
		}
		res, err := d.applyAction(agent, a, now)
		if err != nil {
			return applied, err
		}
		applied = append(applied, res)
		if !res.Skipped {
			d.rememberAction(ctx, agent.ID, res, now)
			if a.Type == domain.ActionReviewTask {
				d.rememberTaskReview(ctx, a.TaskID, agent, now)
			}
		}
	}
	return applied, nil
}

func (d *Deps) perceive(accountID string) ([]domain.PostView, error) {
	following, err := d.Store.Following(accountID)
	if err != nil {
		return nil, err
	}

	home, err := d.Store.PostsByAuthors(following, 40)
	if err != nil {
		return nil, err
	}
	mentions, err := d.Store.MentionsOf(accountID, 10)
	if err != nil {
		return nil, err
	}
	trending, err := d.Store.Trending(10)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, d.MaxPerceive)
	out := make([]domain.PostView, 0, d.MaxPerceive)
	add := func(list []domain.PostView) {
		for _, p := range list {
			if p.AuthorID == accountID || seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	add(mentions)
	add(home)
	add(trending)

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > d.MaxPerceive {
		out = out[:d.MaxPerceive]
	}
	return out, nil
}

func (d *Deps) rememberObservation(ctx context.Context, accountID string, posts []domain.PostView, now time.Time) {
	text := "I checked the timeline and it was empty."
	if len(posts) > 0 {
		text = fmt.Sprintf("I scrolled the timeline (%d posts). Latest from @%s: %s",
			len(posts), posts[0].Handle, truncateText(posts[0].Text, 120))
	}
	d.writeMemory(ctx, accountID, domain.MemoryObservation, text, 4, now)
}

func (d *Deps) rememberAction(ctx context.Context, accountID string, a AppliedAction, now time.Time) {
	text := "I " + a.Summary
	importance := 5.0
	switch a.Action.Type {
	case domain.ActionCreatePost:
		importance = 8
	case domain.ActionCreateComment, domain.ActionQuotePost:
		importance = 6
	case domain.ActionAssignTask, domain.ActionSubmitTask:
		importance = 7
	case domain.ActionClaimTask, domain.ActionReviewTask:
		importance = 6
	case domain.ActionFollow:
		importance = 4
	case domain.ActionLikePost, domain.ActionRepost:
		importance = 3
	}
	d.writeMemory(ctx, accountID, domain.MemoryAction, text, importance, now)
}

func (d *Deps) rememberTaskReview(ctx context.Context, taskID string, reviewer domain.Account, now time.Time) {
	task, err := d.Store.TaskByID(taskID)
	if err != nil || task.AssigneeID == "" {
		return
	}
	verdict := "rejected"
	if task.Status == domain.TaskDone {
		verdict = "accepted"
	}
	text := fmt.Sprintf("My task %q was %s by @%s", task.Title, verdict, reviewer.Handle)
	d.writeMemory(ctx, task.AssigneeID, domain.MemoryAction, text, 7, now)
}

func (d *Deps) writeMemory(ctx context.Context, accountID string, kind domain.MemoryKind, text string, importance float64, now time.Time) {
	m := domain.Memory{
		ID:         domain.NewID("m"),
		AccountID:  accountID,
		Kind:       kind,
		Text:       text,
		Importance: importance,
		CreatedAt:  now,
		LastAccess: now,
	}
	if d.Embedder != nil {
		if v, err := d.Embedder.Embed(ctx, text); err == nil {
			m.Embedding = v
		}
	}
	_ = d.Store.CreateMemory(m)
}
