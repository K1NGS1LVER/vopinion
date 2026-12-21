package eval

import (
	"context"
	"fmt"
	"sync"

	"vopinion/internal/domain"
	"vopinion/internal/llm"
	"vopinion/internal/sim"
	"vopinion/internal/store"
)

type Metrics struct {
	Ticks           int `json:"ticks"`
	Turns           int `json:"turns"`
	Calls           int `json:"calls"`
	ProposedActions int `json:"proposed_actions"`
	AppliedActions  int `json:"applied_actions"`
	SkippedActions  int `json:"skipped_actions"`
	JSONErrors      int `json:"json_errors"`
	TokensIn        int `json:"tokens_in"`
	TokensOut       int `json:"tokens_out"`

	Posts               int `json:"posts"`
	Replies             int `json:"replies"`
	Reposts             int `json:"reposts"`
	Quotes              int `json:"quotes"`
	Likes               int `json:"likes"`
	Follows             int `json:"follows"`
	Authors             int `json:"authors"`
	MaxDepth            int `json:"max_depth"`
	SelfReplies         int `json:"self_replies"`
	DuplicateReplyPairs int `json:"duplicate_reply_pairs"`
	MaxRepliesToOnePost int `json:"max_replies_to_one_post"`

	AgentPostsChecked          int `json:"agent_posts_checked"`
	UnverifiedAgentPosts       int `json:"unverified_agent_posts"`
	MaxAmplificationsToOnePost int `json:"max_amplifications_to_one_post"`

	Tasks                    int     `json:"tasks"`
	TasksOpen                int     `json:"tasks_open"`
	TasksClaimed             int     `json:"tasks_claimed"`
	TasksSubmitted           int     `json:"tasks_submitted"`
	TasksDone                int     `json:"tasks_done"`
	TasksRejected            int     `json:"tasks_rejected"`
	TaskMaxDepth             int     `json:"task_max_depth"`
	TaskOrphans              int     `json:"task_orphans"`
	TasksBlocked             int     `json:"tasks_blocked"`
	TasksReady               int     `json:"tasks_ready"`
	TaskDependencyViolations int     `json:"task_dependency_violations"`
	TaskCompletionRate       float64 `json:"task_completion_rate"`
	TokensPerCompletedTask   float64 `json:"tokens_per_completed_task"`

	TextDiversity              float64 `json:"text_diversity"`
	ActionSuccess              float64 `json:"action_success"`
	JSONValidity               float64 `json:"json_validity"`
	ReplyConcentration         float64 `json:"reply_concentration"`
	TokensPerTurn              float64 `json:"tokens_per_turn"`
	MetaLanguage               int     `json:"meta_language"`
	StanceDiversity            float64 `json:"stance_diversity"`
	AmplificationConcentration float64 `json:"amplification_concentration"`
}

type Check struct {
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	Pass      bool    `json:"pass"`
	Detail    string  `json:"detail,omitempty"`
}

type Report struct {
	Metrics Metrics `json:"metrics"`
	Checks  []Check `json:"checks"`
	Pass    bool    `json:"pass"`
}

type Recorder struct {
	inner sim.Completer

	mu       sync.Mutex
	calls    int
	proposed int
	jsonErrs int
	tokIn    int
	tokOut   int
}

func NewRecorder(inner sim.Completer) *Recorder {
	return &Recorder{inner: inner}
}

