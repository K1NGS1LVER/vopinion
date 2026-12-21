package store

import (
	"fmt"
	"strings"

	"vopinion/internal/domain"
)

func (s *Store) PostsByAuthors(authorIDs []string, limit int) ([]domain.PostView, error) {
	if len(authorIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	placeholders := make([]string, len(authorIDs))
	args := make([]any, 0, len(authorIDs)+1)
	for i, id := range authorIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, limit)

	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.author_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) MentionsOf(accountID string, limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p
		JOIN accounts a ON a.id = p.author_id
		JOIN posts parent ON parent.id = p.parent_id
		WHERE parent.author_id = ? AND p.author_id != ?
		ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`, accountID, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func (s *Store) Trending(limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.kind IN ('post', 'quote', 'task')
		ORDER BY (p.like_count * 2 + p.reply_count * 3 + p.repost_count * 4) DESC,
		         p.created_at DESC, p.rowid DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPostViews(rows, limit)
}

func collectPostViews(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}, limit int) ([]domain.PostView, error) {
	out := make([]domain.PostView, 0, limit)
	for rows.Next() {
		v, err := scanPostView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) IncrementPostCount(postID, field string) error {
	switch field {
	case "like_count", "reply_count", "repost_count":
	default:
		return fmt.Errorf("store: invalid count field %q", field)
	}
	_, err := s.db.Exec(`UPDATE posts SET `+field+` = `+field+` + 1 WHERE id = ?`, postID)
	return err
}
