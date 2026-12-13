package store

import (
	"time"

	"vopinion/internal/domain"
)

func (s *Store) CreateMemory(m domain.Memory) error {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	if m.LastAccess.IsZero() {
		m.LastAccess = m.CreatedAt
	}
	_, err := s.db.Exec(`
		INSERT INTO memories (id, account_id, kind, text, post_id, importance,
		                      embedding, tick, created_at, last_access, access_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.AccountID, string(m.Kind), m.Text, nullString(m.PostID), m.Importance,
		encodeEmbedding(m.Embedding), m.Tick, m.CreatedAt.Unix(), m.LastAccess.Unix(), m.AccessCount)
	return err
}

func (s *Store) MemoriesFor(accountID string, limit int) ([]domain.Memory, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(`
		SELECT id, account_id, kind, text, COALESCE(post_id, ''), importance, embedding,
		       tick, created_at, last_access, access_count
		FROM memories WHERE account_id = ?
		ORDER BY created_at DESC, rowid DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Memory, 0, limit)
	for rows.Next() {
		var (
			m             domain.Memory
			kind          string
			created, last int64
			emb           []byte
		)
		if err := rows.Scan(&m.ID, &m.AccountID, &kind, &m.Text, &m.PostID, &m.Importance,
			&emb, &m.Tick, &created, &last, &m.AccessCount); err != nil {
			return nil, err
		}
		m.Kind = domain.MemoryKind(kind)
		m.Embedding = decodeEmbedding(emb)
		m.CreatedAt = time.Unix(created, 0)
		m.LastAccess = time.Unix(last, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) TouchMemory(id string, now time.Time) error {
	_, err := s.db.Exec(`UPDATE memories SET last_access = ?, access_count = access_count + 1
		WHERE id = ?`, now.Unix(), id)
	return err
}

func (s *Store) CountMemories(accountID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM memories WHERE account_id = ?`, accountID).Scan(&n)
	return n, err
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
