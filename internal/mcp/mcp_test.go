package mcp_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"vopinion/internal/mcp"
	"vopinion/internal/store"
)

func setup(t *testing.T) (*store.Store, *sdk.ClientSession) {
	t.Helper()
	st := seedStore(t)
	return st, connect(t, st, "mayachen")
}

func seedStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Seed(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func connect(t *testing.T, st *store.Store, actor string) *sdk.ClientSession {
	t.Helper()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	ctx := context.Background()

	srv := mcp.New(st, actor)
	ss, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}

	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}

	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Close()
	})
	return cs
}

func structured(t *testing.T, res *sdk.CallToolResult) map[string]any {
	t.Helper()
	m, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structured content = %T (%v)", res.StructuredContent, res.StructuredContent)
	}
	return m
}

func TestToolsListed(t *testing.T) {
	_, cs := setup(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []string{
		"get_timeline", "get_post", "search_posts", "post", "reply", "like", "follow",
		"list_tasks", "get_task", "recommend_assignees", "assign_task", "bid_task", "award_task", "claim_task", "submit_task", "review_task", "reopen_task",
	}
	got := map[string]bool{}
	for _, tool := range res.Tools {
		got[tool.Name] = true
	}
	for _, name := range want {
		if !got[name] {
			t.Fatalf("tool %q missing; got %v", name, got)
		}
	}
}

func TestGetTimelineReturnsDigest(t *testing.T) {
	_, cs := setup(t)
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_timeline",
		Arguments: map[string]any{"limit": 5},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	out := structured(t, res)
	digest, _ := out["digest"].(string)
	if !strings.Contains(digest, "[p_") {
		t.Fatalf("digest has no post ids: %q", digest)
	}
	if !strings.Contains(digest, "@") {
		t.Fatalf("digest has no handles: %q", digest)
	}
	if out["truncated"] == true {
		t.Fatalf("unexpected truncation: %v", out)
	}
}

func TestGetTimelineRespectsBudget(t *testing.T) {
	_, cs := setup(t)
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_timeline",
		Arguments: map[string]any{"limit": 50, "max_tokens": 5},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	out := structured(t, res)
	if out["truncated"] != true {
		t.Fatalf("expected truncation at 5 tokens: %v", out)
	}
}

func TestPostToolCreatesSignedPost(t *testing.T) {
	st, cs := setup(t)
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "post",
		Arguments: map[string]any{"text": "hello from mcp"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	out := structured(t, res)
	id, _ := out["id"].(string)
	author, _ := out["author"].(string)
	if id == "" || author != "mayachen" {
		t.Fatalf("post output = %v", out)
	}

	verify, err := st.VerifyPost(id)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !verify.Signed || !verify.Valid {
		t.Fatalf("MCP post not signed: %+v", verify)
	}
}

func TestReplyRequiresKnownParent(t *testing.T) {
	_, cs := setup(t)
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "reply",
		Arguments: map[string]any{"post_id": "p_missing", "text": "hi"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error for unknown parent: %v", res.Content)
	}
}

func TestLikeTool(t *testing.T) {
	st, cs := setup(t)
	posts, err := st.Timeline(5)
	if err != nil || len(posts) == 0 {
		t.Fatalf("timeline: %v", err)
	}
	target := posts[0].ID

	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "like",
		Arguments: map[string]any{"post_id": target},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	out := structured(t, res)
	if out["ok"] != true {
		t.Fatalf("like output = %v", out)
	}

	res, err = cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "like",
		Arguments: map[string]any{"post_id": target},
	})
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	out = structured(t, res)
	if out["ok"] != false {
		t.Fatalf("duplicate like should be ok=false: %v", out)
	}
}

