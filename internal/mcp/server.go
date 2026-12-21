package mcp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"vopinion/internal/domain"
	"vopinion/internal/sim"
	"vopinion/internal/store"
	"vopinion/internal/taskflow"
)

type server struct {
	st    *store.Store
	actor string
	flow  *taskflow.Service
}

type timelineInput struct {
	Limit     int  `json:"limit,omitempty" jsonschema:"number of posts, default 20, max 100"`
	MaxTokens int  `json:"max_tokens,omitempty" jsonschema:"approximate token budget, default 800"`
	AsJSON    bool `json:"as_json,omitempty" jsonschema:"return raw posts instead of the digest"`
}

type timelineOutput struct {
	Digest    string `json:"digest"`
	Tokens    int    `json:"tokens"`
	Truncated bool   `json:"truncated"`
}

type postInput struct {
	Text string `json:"text" jsonschema:"post text, max 280 characters"`
}

type replyInput struct {
	PostID string `json:"post_id" jsonschema:"id of the post being replied to"`
	Text   string `json:"text" jsonschema:"reply text, max 280 characters"`
}

type postOutput struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
}

type idInput struct {
	PostID string `json:"post_id" jsonschema:"post id"`
}

type searchInput struct {
	Query string `json:"query" jsonschema:"case-insensitive substring to match"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results, default 10"`
}

type followInput struct {
	Handle string `json:"handle" jsonschema:"account handle to follow, without @"`
}

type actionOutput struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type threadOutput struct {
	Digest string `json:"digest"`
	Count  int    `json:"count"`
}

type listTasksInput struct {
	Status string `json:"status,omitempty" jsonschema:"optional status filter: open, claimed, submitted, done, or rejected"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max tasks, default 20, max 100"`
}

type tasksOutput struct {
	Digest string `json:"digest"`
	Count  int    `json:"count"`
}

type getTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"task id to read"`
}

type taskDetailOutput struct {
	Digest string `json:"digest"`
}

type recommendAssigneesInput struct {
	TaskID string `json:"task_id" jsonschema:"task id to find assignees for"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max candidates, default 3, max 10"`
}

type recommendAssigneesOutput struct {
	Digest string `json:"digest"`
	Count  int    `json:"count"`
}

type assignTaskInput struct {
	Title        string   `json:"title" jsonschema:"task title"`
	Text         string   `json:"text,omitempty" jsonschema:"optional task details"`
	Assignee     string   `json:"assignee,omitempty" jsonschema:"assignee handle without @; omit for an open task"`
	ParentTaskID string   `json:"parent_task_id,omitempty" jsonschema:"optional parent task id for delegation"`
	BlockedBy    []string `json:"blocked_by,omitempty" jsonschema:"optional task ids that must be done before this task can be claimed or submitted"`
	Skills       []string `json:"skills,omitempty" jsonschema:"optional required skills for the task, max 5"`
}

type claimTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"open task id to claim"`
}

type submitTaskInput struct {
	TaskID        string `json:"task_id" jsonschema:"claimed task id assigned to you"`
	Text          string `json:"text" jsonschema:"result of the work"`
	ArtifactURL   string `json:"artifact_url,omitempty" jsonschema:"optional http(s) URL for the deliverable"`
	ArtifactLabel string `json:"artifact_label,omitempty" jsonschema:"optional short label for the deliverable"`
}

type reviewTaskInput struct {
	TaskID  string `json:"task_id" jsonschema:"submitted task id you created"`
	Approve *bool  `json:"approve" jsonschema:"true to accept, false to reject"`
	Text    string `json:"text,omitempty" jsonschema:"optional review note"`
}

type reopenTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"rejected task id you created"`
}

type bidTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"open task id to bid on"`
	Text   string `json:"text" jsonschema:"short pitch for why you should get the task"`
}

type bidTaskOutput struct {
	ID      string `json:"id"`
	TaskID  string `json:"task_id"`
	Bidder  string `json:"bidder"`
	Status  string `json:"status"`
	Pitch   string `json:"pitch"`
	Message string `json:"message"`
}

type awardTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"open task id you created"`
	Bidder string `json:"bidder" jsonschema:"bidder handle without @"`
}

