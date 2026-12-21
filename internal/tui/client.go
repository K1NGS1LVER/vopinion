package tui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Post struct {
	ID          string    `json:"id"`
	RowID       int64     `json:"row_id"`
	Kind        string    `json:"kind"`
	Text        string    `json:"text"`
	ParentID    string    `json:"parent_id"`
	MediaID     string    `json:"media_id"`
	CreatedAt   time.Time `json:"created_at"`
	LikeCount   int       `json:"like_count"`
	ReplyCount  int       `json:"reply_count"`
	RepostCount int       `json:"repost_count"`
	Author      struct {
		ID          string `json:"id"`
		Handle      string `json:"handle"`
		DisplayName string `json:"display_name"`
		Kind        string `json:"kind"`
	} `json:"author"`
}

type Account struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	DisplayName string `json:"display_name"`
	Kind        string `json:"kind"`
	Bio         string `json:"bio"`
	Following   bool   `json:"following"`
}

type Task struct {
	ID             string    `json:"id"`
	CreatorID      string    `json:"creator_id"`
	CreatorHandle  string    `json:"creator_handle"`
	AssigneeID     string    `json:"assignee_id"`
	AssigneeHandle string    `json:"assignee_handle"`
	ParentID       string    `json:"parent_id"`
	ParentTitle    string    `json:"parent_title"`
	PostID         string    `json:"post_id"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Status         string    `json:"status"`
	Blocked        bool      `json:"blocked"`
	BlockedBy      []string  `json:"blocked_by"`
	Skills         []string  `json:"skills"`
	BidCount       int       `json:"bid_count"`
	Result         string    `json:"result"`
	ArtifactURL    string    `json:"artifact_url"`
	ArtifactLabel  string    `json:"artifact_label"`
	ReviewNote     string    `json:"review_note"`
	Tick           int64     `json:"tick"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Profile struct {
	Account Account `json:"account"`
	Stats   struct {
		Posts         int `json:"posts"`
		Followers     int `json:"followers"`
		Following     int `json:"following"`
		TasksCreated  int `json:"tasks_created"`
		TasksAssigned int `json:"tasks_assigned"`
		TasksDone     int `json:"tasks_done"`
	} `json:"stats"`
	Posts []Post `json:"posts"`
}

type SimState struct {
	Running bool
	Speed   float64
	Tick    int64
	RNGSeed int64
}

type Client struct {
	Base  string
	Actor string
	HTTP  *http.Client
}

func NewClient(base, actor string) *Client {
	if base == "" {
		base = "http://localhost:8080"
	}
	if actor == "" {
		actor = "dan"
	}
	return &Client{
		Base:  strings.TrimSuffix(base, "/"),
		Actor: actor,
		HTTP:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) Feed(strategy string, limit int) ([]Post, error) {
	if strategy == "" {
		strategy = "mixed"
	}
	u := fmt.Sprintf("%s/api/feed?strategy=%s&limit=%d&viewer=%s",
		c.Base, url.QueryEscape(strategy), limit, url.QueryEscape(c.Actor))
	var out struct {
		Posts []Post `json:"posts"`
	}
	if err := c.getJSON(u, &out); err != nil {
		return nil, err
	}
	return out.Posts, nil
}

func (c *Client) Thread(id string) ([]Post, error) {
	var out struct {
		Posts []Post `json:"posts"`
	}
	if err := c.getJSON(c.Base+"/api/posts/"+url.PathEscape(id)+"/thread", &out); err != nil {
		return nil, err
	}
	return out.Posts, nil
}

func (c *Client) Accounts() ([]Account, error) {
	var out struct {
		Accounts []Account `json:"accounts"`
	}
	u := c.Base + "/api/accounts?viewer=" + url.QueryEscape(c.Actor)
	if err := c.getJSON(u, &out); err != nil {
		return nil, err
	}
	return out.Accounts, nil
}

func (c *Client) Search(q string) ([]Post, []Account, error) {
	var out struct {
		Posts  []Post    `json:"posts"`
		People []Account `json:"people"`
	}
	u := c.Base + "/api/search?limit=30&q=" + url.QueryEscape(q)
	if err := c.getJSON(u, &out); err != nil {
		return nil, nil, err
	}
	return out.Posts, out.People, nil
}

func (c *Client) Notifications() ([]Post, error) {
	var out struct {
		Posts []Post `json:"posts"`
	}
	u := c.Base + "/api/notifications?viewer=" + url.QueryEscape(c.Actor)
	if err := c.getJSON(u, &out); err != nil {
		return nil, err
	}
	return out.Posts, nil
}

func (c *Client) Profile(handle string) (Profile, error) {
	var out Profile
	err := c.getJSON(c.Base+"/api/accounts/"+url.PathEscape(handle), &out)
	return out, err
}

func (c *Client) Tasks(status string) ([]Task, error) {
	u := c.Base + "/api/tasks?limit=200"
	if status != "" {
		u += "&status=" + url.QueryEscape(status)
	}
	var out struct {
		Tasks []Task `json:"tasks"`
	}
	if err := c.getJSON(u, &out); err != nil {
		return nil, err
	}
	return out.Tasks, nil
}

func (c *Client) ClaimTask(id string) (Task, error) {
	return c.taskAction(id, "claim", nil)
}

func (c *Client) SubmitTask(id, text string) (Task, error) {
	return c.taskAction(id, "submit", map[string]string{"text": text})
}

func (c *Client) ReviewTask(id string, approve bool, note string) (Task, error) {
	return c.taskAction(id, "review", map[string]any{"approve": approve, "text": note})
}

func (c *Client) ReopenTask(id string) (Task, error) {
	return c.taskAction(id, "reopen", nil)
}

func (c *Client) BidTask(id, text string) error {
	u := c.Base + "/api/tasks/" + url.PathEscape(id) + "/bid?as=" + url.QueryEscape(c.Actor)
	return c.postJSON(u, map[string]string{"text": text}, nil)
}

func (c *Client) taskAction(id, action string, body any) (Task, error) {
	u := c.Base + "/api/tasks/" + url.PathEscape(id) + "/" + action + "?as=" + url.QueryEscape(c.Actor)
	var out Task
	err := c.postJSON(u, body, &out)
	return out, err
}

func (c *Client) SimControl(action string) error {
	return c.postJSON(c.Base+"/api/sim/"+action, nil, nil)
}

func (c *Client) Sim() (SimState, error) {
	var out SimState
	err := c.getJSON(c.Base+"/api/sim", &out)
	return out, err
}

func (c *Client) Post(text, parentID string) (Post, error) {
	body := map[string]string{"text": text}
	if parentID != "" {
		body["parent_id"] = parentID
	}
	var out Post
	err := c.postJSON(c.Base+"/api/posts?as="+url.QueryEscape(c.Actor), body, &out)
	return out, err
}

func (c *Client) Like(id string) error {
	return c.postJSON(c.Base+"/api/posts/"+url.PathEscape(id)+"/like?as="+url.QueryEscape(c.Actor), nil, nil)
}

func (c *Client) Follow(handle string) error {
	return c.postJSON(c.Base+"/api/accounts/"+url.PathEscape(handle)+"/follow?as="+url.QueryEscape(c.Actor), nil, nil)
}

func (c *Client) Unfollow(handle string) error {
	u := c.Base + "/api/accounts/" + url.PathEscape(handle) + "/follow?as=" + url.QueryEscape(c.Actor)
	return c.sendJSON(http.MethodDelete, u, nil, nil)
}

func (c *Client) Subscribe(ctx context.Context) (<-chan Post, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/api/events", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("events: status %d", resp.StatusCode)
	}

	out := make(chan Post, 32)
	go func() {
		defer resp.Body.Close()
		defer close(out)

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)

		var data strings.Builder
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "data: "):
				data.WriteString(strings.TrimPrefix(line, "data: "))
			case line == "":
				if data.Len() == 0 {
					continue
				}
				var p Post
				if err := json.Unmarshal([]byte(data.String()), &p); err == nil {
					select {
					case out <- p:
					case <-ctx.Done():
						return
					}
				}
				data.Reset()
			}
		}
	}()
	return out, nil
}

func (c *Client) getJSON(u string, v any) error {
	resp, err := c.HTTP.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s: %s", u, truncate(string(body), 200))
	}
	return json.Unmarshal(body, v)
}

func (c *Client) postJSON(u string, in, out any) error {
	return c.sendJSON(http.MethodPost, u, in, out)
}

func (c *Client) sendJSON(method, u string, in, out any) error {
	var reader io.Reader
	if in != nil {
		payload, err := json.Marshal(in)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, u, reader)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s", truncate(strings.TrimSpace(string(body)), 200))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(body, out)
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