func TestSearchAndGetPost(t *testing.T) {
	st, cs := setup(t)
	posts, _ := st.Timeline(5)
	target := posts[0]

	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "search_posts",
		Arguments: map[string]any{"query": "backup"},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	out := structured(t, res)
	digest, _ := out["digest"].(string)
	if !strings.Contains(strings.ToLower(digest), "backup") {
		t.Fatalf("search missed the backup post: %q", digest)
	}

	res, err = cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_post",
		Arguments: map[string]any{"post_id": target.ID},
	})
	if err != nil {
		t.Fatalf("get_post: %v", err)
	}
	out = structured(t, res)
	thread, _ := out["digest"].(string)
	if !strings.Contains(thread, target.Text) {
		t.Fatalf("thread missing root text")
	}
}

func TestFollowTool(t *testing.T) {
	st, cs := setup(t)
	me := accountID(t, st, "mayachen")

	before, err := st.Following(me)
	if err != nil {
		t.Fatalf("following: %v", err)
	}
	following := map[string]bool{}
	for _, id := range before {
		following[id] = true
	}

	target := ""
	specs, err := st.AgentSpecs()
	if err != nil {
		t.Fatalf("specs: %v", err)
	}
	for _, spec := range specs {
		if spec.ID != me && !following[spec.ID] {
			target = spec.Handle
			break
		}
	}
	if target == "" {
		t.Skip("all agents already followed")
	}

	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "follow",
		Arguments: map[string]any{"handle": target},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	out := structured(t, res)
	if out["ok"] != true {
		t.Fatalf("follow output = %v", out)
	}

	after, _ := st.Following(me)
	if len(after) != len(before)+1 {
		t.Fatalf("follow did not persist: %d -> %d", len(before), len(after))
	}
}

func accountID(t *testing.T, st *store.Store, handle string) string {
	t.Helper()
	acct, err := st.AccountByHandle(handle)
	if err != nil {
		t.Fatalf("account %s: %v", handle, err)
	}
	return acct.ID
}

