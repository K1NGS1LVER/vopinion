package store

import (
	"database/sql"
	"encoding/json"

	"vopinion/internal/domain"
)

func (s *Store) UpsertPersona(p domain.Persona) error {
	traits, err := json.Marshal(p.Traits)
	if err != nil {
		return err
	}
	stances, err := json.Marshal(p.Stances)
	if err != nil {
		return err
	}
	goals, err := json.Marshal(p.Goals)
	if err != nil {
		return err
	}
	skills, err := json.Marshal(p.Skills)
	if err != nil {
		return err
	}
	style, err := json.Marshal(p.Style)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO personas (account_id, backstory, occupation, age, traits_json,
		                      stances_json, goals_json, skills_json, style_json, mood,
		                      base_interval_min, model_pref, temperature)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id) DO UPDATE SET
			backstory = excluded.backstory,
			occupation = excluded.occupation,
			age = excluded.age,
			traits_json = excluded.traits_json,
			stances_json = excluded.stances_json,
			goals_json = excluded.goals_json,
			skills_json = excluded.skills_json,
			style_json = excluded.style_json,
			mood = excluded.mood,
			base_interval_min = excluded.base_interval_min,
			model_pref = excluded.model_pref,
			temperature = excluded.temperature`,
		p.AccountID, p.Backstory, p.Occupation, p.Age, string(traits),
		string(stances), string(goals), string(skills), string(style), p.Mood,
		p.BaseIntervalMin, p.ModelPref, p.Temperature)
	return err
}

func (s *Store) PersonaByAccount(accountID string) (domain.Persona, error) {
	var (
		p                                     domain.Persona
		traits, stances, goals, skills, style string
	)
	err := s.db.QueryRow(`
		SELECT account_id, backstory, occupation, age, traits_json, stances_json,
		       goals_json, skills_json, style_json, mood, base_interval_min,
		       model_pref, temperature
		FROM personas WHERE account_id = ?`, accountID).Scan(
		&p.AccountID, &p.Backstory, &p.Occupation, &p.Age, &traits, &stances,
		&goals, &skills, &style, &p.Mood, &p.BaseIntervalMin, &p.ModelPref, &p.Temperature)
	if err != nil {
		return domain.Persona{}, err
	}
	if err := json.Unmarshal([]byte(traits), &p.Traits); err != nil {
		return domain.Persona{}, err
	}
	if err := json.Unmarshal([]byte(stances), &p.Stances); err != nil {
		return domain.Persona{}, err
	}
	if err := json.Unmarshal([]byte(goals), &p.Goals); err != nil {
		return domain.Persona{}, err
	}
	if err := json.Unmarshal([]byte(skills), &p.Skills); err != nil {
		return domain.Persona{}, err
	}
	if err := json.Unmarshal([]byte(style), &p.Style); err != nil {
		return domain.Persona{}, err
	}
	return p, nil
}

func (s *Store) PersonasFor(accountIDs []string) ([]domain.Persona, error) {
	out := make([]domain.Persona, 0, len(accountIDs))
	for _, id := range accountIDs {
		p, err := s.PersonaByAccount(id)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
