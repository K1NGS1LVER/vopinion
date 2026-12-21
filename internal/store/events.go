package store

import (
	"database/sql"
	"time"
)

type Event struct {
	ID          int64
	Tick        int64
	Kind        string
	PayloadJSON string
	CreatedAt   time.Time
}

func (s *Store) AppendEvent(tick int64, kind, payloadJSON string) error {
	_, err := s.db.Exec(`INSERT INTO events (tick, kind, payload_json, created_at)
		VALUES (?, ?, ?, ?)`, tick, kind, payloadJSON, time.Now().Unix())
	return err
}

func (s *Store) EventsByKind(kind string, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 10000
	}
	rows, err := s.db.Query(`SELECT id, tick, kind, payload_json, created_at
		FROM events WHERE kind = ? ORDER BY id ASC LIMIT ?`, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Event, 0, limit)
	for rows.Next() {
		var (
			e  Event
			ts int64
		)
		if err := rows.Scan(&e.ID, &e.Tick, &e.Kind, &e.PayloadJSON, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt = time.Unix(ts, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) EventsAfter(kind string, afterID int64, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id, tick, kind, payload_json, created_at
		FROM events WHERE kind = ? AND id > ? ORDER BY id ASC LIMIT ?`, kind, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Event, 0, limit)
	for rows.Next() {
		var (
			e  Event
			ts int64
		)
		if err := rows.Scan(&e.ID, &e.Tick, &e.Kind, &e.PayloadJSON, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt = time.Unix(ts, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) MaxEventID(kind string) (int64, error) {
	var id sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(id) FROM events WHERE kind = ?`, kind).Scan(&id)
	return id.Int64, err
}

func (s *Store) CountEvents(kind string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = ?`, kind).Scan(&n)
	return n, err
}

func (s *Store) AgentStances() ([]map[string]float64, error) {
	rows, err := s.db.Query(`
		SELECT p.stances_json FROM personas p
		JOIN accounts a ON a.id = p.account_id
		WHERE a.kind = 'agent'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []map[string]float64
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		stances := map[string]float64{}
		if err := jsonUnmarshal(raw, &stances); err != nil {
			return nil, err
		}
		out = append(out, stances)
	}
	return out, rows.Err()
}