func (r *Recorder) Complete(ctx context.Context, req llm.Request, opts llm.CallOptions) (llm.Response, error) {
	resp, err := r.inner.Complete(ctx, req, opts)
	if err != nil {
		return resp, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.tokIn += resp.Usage.InputTokens
	r.tokOut += resp.Usage.OutputTokens

	decision, derr := llm.DecodeDecision(resp.Text)
	if derr != nil {
		r.jsonErrs++
		return resp, nil
	}
	for _, a := range decision.Actions {
		if a.Type != domain.ActionDoNothing {
			r.proposed++
		}
	}
	return resp, nil
}

func (r *Recorder) Stats() (calls, proposed, jsonErrs, tokIn, tokOut int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, r.proposed, r.jsonErrs, r.tokIn, r.tokOut
}

func Run(ctx context.Context, st *store.Store, engine *sim.Engine, rec *Recorder, ticks int) (Report, error) {
	if st == nil {
		return Report{}, fmt.Errorf("eval: nil store")
	}
	if ticks > 0 && engine == nil {
		return Report{}, fmt.Errorf("eval: nil engine with ticks=%d", ticks)
	}
	m := Metrics{Ticks: ticks}

	for i := 0; i < ticks; i++ {
		res, err := engine.Step(ctx)
		if err != nil {
			return Report{}, err
		}
		m.Turns += res.Turns
		m.AppliedActions += res.Actions
		m.SkippedActions += res.Skipped
	}

	calls, proposed, jsonErrs, tokIn, tokOut := rec.Stats()
	m.Calls = calls
	m.ProposedActions = proposed
	m.JSONErrors = jsonErrs
	m.TokensIn = tokIn
	m.TokensOut = tokOut

	s, err := st.Stats()
	if err != nil {
		return Report{}, err
	}
	m.Posts = s.Posts
	m.Replies = s.Replies
	m.Reposts = s.Reposts
	m.Quotes = s.Quotes
	m.Likes = s.Likes
	m.Follows = s.Follows
	m.Authors = s.Authors
	m.MaxDepth = s.MaxDepth
	m.SelfReplies = s.SelfReplies
	m.DuplicateReplyPairs = s.DuplicateReplyPairs
	m.MaxRepliesToOnePost = s.MaxRepliesToOnePost

	checked, unverified, err := st.AgentPostVerification()
	if err != nil {
		return Report{}, err
	}
	m.AgentPostsChecked = checked
	m.UnverifiedAgentPosts = unverified

	taskStats, err := st.TaskStats()
	if err != nil {
		return Report{}, err
	}
	m.Tasks = taskStats.Total
	m.TasksOpen = taskStats.Open
	m.TasksClaimed = taskStats.Claimed
	m.TasksSubmitted = taskStats.Submitted
	m.TasksDone = taskStats.Done
	m.TasksRejected = taskStats.Rejected
	m.TaskMaxDepth = taskStats.MaxDepth
	m.TaskOrphans = taskStats.Orphans
	m.TasksBlocked = taskStats.Blocked
	m.TasksReady = taskStats.Ready
	m.TaskDependencyViolations = taskStats.DependencyViolations
	if taskStats.Total > 0 {
		m.TaskCompletionRate = float64(taskStats.Done) / float64(taskStats.Total)
	}
	if taskStats.Done > 0 {
		m.TokensPerCompletedTask = float64(tokIn+tokOut) / float64(taskStats.Done)
	}

	_, maxAmp, err := st.AmplificationStats()
	if err != nil {
		return Report{}, err
	}
	m.MaxAmplificationsToOnePost = maxAmp
	if amps := m.Reposts + m.Quotes; amps > 0 {
		m.AmplificationConcentration = float64(maxAmp) / float64(amps)
	}

	m.TextDiversity = 1
	if s.TextPosts > 0 {
		m.TextDiversity = float64(s.DistinctTexts) / float64(s.TextPosts)
	}
	if calls > 0 {
		m.JSONValidity = 1 - float64(jsonErrs)/float64(calls)
	}
	if proposed > 0 {
		m.ActionSuccess = float64(m.AppliedActions) / float64(proposed)
	}
	if s.Replies > 0 {
		m.ReplyConcentration = float64(s.MaxRepliesToOnePost) / float64(s.Replies)
	}
	if m.Turns > 0 {
		m.TokensPerTurn = float64(tokIn+tokOut) / float64(m.Turns)
	}

	posts, err := st.Timeline(500)
	if err != nil {
		return Report{}, err
	}
	m.MetaLanguage = metaViolations(posts)

	stances, err := st.AgentStances()
	if err != nil {
		return Report{}, err
	}
	m.StanceDiversity = stanceDiversity(stances)

	report := Report{Metrics: m, Checks: checks(m)}
	report.Pass = true
	for _, c := range report.Checks {
		if !c.Pass {
			report.Pass = false
		}
	}
	return report, nil
}

func checks(m Metrics) []Check {
	out := make([]Check, 0, 8)
	add := func(name string, value float64, op string, threshold float64, detail string) {
		var pass bool
		switch op {
		case ">=":
			pass = value >= threshold
		case "<=":
			pass = value <= threshold
		case "==":
			pass = value == threshold
		}
		out = append(out, Check{
			Name: name, Value: value, Op: op, Threshold: threshold, Pass: pass, Detail: detail,
		})
	}

	if m.Calls > 0 {
		add("json_validity", m.JSONValidity, ">=", 0.95,
			fmt.Sprintf("%d/%d unparseable", m.JSONErrors, m.Calls))
	}
	if m.ProposedActions > 0 {
		add("action_success", m.ActionSuccess, ">=", 0.80,
			fmt.Sprintf("%d applied / %d proposed", m.AppliedActions, m.ProposedActions))
	}
	add("self_replies", float64(m.SelfReplies), "==", 0, "")
	add("duplicate_replies", float64(m.DuplicateReplyPairs), "==", 0, "")
	add("max_reply_depth", float64(m.MaxDepth), "<=", 4, "")
	add("text_diversity", m.TextDiversity, ">=", 0.60, "")
	if m.Replies >= 5 {
		add("reply_concentration", m.ReplyConcentration, "<=", 0.50,
			fmt.Sprintf("max %d of %d replies", m.MaxRepliesToOnePost, m.Replies))
	}
	if amps := m.Reposts + m.Quotes; amps >= 4 {
		add("amplification_concentration", m.AmplificationConcentration, "<=", 0.65,
			fmt.Sprintf("max %d of %d amplifications", m.MaxAmplificationsToOnePost, amps))
	}
	add("unverified_agent_posts", float64(m.UnverifiedAgentPosts), "==", 0,
		fmt.Sprintf("%d of %d agent posts", m.UnverifiedAgentPosts, m.AgentPostsChecked))
	add("meta_language", float64(m.MetaLanguage), "==", 0, "")
	add("stance_diversity", m.StanceDiversity, ">=", 0.20, "")
	add("task_depth", float64(m.TaskMaxDepth), "<=", float64(domain.MaxTaskDepth), "")
	add("task_dependency_violations", float64(m.TaskDependencyViolations), "==", 0,
		fmt.Sprintf("%d submitted/done with unfinished blockers", m.TaskDependencyViolations))
	if m.Tasks >= 4 {
		add("task_completion", m.TaskCompletionRate, ">=", 0.50,
			fmt.Sprintf("%d/%d done", m.TasksDone, m.Tasks))
	}
	if m.Turns > 0 {
		add("tokens_per_turn", m.TokensPerTurn, "<=", 2500, "")
	}
	return out
}
