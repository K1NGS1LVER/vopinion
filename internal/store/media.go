package store

import (
	"database/sql"
	"time"

	"vopinion/internal/domain"
)

func (s *Store) CreateMedia(m domain.Media) error {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	if m.Status == "" {
		m.Status = domain.MediaPending
	}
	_, err := s.db.Exec(`
		INSERT INTO media (id, path, sha256, prompt, alt, generator, status,
		                   width, height, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Path, m.SHA256, m.Prompt, m.Alt, m.Generator, m.Status,
		m.Width, m.Height, m.CreatedAt.Unix())
	return err
}

func (s *Store) MediaByID(id string) (domain.Media, error) {
	var (
		m  domain.Media
		ts int64
	)
	err := s.db.QueryRow(`
		SELECT id, path, sha256, prompt, alt, generator, status, width, height, created_at
		FROM media WHERE id = ?`, id).
		Scan(&m.ID, &m.Path, &m.SHA256, &m.Prompt, &m.Alt, &m.Generator,
			&m.Status, &m.Width, &m.Height, &ts)
	if err != nil {
		return domain.Media{}, err
	}
	m.CreatedAt = time.Unix(ts, 0)
	return m, nil
}

func (s *Store) MediaBySHA(sha string) (domain.Media, error) {
	if sha == "" {
		return domain.Media{}, sql.ErrNoRows
	}
	var (
		m  domain.Media
		ts int64
	)
	err := s.db.QueryRow(`
		SELECT id, path, sha256, prompt, alt, generator, status, width, height, created_at
		FROM media WHERE sha256 = ? AND status = 'ready' LIMIT 1`, sha).
		Scan(&m.ID, &m.Path, &m.SHA256, &m.Prompt, &m.Alt, &m.Generator,
			&m.Status, &m.Width, &m.Height, &ts)
	if err != nil {
		return domain.Media{}, err
	}
	m.CreatedAt = time.Unix(ts, 0)
	return m, nil
}

func (s *Store) UpdateMedia(m domain.Media) error {
	_, err := s.db.Exec(`
		UPDATE media SET path = ?, sha256 = ?, generator = ?, status = ?,
		                 width = ?, height = ?
		WHERE id = ?`,
		m.Path, m.SHA256, m.Generator, m.Status, m.Width, m.Height, m.ID)
	return err
}

func (s *Store) AttachPostMedia(postID, mediaID string) error {
	_, err := s.db.Exec(`UPDATE posts SET media_id = ? WHERE id = ?`, mediaID, postID)
	return err
}
