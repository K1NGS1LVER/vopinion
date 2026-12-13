package store

import (
	"database/sql"

	"vopinion/internal/domain"
)

func (s *Store) EnsureSimState(seed int64) (domain.SimState, error) {
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO sim_state (id, running, speed, tick, rng_seed)
		VALUES (1, 0, 1, 0, ?)`, seed); err != nil {
		return domain.SimState{}, err
	}
	return s.SimState()
}

func (s *Store) SimState() (domain.SimState, error) {
	var (
		st      domain.SimState
		running int
	)
	err := s.db.QueryRow(`SELECT running, speed, tick, rng_seed FROM sim_state WHERE id = 1`).
		Scan(&running, &st.Speed, &st.Tick, &st.RNGSeed)
	if err == sql.ErrNoRows {
		return domain.SimState{}, nil
	}
	st.Running = running == 1
	return st, err
}

func (s *Store) SaveSimState(st domain.SimState) error {
	running := 0
	if st.Running {
		running = 1
	}
	_, err := s.db.Exec(`UPDATE sim_state SET running = ?, speed = ?, tick = ?, rng_seed = ?
		WHERE id = 1`, running, st.Speed, st.Tick, st.RNGSeed)
	return err
}