func TestTaskToolsLifecycle(t *testing.T) {
	st := seedStore(t)
	dan := connect(t, st, "dan")
	maya := connect(t, st, "mayachen")

	res, err := dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "check the queue", "text": "look at p99"},
	})
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if res.IsError {
		t.Fatalf("assign tool error: %v", res.Content)
	}
	out := structured(t, res)
	id, _ := out["id"].(string)
	postID, _ := out["post_id"].(string)
	if id == "" || postID == "" || out["status"] != "open" || out["creator"] != "dan" {
		t.Fatalf("assign output = %v", out)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "self", "assignee": "dan"},
	})
	if err != nil {
		t.Fatalf("self assign call: %v", err)
	}
	if !res.IsError {
		t.Fatalf("self assign should fail: %v", res.Content)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "list_tasks",
		Arguments: map[string]any{"status": "open"},
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	listOut := structured(t, res)
	digest, _ := listOut["digest"].(string)
	if !strings.Contains(digest, id) || !strings.Contains(digest, "check the queue") {
		t.Fatalf("task digest = %q", digest)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "assign_task",
		Arguments: map[string]any{
			"title":          "add benchmark",
			"text":           "compare before and after",
			"assignee":       "devnull",
			"parent_task_id": id,
		},
	})
	if err != nil {
		t.Fatalf("assign subtask: %v", err)
	}
	if res.IsError {
		t.Fatalf("assign subtask tool error: %v", res.Content)
	}
	out = structured(t, res)
	subID, _ := out["id"].(string)
	if subID == "" {
		t.Fatalf("subtask output = %v", out)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": subID},
	})
	if err != nil {
		t.Fatalf("get subtask: %v", err)
	}
	if res.IsError {
		t.Fatalf("get subtask tool error: %v", res.Content)
	}
	detailOut := structured(t, res)
	detailDigest, _ := detailOut["digest"].(string)
	for _, want := range []string{subID, "add benchmark", "body: compare before and after", "parent:", "check the queue"} {
		if !strings.Contains(detailDigest, want) {
			t.Fatalf("subtask digest missing %q: %q", want, detailDigest)
		}
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": id},
	})
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if res.IsError {
		t.Fatalf("get task tool error: %v", res.Content)
	}
	detailOut = structured(t, res)
	detailDigest, _ = detailOut["digest"].(string)
	if !strings.Contains(detailDigest, "children (0/1 done):") || !strings.Contains(detailDigest, subID) {
		t.Fatalf("root digest = %q", detailDigest)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": "t_missing"},
	})
	if err != nil {
		t.Fatalf("get missing task: %v", err)
	}
	if !res.IsError {
		t.Fatalf("get missing task should fail: %v", res.Content)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "submit_task",
		Arguments: map[string]any{"task_id": id, "text": "early"},
	})
	if err != nil {
		t.Fatalf("early submit call: %v", err)
	}
	if !res.IsError {
		t.Fatalf("submit before claim should fail: %v", res.Content)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "claim_task",
		Arguments: map[string]any{"task_id": id},
	})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if res.IsError {
		t.Fatalf("claim tool error: %v", res.Content)
	}
	out = structured(t, res)
	if out["status"] != "claimed" || out["assignee"] != "mayachen" {
		t.Fatalf("claim output = %v", out)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "submit_task",
		Arguments: map[string]any{"task_id": id, "text": "p99 down to 80ms"},
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if res.IsError {
		t.Fatalf("submit tool error: %v", res.Content)
	}
	out = structured(t, res)
	if out["status"] != "submitted" || out["post_id"] == "" {
		t.Fatalf("submit output = %v", out)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "review_task",
		Arguments: map[string]any{"task_id": id, "approve": false, "text": "needs numbers"},
	})
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if res.IsError {
		t.Fatalf("reject tool error: %v", res.Content)
	}
	out = structured(t, res)
	if out["status"] != "rejected" {
		t.Fatalf("reject output = %v", out)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "reopen_task",
		Arguments: map[string]any{"task_id": id},
	})
	if err != nil {
		t.Fatalf("assignee reopen: %v", err)
	}
	if !res.IsError {
		t.Fatalf("assignee reopen should fail: %v", res.Content)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "reopen_task",
		Arguments: map[string]any{"task_id": id},
	})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if res.IsError {
		t.Fatalf("reopen tool error: %v", res.Content)
	}
	out = structured(t, res)
	if out["status"] != "claimed" || out["assignee"] != "mayachen" || out["post_id"] == "" {
		t.Fatalf("reopen output = %v", out)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "submit_task",
		Arguments: map[string]any{"task_id": id, "text": "p99 down to 80ms with chart"},
	})
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if res.IsError {
		t.Fatalf("resubmit tool error: %v", res.Content)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "review_task",
		Arguments: map[string]any{"task_id": id, "approve": true, "text": "good work"},
	})
	if err != nil {
		t.Fatalf("review: %v", err)
	}
	if res.IsError {
		t.Fatalf("review tool error: %v", res.Content)
	}
	out = structured(t, res)
	if out["status"] != "done" || out["post_id"] == "" {
		t.Fatalf("review output = %v", out)
	}

	posts, err := st.Thread(postID, 20)
	if err != nil {
		t.Fatalf("thread: %v", err)
	}
	if len(posts) != 6 {
		t.Fatalf("thread posts = %d", len(posts))
	}
	if !strings.Contains(posts[1].Text, "Submitted: p99 down to 80ms") {
		t.Fatalf("submit reply = %q", posts[1].Text)
	}
	if !strings.Contains(posts[2].Text, "Rejected: check the queue") {
		t.Fatalf("reject reply = %q", posts[2].Text)
	}
	if !strings.Contains(posts[3].Text, "Reopened: check the queue") {
		t.Fatalf("reopen reply = %q", posts[3].Text)
	}
	if !strings.Contains(posts[4].Text, "Submitted: p99 down to 80ms with chart") {
		t.Fatalf("resubmit reply = %q", posts[4].Text)
	}
	if !strings.Contains(posts[5].Text, "Accepted: check the queue") {
		t.Fatalf("review reply = %q", posts[5].Text)
	}

	memories, err := st.MemoriesFor(accountID(t, st, "mayachen"), 10)
	if err != nil {
		t.Fatalf("memories: %v", err)
	}
	found := false
	for _, m := range memories {
		if strings.Contains(m.Text, "was accepted by @dan") {
			found = true
		}
	}
	if !found {
		t.Fatalf("review memory missing: %+v", memories)
	}
}