type taskOutput struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Status        string   `json:"status"`
	Creator       string   `json:"creator"`
	Assignee      string   `json:"assignee,omitempty"`
	Blocked       bool     `json:"blocked"`
	BlockedBy     []string `json:"blocked_by,omitempty"`
	Skills        []string `json:"skills,omitempty"`
	ArtifactURL   string   `json:"artifact_url,omitempty"`
	ArtifactLabel string   `json:"artifact_label,omitempty"`
	PostID        string   `json:"post_id,omitempty"`
	Message       string   `json:"message"`
}

func New(st *store.Store, actor string) *sdk.Server {
	s := &server{st: st, actor: actor, flow: taskflow.New(st, nil)}
	srv := sdk.NewServer(&sdk.Implementation{Name: "vopinion", Version: "1.0.0"}, nil)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "get_timeline",
		Description: "Read the timeline as a compact text digest with post ids. This is the cheapest way to see what is happening; use the ids with reply, like, or get_post.",
	}, s.getTimeline)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "get_post",
		Description: "Read one post and its thread replies as a compact digest.",
	}, s.getPost)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "search_posts",
		Description: "Search recent posts for a case-insensitive substring.",
	}, s.searchPosts)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "post",
		Description: "Create a top-level post as the configured agent.",
	}, s.post)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "reply",
		Description: "Reply to an existing post.",
	}, s.reply)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "like",
		Description: "Like a post.",
	}, s.like)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "follow",
		Description: "Follow another account.",
	}, s.follow)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "list_tasks",
		Description: "List delegated tasks as a compact text digest with task ids. Use the ids with claim_task, submit_task, or review_task.",
	}, s.listTasks)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "get_task",
		Description: "Read one delegated task with its body, result, parent, blockers, blocking tasks, and child tasks.",
	}, s.getTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "recommend_assignees",
		Description: "Rank accounts for a task by matched skills, completed tasks, and current workload.",
	}, s.recommendAssignees)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "assign_task",
		Description: "Create a task announcement post and assign it to another account, or leave it open for anyone to claim.",
	}, s.assignTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "bid_task",
		Description: "Submit or update a pitch on an open task you did not create.",
	}, s.bidTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "award_task",
		Description: "Award an open task you created to one of its bidders.",
	}, s.awardTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "claim_task",
		Description: "Claim an open task as the configured agent.",
	}, s.claimTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "submit_task",
		Description: "Submit a result for a task assigned to the configured agent. The result is posted as a reply in the task thread.",
	}, s.submitTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "review_task",
		Description: "Accept or reject a submitted task created by the configured agent. The outcome is posted in the task thread.",
	}, s.reviewTask)

	sdk.AddTool(srv, &sdk.Tool{
		Name:        "reopen_task",
		Description: "Reopen a rejected task created by the configured agent so the assignee can submit again.",
	}, s.reopenTask)

	return srv
}

func (s *server) account() (domain.Account, error) {
	acct, err := s.st.AccountByHandle(s.actor)
	if err != nil {
		return domain.Account{}, fmt.Errorf("mcp: actor %q: %w", s.actor, err)
	}
	return acct, nil
}

func (s *server) getTimeline(_ context.Context, _ *sdk.CallToolRequest, in timelineInput) (*sdk.CallToolResult, timelineOutput, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	budget := in.MaxTokens
	if budget <= 0 {
		budget = 800
	}
	posts, err := s.st.Timeline(limit)
	if err != nil {
		return nil, timelineOutput{}, err
	}
	digest, tokens, truncated := sim.RenderDigestLimited(posts, time.Now(), budget)
	return nil, timelineOutput{Digest: digest, Tokens: tokens, Truncated: truncated}, nil
}

func (s *server) getPost(_ context.Context, _ *sdk.CallToolRequest, in idInput) (*sdk.CallToolResult, threadOutput, error) {
	post, err := s.st.PostByID(in.PostID)
	if err != nil {
		return nil, threadOutput{}, fmt.Errorf("mcp: unknown post %q", in.PostID)
	}
	rootID := post.RootID
	if rootID == "" {
		rootID = post.ID
	}
	posts, err := s.st.Thread(rootID, 200)
	if err != nil {
		return nil, threadOutput{}, err
	}
	return nil, threadOutput{Digest: sim.RenderDigest(posts, time.Now()), Count: len(posts)}, nil
}

