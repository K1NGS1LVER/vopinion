package store

import (
	"database/sql"
	"time"
)

func (s *Store) ReplyDepth(postID string) (int, error) {
	depth := 0
	id := postID
	for depth < 32 {
		var parent sql.NullString
		err := s.db.QueryRow(`SELECT parent_id FROM posts WHERE id = ?`, id).Scan(&parent)
		if err == sql.ErrNoRows {
			return depth, nil
		}
		if err != nil {
			return 0, err
		}
		if !parent.Valid || parent.String == "" {
			return depth, nil
		}
		id = parent.String
		depth++
	}
	return depth, nil
}

func (s *Store) HasRepliedTo(authorID, parentID string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM posts WHERE author_id = ? AND parent_id = ? LIMIT 1`,
		authorID, parentID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) HasReposted(authorID, postID string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM posts
		WHERE author_id = ? AND quoted_id = ? AND kind = 'repost' LIMIT 1`,
		authorID, postID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) AgentSpecs() ([]AgentRecord, error) {
	rows, err := s.db.Query(`
		SELECT a.id, a.handle, COALESCE(p.traits_json, '{}')
		FROM accounts a
		LEFT JOIN personas p ON p.account_id = a.id
		WHERE a.kind = 'agent'
		ORDER BY a.handle`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AgentRecord
	for rows.Next() {
		var (
			id, handle, traits string
		)
		if err := rows.Scan(&id, &handle, &traits); err != nil {
			return nil, err
		}
		out = append(out, AgentRecord{ID: id, Handle: handle, TraitsJSON: traits})
	}
	return out, rows.Err()
}

type AgentRecord struct {
	ID         string
	Handle     string
	TraitsJSON string
}

func (s *Store) CountPostsBy(accountID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM posts WHERE author_id = ?`, accountID).Scan(&n)
	return n, err
}

func (s *Store) EventsSince(tick int64, limit int) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM posts WHERE tick >= ?`, tick).Scan(&n)
	return n, err
}

func (s *Store) TouchSimTick(tick int64, running bool, speed float64) error {
	r := 0
	if running {
		r = 1
	}
	_, err := s.db.Exec(`UPDATE sim_state SET tick = ?, running = ?, speed = ? WHERE id = 1`,
		tick, r, speed)
	return err
}

func (s *Store) Now() time.Time { return time.Now() }
