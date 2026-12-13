package store

import (
	"time"

	"vopinion/internal/domain"
)

func (s *Store) CreatePost(p domain.Post) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	var parent, root, media, quoted any
	if p.ParentID != "" {
		parent = p.ParentID
	}
	if p.RootID != "" {
		root = p.RootID
	}
	if p.MediaID != "" {
		media = p.MediaID
	}
	if p.QuotedID != "" {
		quoted = p.QuotedID
	}
	_, err := s.db.Exec(`
		INSERT INTO posts (id, author_id, parent_id, root_id, kind, text, media_id,
		                   quoted_id, tick, created_at, embedding, sig)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.AuthorID, parent, root, string(p.Kind), p.Text, media,
		quoted, p.Tick, p.CreatedAt.Unix(), encodeEmbedding(p.Embedding), p.Sig)
	return err
}

const postCols = `p.id, p.author_id, p.parent_id, p.root_id, p.kind, p.text, p.media_id,
                  p.quoted_id, p.tick, p.created_at, p.embedding, p.sig,
                  p.like_count, p.reply_count, p.repost_count,
                  a.handle, a.display_name, a.kind, p.rowid`

func scanPostView(sc interface{ Scan(...any) error }) (domain.PostView, error) {
	var (
		v                           domain.PostView
		parent, root, media, quoted sqlNullString
		kind, accKind               string
		ts                          int64
		emb                         []byte
	)
	if err := sc.Scan(&v.ID, &v.AuthorID, &parent, &root, &kind, &v.Text, &media,
		&quoted, &v.Tick, &ts, &emb, &v.Sig, &v.LikeCount, &v.ReplyCount,
		&v.RepostCount, &v.Handle, &v.DisplayName, &accKind, &v.RowID); err != nil {
		return domain.PostView{}, err
	}
	v.ParentID = parent.String
	v.RootID = root.String
	v.MediaID = media.String
	v.QuotedID = quoted.String
	v.Kind = domain.PostKind(kind)
	v.AccountKind = domain.AccountKind(accKind)
	v.CreatedAt = time.Unix(ts, 0)
	v.Embedding = decodeEmbedding(emb)
	return v, nil
}

type sqlNullString struct {
	String string
	Valid  bool
}

func (n *sqlNullString) Scan(v any) error {
	if v == nil {
		n.String, n.Valid = "", false
		return nil
	}
	switch x := v.(type) {
	case string:
		n.String, n.Valid = x, true
	case []byte:
		n.String, n.Valid = string(x), true
	}
	return nil
}

func (s *Store) PostByID(id string) (domain.PostView, error) {
	row := s.db.QueryRow(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id WHERE p.id = ?`, id)
	return scanPostView(row)
}

func (s *Store) Timeline(limit int) ([]domain.PostView, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT `+postCols+`
		FROM posts p JOIN accounts a ON a.id = p.author_id
		ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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

func (s *Store) CountPosts() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM posts`).Scan(&n)
	return n, err
}

func (s *Store) Follow(followerID, followeeID string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO follows (follower_id, followee_id, created_at)
		VALUES (?, ?, ?)`, followerID, followeeID, time.Now().Unix())
	return err
}

func (s *Store) Following(accountID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT followee_id FROM follows WHERE follower_id = ?`, accountID)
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
