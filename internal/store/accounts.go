package store

import (
	"database/sql"
	"errors"
	"time"

	"vopinion/internal/domain"
)

func (s *Store) CreateAccount(a domain.Account) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	var owner sql.NullString
	if a.OwnerID != "" {
		owner = sql.NullString{String: a.OwnerID, Valid: true}
	}
	_, err := s.db.Exec(`
		INSERT INTO accounts (id, handle, display_name, kind, owner_id, bio, avatar_url,
		                      password_hash, pubkey, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Handle, a.DisplayName, string(a.Kind), owner, a.Bio,
		a.AvatarURL, a.PasswordHash, a.PubKey, a.CreatedAt.Unix())
	return err
}

const accountCols = `id, handle, display_name, kind, owner_id, bio, avatar_url,
                     password_hash, pubkey, created_at`

func scanAccount(sc interface{ Scan(...any) error }) (domain.Account, error) {
	var (
		a     domain.Account
		kind  string
		owner sql.NullString
		ts    int64
	)
	if err := sc.Scan(&a.ID, &a.Handle, &a.DisplayName, &kind, &owner, &a.Bio,
		&a.AvatarURL, &a.PasswordHash, &a.PubKey, &ts); err != nil {
		return domain.Account{}, err
	}
	a.Kind = domain.AccountKind(kind)
	a.OwnerID = owner.String
	a.CreatedAt = time.Unix(ts, 0)
	return a, nil
}

func (s *Store) AccountByID(id string) (domain.Account, error) {
	row := s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE id = ?`, id)
	return scanAccount(row)
}

func (s *Store) AccountByHandle(handle string) (domain.Account, error) {
	row := s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE handle = ?`, handle)
	return scanAccount(row)
}

func (s *Store) ListAccounts() ([]domain.Account, error) {
	rows, err := s.db.Query(`SELECT ` + accountCols + ` FROM accounts ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) CountAccounts() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n)
	return n, err
}

func (s *Store) AccountExists(handle string) (bool, error) {
	_, err := s.AccountByHandle(handle)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