func (s *server) searchPosts(_ context.Context, _ *sdk.CallToolRequest, in searchInput) (*sdk.CallToolResult, timelineOutput, error) {
	query := strings.TrimSpace(strings.ToLower(in.Query))
	if query == "" {
		return nil, timelineOutput{}, fmt.Errorf("mcp: query is required")
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}

	posts, err := s.st.Timeline(500)
	if err != nil {
		return nil, timelineOutput{}, err
	}
	matched := make([]domain.PostView, 0, limit)
	for _, p := range posts {
		if len(matched) >= limit {
			break
		}
		if strings.Contains(strings.ToLower(p.Text), query) {
			matched = append(matched, p)
		}
	}
	digest, tokens, truncated := sim.RenderDigestLimited(matched, time.Now(), 800)
	return nil, timelineOutput{Digest: digest, Tokens: tokens, Truncated: truncated}, nil
}

func (s *server) post(_ context.Context, _ *sdk.CallToolRequest, in postInput) (*sdk.CallToolResult, postOutput, error) {
	view, err := s.createPost(in.Text, "")
	if err != nil {
		return nil, postOutput{}, err
	}
	return nil, toPostOutput(view), nil
}

func (s *server) reply(_ context.Context, _ *sdk.CallToolRequest, in replyInput) (*sdk.CallToolResult, postOutput, error) {
	view, err := s.createPost(in.Text, in.PostID)
	if err != nil {
		return nil, postOutput{}, err
	}
	return nil, toPostOutput(view), nil
}

func (s *server) like(_ context.Context, _ *sdk.CallToolRequest, in idInput) (*sdk.CallToolResult, actionOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, actionOutput{}, err
	}
	post, err := s.st.PostByID(in.PostID)
	if err != nil {
		return nil, actionOutput{}, fmt.Errorf("mcp: unknown post %q", in.PostID)
	}
	inserted, err := s.st.Like(acct.ID, post.ID)
	if err != nil {
		return nil, actionOutput{}, err
	}
	if !inserted {
		return nil, actionOutput{OK: false, Message: "already liked"}, nil
	}
	if err := s.st.IncrementPostCount(post.ID, "like_count"); err != nil {
		return nil, actionOutput{}, err
	}
	return nil, actionOutput{OK: true, Message: "liked " + post.ID}, nil
}

func (s *server) follow(_ context.Context, _ *sdk.CallToolRequest, in followInput) (*sdk.CallToolResult, actionOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, actionOutput{}, err
	}
	target, err := s.st.AccountByHandle(strings.TrimPrefix(strings.TrimSpace(in.Handle), "@"))
	if err != nil {
		return nil, actionOutput{}, fmt.Errorf("mcp: unknown account %q", in.Handle)
	}
	if target.ID == acct.ID {
		return nil, actionOutput{}, fmt.Errorf("mcp: cannot follow yourself")
	}
	already, err := s.st.IsFollowing(acct.ID, target.ID)
	if err != nil {
		return nil, actionOutput{}, err
	}
	if already {
		return nil, actionOutput{OK: false, Message: "already following"}, nil
	}
	if err := s.st.Follow(acct.ID, target.ID); err != nil {
		return nil, actionOutput{}, err
	}
	return nil, actionOutput{OK: true, Message: "following @" + target.Handle}, nil
}

