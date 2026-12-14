package store

import (
	"database/sql"
	"strings"

	"vopinion/internal/domain"
)

func (s *Store) PostsBefore(rowID int64, limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.rowid < ?
		ORDER BY p.rowid DESC LIMIT ?`, rowID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) SearchPosts(query string, limit int) ([]domain.PostView, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return s.Trending(limit)
	}
	if limit <= 0 {
		limit = 30
	}
	like := "%" + query + "%"
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE LOWER(p.text) LIKE ? OR LOWER(a.handle) LIKE ? OR LOWER(a.display_name) LIKE ?
		ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) SearchAccounts(query string, limit int) ([]domain.Account, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	if limit <= 0 {
		limit = 20
	}

	var (
		rows *sql.Rows
		err  error
	)
	if query == "" {
		rows, err = s.db.Query(`SELECT `+accountCols+` FROM accounts
			ORDER BY kind, handle LIMIT ?`, limit)
	} else {
		like := "%" + query + "%"
		rows, err = s.db.Query(`SELECT `+accountCols+` FROM accounts
			WHERE LOWER(handle) LIKE ? OR LOWER(display_name) LIKE ? OR LOWER(bio) LIKE ?
			ORDER BY kind, handle LIMIT ?`, like, like, like, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Account, 0, limit)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Unfollow(followerID, followeeID string) error {
	_, err := s.db.Exec(`DELETE FROM follows WHERE follower_id = ? AND followee_id = ?`,
		followerID, followeeID)
	return err
}
