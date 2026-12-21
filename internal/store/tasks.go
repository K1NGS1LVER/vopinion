package store

import (
	"database/sql"
	"sort"
	"strings"
	"time"

	"vopinion/internal/domain"
)

func (s *Store) CreateTask(t domain.Task) error {
	now := t.CreatedAt
	if now.IsZero() {
		now = time.Now()
	}
	if t.UpdatedAt.IsZero() {
		t.UpdatedAt = now
	}
	var assignee, parent, postID any
	if t.AssigneeID != "" {
		assignee = t.AssigneeID
	}
	if t.ParentID != "" {
		parent = t.ParentID
	}
	if t.PostID != "" {
		postID = t.PostID
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`
		INSERT INTO tasks (id, creator_id, assignee_id, parent_id, title, body,
		                   post_id, status, result, review_note, tick, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.CreatorID, assignee, parent, t.Title, t.Body, postID, string(t.Status),
		t.Result, t.ReviewNote, t.Tick, now.Unix(), t.UpdatedAt.Unix())
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(t.BlockedBy))
	for _, blocker := range t.BlockedBy {
		if blocker == "" || blocker == t.ID || seen[blocker] {
			continue
		}
		seen[blocker] = true
		if _, err := tx.Exec(`
			INSERT INTO task_dependencies (task_id, blocked_by_id, created_at)
			VALUES (?, ?, ?)`, t.ID, blocker, now.Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const taskCols = `t.id, t.creator_id, t.assignee_id, t.parent_id, t.title, t.body, t.post_id,
	t.status, t.result, t.review_note, t.tick, t.created_at, t.updated_at,
	c.handle, COALESCE(a.handle, ''), COALESCE(pt.title, '')`

const taskJoin = `FROM tasks t
	JOIN accounts c ON c.id = t.creator_id
	LEFT JOIN accounts a ON a.id = t.assignee_id
	LEFT JOIN tasks pt ON pt.id = t.parent_id`

func scanTaskView(sc interface{ Scan(...any) error }) (domain.TaskView, error) {
	var (
		v                domain.TaskView
		assignee, parent sqlNullString
		postID           sqlNullString
		status           string
		created, updated int64
	)
	if err := sc.Scan(&v.ID, &v.CreatorID, &assignee, &parent, &v.Title, &v.Body, &postID,
		&status, &v.Result, &v.ReviewNote, &v.Tick, &created, &updated,
		&v.CreatorHandle, &v.AssigneeHandle, &v.ParentTitle); err != nil {
		return domain.TaskView{}, err
	}
	v.AssigneeID = assignee.String
	v.ParentID = parent.String
	v.PostID = postID.String
	v.Status = domain.TaskStatus(status)
	v.CreatedAt = time.Unix(created, 0)
	v.UpdatedAt = time.Unix(updated, 0)
	return v, nil
}

func (s *Store) TaskByID(id string) (domain.TaskView, error) {
	tasks, err := s.queryTasks(`SELECT `+taskCols+` `+taskJoin+` WHERE t.id = ?`, id)
	if err != nil {
		return domain.TaskView{}, err
	}
	if len(tasks) == 0 {
		return domain.TaskView{}, sql.ErrNoRows
	}
	return tasks[0], nil
}

func (s *Store) UpdateTask(t domain.Task) error {
	var assignee, parent any
	if t.AssigneeID != "" {
		assignee = t.AssigneeID
	}
	if t.ParentID != "" {
		parent = t.ParentID
	}
	_, err := s.db.Exec(`
		UPDATE tasks SET assignee_id = ?, parent_id = ?, title = ?, body = ?,
			status = ?, result = ?, review_note = ?, updated_at = ?
		WHERE id = ?`,
		assignee, parent, t.Title, t.Body, string(t.Status), t.Result,
		t.ReviewNote, t.UpdatedAt.Unix(), t.ID)
	return err
}

func (s *Store) TaskChildren(parentID string) ([]domain.TaskView, error) {
	return s.queryTasks(`SELECT `+taskCols+` `+taskJoin+`
		WHERE t.parent_id = ?
		ORDER BY t.created_at ASC, t.rowid ASC LIMIT 100`, parentID)
}

func (s *Store) TaskBlockers(taskID string) ([]domain.TaskView, error) {
	return s.queryTasks(`SELECT `+taskCols+`
		FROM task_dependencies d
		JOIN tasks t ON t.id = d.blocked_by_id
		JOIN accounts c ON c.id = t.creator_id
		LEFT JOIN accounts a ON a.id = t.assignee_id
		LEFT JOIN tasks pt ON pt.id = t.parent_id
		WHERE d.task_id = ?
		ORDER BY d.rowid ASC LIMIT 100`, taskID)
}

func (s *Store) TaskDependents(taskID string) ([]domain.TaskView, error) {
	return s.queryTasks(`SELECT `+taskCols+`
		FROM task_dependencies d
		JOIN tasks t ON t.id = d.task_id
		JOIN accounts c ON c.id = t.creator_id
		LEFT JOIN accounts a ON a.id = t.assignee_id
		LEFT JOIN tasks pt ON pt.id = t.parent_id
		WHERE d.blocked_by_id = ?
		ORDER BY t.created_at ASC, t.rowid ASC LIMIT 100`, taskID)
}

func (s *Store) TaskDependsOn(taskID, blockerID string) (bool, error) {
	if taskID == blockerID {
		return true, nil
	}
	var exists int
	err := s.db.QueryRow(`
		WITH RECURSIVE chain(id) AS (
		  SELECT blocked_by_id FROM task_dependencies WHERE task_id = ?
		  UNION
		  SELECT d.blocked_by_id FROM task_dependencies d
		  JOIN chain ON d.task_id = chain.id
		)
		SELECT EXISTS(SELECT 1 FROM chain WHERE id = ?)`, taskID, blockerID).Scan(&exists)
	return exists == 1, err
}

func (s *Store) ListTasks(status string, limit int) ([]domain.TaskView, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT ` + taskCols + ` ` + taskJoin
	args := []any{}
	if status != "" {
		query += ` WHERE t.status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY t.created_at DESC, t.rowid DESC LIMIT ?`
	args = append(args, limit)
	return s.queryTasks(query, args...)
}

func (s *Store) TaskInbox(accountID string, limit int) ([]domain.TaskView, error) {
	if limit <= 0 {
		limit = 10
	}
	active, err := s.queryTasks(`SELECT `+taskCols+` `+taskJoin+`
		WHERE (t.assignee_id = ? AND t.status IN ('claimed', 'submitted'))
		   OR (t.creator_id = ? AND t.status = 'submitted')
		ORDER BY CASE WHEN t.assignee_id = ? THEN 0 ELSE 1 END,
		         t.updated_at DESC, t.rowid DESC LIMIT ?`,
		accountID, accountID, accountID, limit)
	if err != nil {
		return nil, err
	}
	if len(active) >= limit {
		return active[:limit], nil
	}

	open, err := s.queryTasks(`SELECT ` + taskCols + ` ` + taskJoin + `
		WHERE t.status = 'open'
		ORDER BY t.updated_at DESC, t.rowid DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}

	var skills []string
	if p, err := s.PersonaByAccount(accountID); err == nil {
		skills = p.Skills
	}
	for i := range open {
		open[i].MatchSkills = matchedSkills(skills, open[i].Title+" "+open[i].Body)
	}
	sort.SliceStable(open, func(i, j int) bool {
		bi, bj := open[i].IsBlocked(), open[j].IsBlocked()
		if bi != bj {
			return !bi
		}
		return len(open[i].MatchSkills) > len(open[j].MatchSkills)
	})

	out := make([]domain.TaskView, 0, limit)
	out = append(out, active...)
	for _, t := range open {
		if len(out) >= limit {
			break
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Store) queryTasks(query string, args ...any) ([]domain.TaskView, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.TaskView{}
	for rows.Next() {
		v, err := scanTaskView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.hydrateBlockedBy(out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) hydrateBlockedBy(tasks []domain.TaskView) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[string]*domain.TaskView, len(tasks))
	args := make([]any, 0, len(tasks))
	for i := range tasks {
		byID[tasks[i].ID] = &tasks[i]
		args = append(args, tasks[i].ID)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(tasks)), ",")
	rows, err := s.db.Query(`
		SELECT d.task_id, d.blocked_by_id
		FROM task_dependencies d
		JOIN tasks b ON b.id = d.blocked_by_id
		WHERE b.status <> 'done' AND d.task_id IN (`+placeholders+`)
		ORDER BY d.rowid ASC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var taskID, blockerID string
		if err := rows.Scan(&taskID, &blockerID); err != nil {
			return err
		}
		if v, ok := byID[taskID]; ok {
			v.BlockedBy = append(v.BlockedBy, blockerID)
		}
	}
	return rows.Err()
}

func matchedSkills(skills []string, text string) []string {
	lower := strings.ToLower(text)
	var out []string
	for _, skill := range skills {
		term := strings.ToLower(strings.TrimSpace(skill))
		if term != "" && containsTerm(lower, term) {
			out = append(out, skill)
		}
	}
	return out
}

func containsTerm(text, term string) bool {
	for start := 0; start <= len(text)-len(term); {
		idx := strings.Index(text[start:], term)
		if idx < 0 {
			return false
		}
		idx += start
		beforeOK := idx == 0 || !isTermByte(text[idx-1])
		after := idx + len(term)
		afterOK := after == len(text) || !isTermByte(text[after])
		if beforeOK && afterOK {
			return true
		}
		start = idx + 1
	}
	return false
}

func isTermByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9'
}

func (s *Store) TaskNotifications(accountID string, limit int) ([]domain.TaskView, error) {
	if limit <= 0 {
		limit = 20
	}
	return s.queryTasks(`SELECT `+taskCols+` `+taskJoin+`
		WHERE (t.assignee_id = ? AND t.status = 'claimed')
		   OR (t.creator_id = ? AND t.status = 'submitted')
		   OR (t.assignee_id = ? AND t.status IN ('done', 'rejected'))
		ORDER BY t.updated_at DESC, t.rowid DESC LIMIT ?`,
		accountID, accountID, accountID, limit)
}

func (s *Store) TaskDepth(id string) (int, error) {
	depth := 0
	cur := id
	for cur != "" {
		var parent sqlNullString
		err := s.db.QueryRow(`SELECT parent_id FROM tasks WHERE id = ?`, cur).Scan(&parent)
		if err != nil {
			return 0, err
		}
		if !parent.Valid || parent.String == "" {
			return depth, nil
		}
		depth++
		if depth > 64 {
			return depth, nil
		}
		cur = parent.String
	}
	return depth, nil
}

type TaskStats struct {
	Total                int
	Open                 int
	Claimed              int
	Submitted            int
	Done                 int
	Rejected             int
	Orphans              int
	Blocked              int
	Ready                int
	DependencyViolations int
	MaxDepth             int
}

func (s *Store) TaskStats() (TaskStats, error) {
	var st TaskStats
	err := s.db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM tasks),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'open'),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'claimed'),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'submitted'),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'done'),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'rejected'),
		  (SELECT COUNT(*) FROM tasks WHERE status = 'submitted')
	`).Scan(&st.Total, &st.Open, &st.Claimed, &st.Submitted, &st.Done, &st.Rejected, &st.Orphans)
	if err != nil {
		return TaskStats{}, err
	}
	err = s.db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM tasks t
		     WHERE t.status IN ('open', 'claimed')
		       AND EXISTS (
		         SELECT 1 FROM task_dependencies d
		         JOIN tasks b ON b.id = d.blocked_by_id
		         WHERE d.task_id = t.id AND b.status <> 'done')),
		  (SELECT COUNT(*) FROM tasks t
		     WHERE t.status = 'open'
		       AND NOT EXISTS (
		         SELECT 1 FROM task_dependencies d
		         JOIN tasks b ON b.id = d.blocked_by_id
		         WHERE d.task_id = t.id AND b.status <> 'done')),
		  (SELECT COUNT(*) FROM tasks t
		     WHERE t.status IN ('submitted', 'done')
		       AND EXISTS (
		         SELECT 1 FROM task_dependencies d
		         JOIN tasks b ON b.id = d.blocked_by_id
		         WHERE d.task_id = t.id AND b.status <> 'done'))
	`).Scan(&st.Blocked, &st.Ready, &st.DependencyViolations)
	if err != nil {
		return TaskStats{}, err
	}
	err = s.db.QueryRow(`
		WITH RECURSIVE tree(id, depth) AS (
		  SELECT id, 0 FROM tasks WHERE parent_id IS NULL
		  UNION ALL
		  SELECT t.id, tr.depth + 1 FROM tasks t JOIN tree tr ON t.parent_id = tr.id
		  WHERE tr.depth < 64
		)
		SELECT COALESCE(MAX(depth), 0) FROM tree
	`).Scan(&st.MaxDepth)
	if err != nil {
		return TaskStats{}, err
	}
	return st, nil
}

func (s *Store) AccountTaskStats(accountID string) (created, assigned, done int, err error) {
	err = s.db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM tasks WHERE creator_id = ?),
		  (SELECT COUNT(*) FROM tasks WHERE assignee_id = ?),
		  (SELECT COUNT(*) FROM tasks WHERE assignee_id = ? AND status = 'done')`,
		accountID, accountID, accountID).Scan(&created, &assigned, &done)
	return
}