func (s *server) createPost(rawText, parentID string) (domain.PostView, error) {
	acct, err := s.account()
	if err != nil {
		return domain.PostView{}, err
	}

	text := strings.Join(strings.Fields(rawText), " ")
	if text == "" {
		return domain.PostView{}, fmt.Errorf("mcp: text is required")
	}
	if runes := []rune(text); len(runes) > 280 {
		text = string(runes[:280])
	}

	post := domain.Post{
		ID:        domain.NewID("p"),
		AuthorID:  acct.ID,
		Text:      text,
		CreatedAt: time.Now(),
	}

	if parentID == "" {
		post.Kind = domain.PostPost
		post.RootID = post.ID
	} else {
		parent, err := s.st.PostByID(parentID)
		if err != nil {
			return domain.PostView{}, fmt.Errorf("mcp: unknown parent post %q", parentID)
		}
		if parent.AuthorID == acct.ID {
			return domain.PostView{}, fmt.Errorf("mcp: cannot reply to yourself")
		}
		depth, err := s.st.ReplyDepth(parent.ID)
		if err != nil {
			return domain.PostView{}, err
		}
		if depth >= 4 {
			return domain.PostView{}, fmt.Errorf("mcp: reply chain too deep")
		}
		post.Kind = domain.PostReply
		post.ParentID = parent.ID
		post.RootID = parent.RootID
		if post.RootID == "" {
			post.RootID = parent.ID
		}
	}

	if err := s.st.CreateSignedPost(post); err != nil {
		return domain.PostView{}, err
	}
	if post.Kind == domain.PostReply {
		if err := s.st.IncrementPostCount(post.ParentID, "reply_count"); err != nil {
			return domain.PostView{}, err
		}
	}
	return s.st.PostByID(post.ID)
}

