package store

func (s *Store) AddTokenUsage(provider, model, day string, in, out, calls int, limitHit bool) error {
	_, err := s.db.Exec(`
		INSERT INTO token_ledger (provider, model, day, input_tokens, output_tokens, calls, limit_hits)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(provider, model, day) DO UPDATE SET
			input_tokens  = input_tokens  + excluded.input_tokens,
			output_tokens = output_tokens + excluded.output_tokens,
			calls         = calls         + excluded.calls,
			limit_hits    = limit_hits    + excluded.limit_hits`,
		provider, model, day, in, out, calls, boolToInt(limitHit))
	return err
}

func (s *Store) TokenUsage(provider, day string) (in, out, calls, hits int, err error) {
	err = s.db.QueryRow(`
		SELECT COALESCE(SUM(input_tokens), 0),
		       COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(calls), 0),
		       COALESCE(SUM(limit_hits), 0)
		FROM token_ledger WHERE provider = ? AND day = ?`, provider, day).
		Scan(&in, &out, &calls, &hits)
	return
}

func (s *Store) TokenUsageByModel(day string) (map[string][4]int, error) {
	rows, err := s.db.Query(`
		SELECT provider || '/' || model,
		       COALESCE(SUM(input_tokens), 0),
		       COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(calls), 0),
		       COALESCE(SUM(limit_hits), 0)
		FROM token_ledger WHERE day = ? GROUP BY provider, model`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string][4]int{}
	for rows.Next() {
		var (
			key         string
			in, o, c, h int
		)
		if err := rows.Scan(&key, &in, &o, &c, &h); err != nil {
			return nil, err
		}
		out[key] = [4]int{in, o, c, h}
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
