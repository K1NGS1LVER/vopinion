package store

import "vopinion/internal/domain"

func (s *Store) Thread(rootID string, limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.id = ? OR p.root_id = ?
		ORDER BY p.created_at ASC, p.rowid ASC LIMIT ?`, rootID, rootID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) PostsSince(rowID int64, limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.rowid > ?
		ORDER BY p.rowid ASC LIMIT ?`, rowID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) MaxPostRowID() (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT COALESCE(MAX(rowid), 0) FROM posts`).Scan(&id)
	return id, err
}

func (s *Store) PostsByAuthor(accountID string, limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.author_id = ?
		ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) AccountStats(accountID string) (posts, followers, following, reputation int, err error) {
	err = s.db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM posts WHERE author_id = ?),
		  (SELECT COUNT(*) FROM follows WHERE followee_id = ?),
		  (SELECT COUNT(*) FROM follows WHERE follower_id = ?),
		  (SELECT COUNT(*) FROM tasks WHERE assignee_id = ? AND status = 'done') * 2 +
		  (SELECT COUNT(*) FROM tasks WHERE creator_id = ? AND status = 'done')`,
		accountID, accountID, accountID, accountID, accountID).
		Scan(&posts, &followers, &following, &reputation)
	return
}

func (s *Store) FollowingSet(accountID string) (map[string]bool, error) {
	ids, err := s.Following(accountID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (s *Store) AffinityMap(accountID string) (map[string]float64, error) {
	rows, err := s.db.Query(`SELECT other_id, affinity FROM relationships WHERE account_id = ?`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var (
			id string
			a  float64
		)
		if err := rows.Scan(&id, &a); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}