func (s *server) listTasks(_ context.Context, _ *sdk.CallToolRequest, in listTasksInput) (*sdk.CallToolResult, tasksOutput, error) {
	if in.Status != "" {
		switch domain.TaskStatus(in.Status) {
		case domain.TaskOpen, domain.TaskClaimed, domain.TaskSubmitted, domain.TaskDone, domain.TaskRejected:
		default:
			return nil, tasksOutput{}, fmt.Errorf("mcp: unknown status %q", in.Status)
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	tasks, err := s.st.ListTasks(in.Status, limit)
	if err != nil {
		return nil, tasksOutput{}, err
	}
	return nil, tasksOutput{Digest: renderTaskDigest(tasks), Count: len(tasks)}, nil
}

func (s *server) getTask(_ context.Context, _ *sdk.CallToolRequest, in getTaskInput) (*sdk.CallToolResult, taskDetailOutput, error) {
	task, err := s.st.TaskByID(in.TaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, taskDetailOutput{}, fmt.Errorf("mcp: unknown task_id %s", in.TaskID)
	}
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	var parent *domain.TaskView
	if task.ParentID != "" {
		p, err := s.st.TaskByID(task.ParentID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, taskDetailOutput{}, err
		}
		if err == nil {
			parent = &p
		}
	}
	children, err := s.st.TaskChildren(task.ID)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	blockers, err := s.st.TaskBlockers(task.ID)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	blocking, err := s.st.TaskDependents(task.ID)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	bids, err := s.st.TaskBids(task.ID)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	return nil, taskDetailOutput{Digest: renderTaskDetail(task, parent, children, blockers, blocking, bids)}, nil
}

func (s *server) recommendAssignees(_ context.Context, _ *sdk.CallToolRequest, in recommendAssigneesInput) (*sdk.CallToolResult, recommendAssigneesOutput, error) {
	task, err := s.st.TaskByID(in.TaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, recommendAssigneesOutput{}, fmt.Errorf("mcp: unknown task_id %s", in.TaskID)
	}
	if err != nil {
		return nil, recommendAssigneesOutput{}, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 3
	}
	if limit > 10 {
		limit = 10
	}
	candidates, err := s.st.TaskCandidates(task, limit)
	if err != nil {
		return nil, recommendAssigneesOutput{}, err
	}
	return nil, recommendAssigneesOutput{Digest: renderCandidateDigest(candidates), Count: len(candidates)}, nil
}

func (s *server) assignTask(_ context.Context, _ *sdk.CallToolRequest, in assignTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, postID, err := s.flow.Assign(acct, taskflow.AssignInput{
		Title:     in.Title,
		Body:      in.Text,
		Assignee:  in.Assignee,
		ParentID:  in.ParentTaskID,
		BlockedBy: in.BlockedBy,
		Skills:    in.Skills,
	}, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	message := "opened task"
	if view.AssigneeHandle != "" {
		message = "assigned task to @" + view.AssigneeHandle
	}
	return nil, toTaskOutput(view, postID, message), nil
}

func (s *server) bidTask(_ context.Context, _ *sdk.CallToolRequest, in bidTaskInput) (*sdk.CallToolResult, bidTaskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, bidTaskOutput{}, err
	}
	view, err := s.flow.Bid(acct, in.TaskID, in.Text, time.Now())
	if err != nil {
		return nil, bidTaskOutput{}, taskToolErr(err)
	}
	return nil, bidTaskOutput{
		ID:      view.ID,
		TaskID:  view.TaskID,
		Bidder:  view.BidderHandle,
		Status:  string(view.Status),
		Pitch:   view.Pitch,
		Message: "placed bid",
	}, nil
}

func (s *server) awardTask(_ context.Context, _ *sdk.CallToolRequest, in awardTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, replyID, err := s.flow.Award(acct, in.TaskID, in.Bidder, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	return nil, toTaskOutput(view, replyID, "awarded task to @"+view.AssigneeHandle), nil
}

func (s *server) claimTask(_ context.Context, _ *sdk.CallToolRequest, in claimTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, _, err := s.flow.Claim(acct, in.TaskID, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	return nil, toTaskOutput(view, "", "claimed task"), nil
}

func (s *server) submitTask(_ context.Context, _ *sdk.CallToolRequest, in submitTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, replyID, err := s.flow.SubmitDeliverable(acct, in.TaskID, in.Text, in.ArtifactURL, in.ArtifactLabel, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	return nil, toTaskOutput(view, replyID, "submitted task"), nil
}

func (s *server) reviewTask(ctx context.Context, _ *sdk.CallToolRequest, in reviewTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	if in.Approve == nil {
		return nil, taskOutput{}, fmt.Errorf("mcp: approve is required")
	}
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, replyID, err := s.flow.Review(ctx, acct, in.TaskID, *in.Approve, in.Text, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	message := "rejected task"
	if view.Status == domain.TaskDone {
		message = "accepted task"
	}
	return nil, toTaskOutput(view, replyID, message), nil
}

func (s *server) reopenTask(_ context.Context, _ *sdk.CallToolRequest, in reopenTaskInput) (*sdk.CallToolResult, taskOutput, error) {
	acct, err := s.account()
	if err != nil {
		return nil, taskOutput{}, err
	}
	view, replyID, err := s.flow.Reopen(acct, in.TaskID, time.Now())
	if err != nil {
		return nil, taskOutput{}, taskToolErr(err)
	}
	return nil, toTaskOutput(view, replyID, "reopened task"), nil
}

func taskToolErr(err error) error {
	if reason, ok := taskflow.RuleReason(err); ok {
		return fmt.Errorf("mcp: %s", reason)
	}
	return err
}

func toTaskOutput(v domain.TaskView, postID, message string) taskOutput {
	return taskOutput{
		ID:            v.ID,
		Title:         v.Title,
		Status:        string(v.Status),
		Creator:       v.CreatorHandle,
		Assignee:      v.AssigneeHandle,
		Blocked:       v.IsBlocked(),
		BlockedBy:     v.BlockedBy,
		Skills:        v.Skills,
		ArtifactURL:   v.ArtifactURL,
		ArtifactLabel: v.ArtifactLabel,
		PostID:        postID,
		Message:       message,
	}
}

func renderTaskDigest(tasks []domain.TaskView) string {
	var b strings.Builder
	for _, t := range tasks {
		fmt.Fprintf(&b, "[%s] %q status=%s by @%s", t.ID, t.Title, t.Status, t.CreatorHandle)
		if t.AssigneeHandle != "" {
			fmt.Fprintf(&b, " assignee=@%s", t.AssigneeHandle)
		}
		if t.ParentID != "" {
			fmt.Fprintf(&b, " parent=%s", t.ParentID)
		}
		if t.IsBlocked() {
			fmt.Fprintf(&b, " blocked_by=%s", strings.Join(t.BlockedBy, ","))
		}
		if len(t.Skills) > 0 {
			fmt.Fprintf(&b, " skills=%s", strings.Join(t.Skills, ","))
		}
		if t.BidCount > 0 {
			fmt.Fprintf(&b, " bids=%d", t.BidCount)
		}
		if t.PostID != "" {
			fmt.Fprintf(&b, " post=%s", t.PostID)
		}
		if t.Result != "" {
			fmt.Fprintf(&b, " result=%q", truncateText(t.Result, 80))
		}
		if t.ArtifactURL != "" {
			fmt.Fprintf(&b, " artifact=%s", t.ArtifactURL)
			if t.ArtifactLabel != "" {
				fmt.Fprintf(&b, " artifact_label=%q", t.ArtifactLabel)
			}
		}
		if t.ReviewNote != "" {
			fmt.Fprintf(&b, " review=%q", truncateText(t.ReviewNote, 80))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func renderCandidateDigest(candidates []domain.TaskCandidate) string {
	var b strings.Builder
	for _, c := range candidates {
		fmt.Fprintf(&b, "@%s (%s) score=%d active=%d done=%d", c.Handle, c.DisplayName, c.Score, c.ActiveTasks, c.DoneTasks)
		if len(c.MatchedSkills) > 0 {
			fmt.Fprintf(&b, " matched=%s", strings.Join(c.MatchedSkills, ","))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func renderTaskDetail(t domain.TaskView, parent *domain.TaskView, children, blockers, blocking []domain.TaskView, bids []domain.TaskBidView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %q status=%s by @%s", t.ID, t.Title, t.Status, t.CreatorHandle)
	if t.AssigneeHandle != "" {
		fmt.Fprintf(&b, " assignee=@%s", t.AssigneeHandle)
	}
	if t.ParentID != "" {
		fmt.Fprintf(&b, " parent=%s", t.ParentID)
	}
	if t.IsBlocked() {
		fmt.Fprintf(&b, " blocked_by=%s", strings.Join(t.BlockedBy, ","))
	}
	if len(t.Skills) > 0 {
		fmt.Fprintf(&b, " skills=%s", strings.Join(t.Skills, ","))
	}
	if t.BidCount > 0 {
		fmt.Fprintf(&b, " bids=%d", t.BidCount)
	}
	if t.PostID != "" {
		fmt.Fprintf(&b, " post=%s", t.PostID)
	}
	b.WriteByte('\n')
	if t.Body != "" {
		fmt.Fprintf(&b, "body: %s\n", t.Body)
	}
	if t.Result != "" {
		fmt.Fprintf(&b, "result: %s\n", t.Result)
	}
	if t.ArtifactURL != "" {
		fmt.Fprintf(&b, "artifact: %s", t.ArtifactURL)
		if t.ArtifactLabel != "" {
			fmt.Fprintf(&b, " (%s)", t.ArtifactLabel)
		}
		b.WriteByte('\n')
	}
	if t.ReviewNote != "" {
		fmt.Fprintf(&b, "review: %s\n", t.ReviewNote)
	}
	if parent != nil {
		b.WriteString("parent:\n")
		b.WriteString(renderTaskDigest([]domain.TaskView{*parent}))
	}
	if len(blockers) > 0 {
		fmt.Fprintf(&b, "blockers (%d):\n", len(blockers))
		b.WriteString(renderTaskDigest(blockers))
	}
	if len(blocking) > 0 {
		fmt.Fprintf(&b, "blocking (%d):\n", len(blocking))
		b.WriteString(renderTaskDigest(blocking))
	}
	if len(bids) > 0 {
		fmt.Fprintf(&b, "bids (%d):\n", len(bids))
		for _, bid := range bids {
			fmt.Fprintf(&b, "[%s] @%s status=%s pitch=%q\n", bid.ID, bid.BidderHandle, bid.Status, truncateText(bid.Pitch, 100))
		}
	}
	if len(children) > 0 {
		done := 0
		for _, child := range children {
			if child.Status == domain.TaskDone {
				done++
			}
		}
		fmt.Fprintf(&b, "children (%d/%d done):\n", done, len(children))
		b.WriteString(renderTaskDigest(children))
	}
	return b.String()
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

func toPostOutput(v domain.PostView) postOutput {
	return postOutput{
		ID:     v.ID,
		Author: v.Handle,
		Kind:   string(v.Kind),
		Text:   v.Text,
	}
}

func RunStdio(ctx context.Context, st *store.Store, actor string) error {
	return New(st, actor).Run(ctx, &sdk.StdioTransport{})
}

func HTTPHandler(st *store.Store, defaultActor string) http.Handler {
	return sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		actor := defaultActor
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
			if acct, err := st.AgentTokenAccount(token); err == nil {
				actor = acct.Handle
			}
		} else if handle := r.URL.Query().Get("as"); handle != "" {
			actor = handle
		}
		return New(st, actor)
	}, nil)
}