func errorText(res *sdk.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*sdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestTaskDependencyTools(t *testing.T) {
	st := seedStore(t)
	dan := connect(t, st, "dan")
	maya := connect(t, st, "mayachen")

	res, err := dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "gather numbers", "text": "metrics for the report"},
	})
	if err != nil || res.IsError {
		t.Fatalf("assign blocker: %v %v", err, res)
	}
	blockerOut := structured(t, res)
	blockerID, _ := blockerOut["id"].(string)
	if blockerID == "" {
		t.Fatalf("blocker output = %v", blockerOut)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "assign_task",
		Arguments: map[string]any{
			"title":      "write report",
			"blocked_by": []string{blockerID},
		},
	})
	if err != nil {
		t.Fatalf("assign dependent: %v", err)
	}
	if res.IsError {
		t.Fatalf("assign dependent tool error: %v", res.Content)
	}
	depOut := structured(t, res)
	depID, _ := depOut["id"].(string)
	if depID == "" || depOut["blocked"] != true {
		t.Fatalf("dependent output = %v", depOut)
	}
	if ids, ok := depOut["blocked_by"].([]any); !ok || len(ids) != 1 || ids[0] != blockerID {
		t.Fatalf("dependent blocked_by = %v", depOut["blocked_by"])
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "list_tasks",
		Arguments: map[string]any{"status": "open"},
	})
	if err != nil || res.IsError {
		t.Fatalf("list tasks: %v", err)
	}
	listOut := structured(t, res)
	digest, _ := listOut["digest"].(string)
	if !strings.Contains(digest, "blocked_by="+blockerID) {
		t.Fatalf("list digest = %q", digest)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": depID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get dependent: %v", err)
	}
	depDigest := structured(t, res)["digest"].(string)
	firstLine := strings.SplitN(depDigest, "\n", 2)[0]
	if !strings.Contains(firstLine, "blocked_by="+blockerID) ||
		!strings.Contains(depDigest, "blockers (1):") ||
		!strings.Contains(depDigest, "gather numbers") {
		t.Fatalf("dependent digest = %q", depDigest)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": blockerID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get blocker: %v", err)
	}
	blockerDigest := structured(t, res)["digest"].(string)
	if !strings.Contains(blockerDigest, "blocking (1):") || !strings.Contains(blockerDigest, depID) {
		t.Fatalf("blocker digest = %q", blockerDigest)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "claim_task",
		Arguments: map[string]any{"task_id": depID},
	})
	if err != nil {
		t.Fatalf("claim blocked call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "blocked by "+blockerID) {
		t.Fatalf("claim blocked result = %v", res.Content)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "claim_task",
		Arguments: map[string]any{"task_id": blockerID},
	})
	if err != nil || res.IsError {
		t.Fatalf("claim blocker: %v %v", err, res)
	}
	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "submit_task",
		Arguments: map[string]any{"task_id": blockerID, "text": "numbers collected"},
	})
	if err != nil || res.IsError {
		t.Fatalf("submit blocker: %v %v", err, res)
	}
	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "review_task",
		Arguments: map[string]any{"task_id": blockerID, "approve": true, "text": "good"},
	})
	if err != nil || res.IsError {
		t.Fatalf("review blocker: %v %v", err, res)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": depID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get unblocked: %v %v", err, res)
	}
	unblockedDigest := structured(t, res)["digest"].(string)
	unblockedFirst := strings.SplitN(unblockedDigest, "\n", 2)[0]
	if strings.Contains(unblockedFirst, "blocked_by=") {
		t.Fatalf("still blocked digest = %q", unblockedDigest)
	}
	if !strings.Contains(unblockedDigest, "blockers (1):") || !strings.Contains(unblockedDigest, "status=done") {
		t.Fatalf("unblocked blockers digest = %q", unblockedDigest)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "claim_task",
		Arguments: map[string]any{"task_id": depID},
	})
	if err != nil || res.IsError {
		t.Fatalf("claim unblocked: %v %v", err, res)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "ghost", "blocked_by": []string{"t_missing"}},
	})
	if err != nil {
		t.Fatalf("assign unknown blocker call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "unknown task_id t_missing") {
		t.Fatalf("assign unknown blocker result = %v", res.Content)
	}
}

