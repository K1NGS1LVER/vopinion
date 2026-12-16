package store

import (
	"database/sql"
	"time"
)

func (s *Store) Like(accountID, postID string) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO likes (account_id, post_id, created_at)
		VALUES (?, ?, ?)`, accountID, postID, time.Now().Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) HasLiked(accountID, postID string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM likes WHERE account_id = ? AND post_id = ?`,
		accountID, postID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) LikedSet(accountID string) (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT post_id FROM likes WHERE account_id = ?`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) RepostedSet(accountID string) (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT quoted_id FROM posts
		WHERE author_id = ? AND kind = 'repost' AND quoted_id IS NOT NULL`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) IsFollowing(followerID, followeeID string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM follows WHERE follower_id = ? AND followee_id = ?`,
		followerID, followeeID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) Followers(accountID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT follower_id FROM follows WHERE followee_id = ?`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) UpsertAffinity(accountID, otherID string, delta float64, now time.Time) error {
	_, err := s.db.Exec(`
		INSERT INTO relationships (account_id, other_id, affinity, interactions, updated_at)
		VALUES (?, ?, ?, 1, ?)
		ON CONFLICT(account_id, other_id) DO UPDATE SET
			affinity = affinity + excluded.affinity,
			interactions = interactions + 1,
			updated_at = excluded.updated_at`,
		accountID, otherID, delta, now.Unix())
	return err
}

func (s *Store) Affinity(accountID, otherID string) (float64, error) {
	var a float64
	err := s.db.QueryRow(`SELECT affinity FROM relationships WHERE account_id = ? AND other_id = ?`,
		accountID, otherID).Scan(&a)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return a, err
}