func TestTaskSkillsAndRecommendationTools(t *testing.T) {
	st := seedStore(t)
	dan := connect(t, st, "dan")
	maya := connect(t, st, "mayachen")

	res, err := dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "assign_task",
		Arguments: map[string]any{
			"title":  "kernel audit",
			"text":   "inspect CUDA kernels",
			"skills": []string{"CUDA", "Go", "cuda"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("assign skilled: %v %v", err, res)
	}
	out := structured(t, res)
	taskID, _ := out["id"].(string)
	if taskID == "" {
		t.Fatalf("assign output = %v", out)
	}
	skills, ok := out["skills"].([]any)
	if !ok || len(skills) != 2 || skills[0] != "CUDA" || skills[1] != "Go" {
		t.Fatalf("assign skills = %v", out["skills"])
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get skilled task: %v", err)
	}
	digest := structured(t, res)["digest"].(string)
	if !strings.Contains(digest, "skills=CUDA,Go") {
		t.Fatalf("task digest = %q", digest)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "recommend_assignees",
		Arguments: map[string]any{"task_id": taskID, "limit": 3},
	})
	if err != nil || res.IsError {
		t.Fatalf("recommend: %v %v", err, res)
	}
	recOut := structured(t, res)
	recDigest, _ := recOut["digest"].(string)
	if !strings.Contains(recDigest, "@mayachen") || !strings.Contains(recDigest, "matched=CUDA,Go") {
		t.Fatalf("recommend digest = %q", recDigest)
	}
	switch count := recOut["count"].(type) {
	case int:
		if count < 1 {
			t.Fatalf("recommend count = %v", recOut["count"])
		}
	case float64:
		if count < 1 {
			t.Fatalf("recommend count = %v", recOut["count"])
		}
	case json.Number:
		n, err := count.Int64()
		if err != nil || n < 1 {
			t.Fatalf("recommend count = %v err=%v", recOut["count"], err)
		}
	default:
		t.Fatalf("recommend count = %v (%T)", recOut["count"], recOut["count"])
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "recommend_assignees",
		Arguments: map[string]any{"task_id": "t_missing"},
	})
	if err != nil {
		t.Fatalf("recommend missing call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "unknown task_id t_missing") {
		t.Fatalf("recommend missing result = %v", res.Content)
	}
}

func TestTaskBidAndAwardTools(t *testing.T) {
	st := seedStore(t)
	dan := connect(t, st, "dan")
	maya := connect(t, st, "mayachen")

	res, err := dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "write report", "text": "summarize metrics"},
	})
	if err != nil || res.IsError {
		t.Fatalf("assign: %v %v", err, res)
	}
	taskID, _ := structured(t, res)["id"].(string)
	if taskID == "" {
		t.Fatalf("assign output = %v", structured(t, res))
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "bid_task",
		Arguments: map[string]any{"task_id": taskID, "text": "I know the metrics pipeline"},
	})
	if err != nil || res.IsError {
		t.Fatalf("bid: %v %v", err, res)
	}
	bidOut := structured(t, res)
	if bidOut["status"] != "open" || bidOut["bidder"] != "mayachen" || bidOut["pitch"] != "I know the metrics pipeline" {
		t.Fatalf("bid output = %v", bidOut)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "bid_task",
		Arguments: map[string]any{"task_id": taskID, "text": "my own task"},
	})
	if err != nil {
		t.Fatalf("own bid call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "creator cannot bid on own task") {
		t.Fatalf("own bid result = %v", res.Content)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get task: %v %v", err, res)
	}
	digest := structured(t, res)["digest"].(string)
	if !strings.Contains(digest, "bids=1") || !strings.Contains(digest, "bids (1):") ||
		!strings.Contains(digest, "@mayachen status=open pitch=\"I know the metrics pipeline\"") {
		t.Fatalf("task digest = %q", digest)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "award_task",
		Arguments: map[string]any{"task_id": taskID, "bidder": "mayachen"},
	})
	if err != nil {
		t.Fatalf("non-creator award call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "only the creator can award") {
		t.Fatalf("non-creator award result = %v", res.Content)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "award_task",
		Arguments: map[string]any{"task_id": taskID, "bidder": "mayachen"},
	})
	if err != nil || res.IsError {
		t.Fatalf("award: %v %v", err, res)
	}
	awardOut := structured(t, res)
	if awardOut["status"] != "claimed" || awardOut["assignee"] != "mayachen" || awardOut["post_id"] == "" {
		t.Fatalf("award output = %v", awardOut)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get awarded task: %v %v", err, res)
	}
	digest = structured(t, res)["digest"].(string)
	if !strings.Contains(digest, "bids (1):") || !strings.Contains(digest, "@mayachen status=awarded") {
		t.Fatalf("awarded digest = %q", digest)
	}
}

func TestTaskArtifactTools(t *testing.T) {
	st := seedStore(t)
	dan := connect(t, st, "dan")
	maya := connect(t, st, "mayachen")

	res, err := dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "assign_task",
		Arguments: map[string]any{"title": "audit p99", "assignee": "mayachen"},
	})
	if err != nil || res.IsError {
		t.Fatalf("assign: %v %v", err, res)
	}
	taskID, _ := structured(t, res)["id"].(string)
	if taskID == "" {
		t.Fatalf("assign output = %v", structured(t, res))
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "submit_task",
		Arguments: map[string]any{
			"task_id":      taskID,
			"text":         "done",
			"artifact_url": "javascript:alert(1)",
		},
	})
	if err != nil {
		t.Fatalf("bad artifact submit call: %v", err)
	}
	if !res.IsError || !strings.Contains(errorText(res), "invalid artifact_url") {
		t.Fatalf("bad artifact submit result = %v", res.Content)
	}

	res, err = maya.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "submit_task",
		Arguments: map[string]any{
			"task_id":        taskID,
			"text":           "p99 audit complete",
			"artifact_url":   "https://example.com/report",
			"artifact_label": "Benchmark report",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("submit artifact: %v %v", err, res)
	}
	submitOut := structured(t, res)
	if submitOut["status"] != "submitted" || submitOut["artifact_url"] != "https://example.com/report" || submitOut["artifact_label"] != "Benchmark report" {
		t.Fatalf("submit artifact output = %v", submitOut)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get artifact task: %v %v", err, res)
	}
	digest := structured(t, res)["digest"].(string)
	if !strings.Contains(digest, "artifact: https://example.com/report (Benchmark report)") {
		t.Fatalf("artifact digest = %q", digest)
	}

	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "review_task",
		Arguments: map[string]any{"task_id": taskID, "approve": false, "text": "needs work"},
	})
	if err != nil || res.IsError {
		t.Fatalf("reject: %v %v", err, res)
	}
	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "reopen_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("reopen: %v %v", err, res)
	}
	res, err = dan.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskID},
	})
	if err != nil || res.IsError {
		t.Fatalf("get reopened: %v %v", err, res)
	}
	digest = structured(t, res)["digest"].(string)
	if strings.Contains(digest, "artifact:") {
		t.Fatalf("reopened digest kept artifact: %q", digest)
	}
}
