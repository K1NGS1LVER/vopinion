package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"vopinion/internal/domain"
)

var rawBase64 = base64.RawStdEncoding

const (
	argonMemory      = 64 * 1024
	argonIterations  = 3
	argonParallelism = 2
	argonSaltLen     = 16
	argonKeyLen      = 32
)

func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonIterations, argonParallelism,
		rawBase64.EncodeToString(salt), rawBase64.EncodeToString(key)), nil
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}

	salt, err := rawBase64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := rawBase64.DecodeString(parts[5])
	if err != nil {
		return false
	}

	got := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(want, got) == 1
}

func (s *Store) SetPasswordHash(accountID, hash string) error {
	_, err := s.db.Exec(`UPDATE accounts SET password_hash = ? WHERE id = ?`, hash, accountID)
	return err
}

func randomToken(bytes int) (string, error) {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateSession(accountID string, ttl time.Duration) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", fmt.Errorf("auth: token: %w", err)
	}
	_, err = s.db.Exec(`INSERT INTO sessions (token, account_id, expires_at) VALUES (?, ?, ?)`,
		hashToken(token), accountID, time.Now().Add(ttl).Unix())
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) SessionAccount(token string) (domain.Account, error) {
	if token == "" {
		return domain.Account{}, sql.ErrNoRows
	}
	hashed := hashToken(token)

	var (
		accountID string
		expires   int64
	)
	err := s.db.QueryRow(`SELECT account_id, expires_at FROM sessions WHERE token = ?`, hashed).
		Scan(&accountID, &expires)
	if err != nil {
		return domain.Account{}, err
	}
	if time.Now().Unix() > expires {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token = ?`, hashed)
		return domain.Account{}, sql.ErrNoRows
	}
	return s.AccountByID(accountID)
}

func (s *Store) DeleteSession(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = ?`, hashToken(token))
	return err
}

func (s *Store) IssueAgentToken(accountID, label string) (string, error) {
	random, err := randomToken(24)
	if err != nil {
		return "", err
	}
	token := "vp_" + random

	_, err = s.db.Exec(`INSERT INTO agent_tokens (token_hash, account_id, label, created_at)
		VALUES (?, ?, ?, ?)`, hashToken(token), accountID, label, time.Now().Unix())
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) AgentTokenAccount(token string) (domain.Account, error) {
	if token == "" {
		return domain.Account{}, sql.ErrNoRows
	}
	var accountID string
	err := s.db.QueryRow(`SELECT account_id FROM agent_tokens
		WHERE token_hash = ? AND revoked_at IS NULL`, hashToken(token)).Scan(&accountID)
	if err != nil {
		return domain.Account{}, err
	}
	return s.AccountByID(accountID)
}

func (s *Store) RevokeAgentToken(accountID, label string) (int64, error) {
	res, err := s.db.Exec(`UPDATE agent_tokens SET revoked_at = ?
		WHERE account_id = ? AND label = ? AND revoked_at IS NULL`,
		time.Now().Unix(), accountID, label)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) EnsureAgentKeys(accountID string) (publicKey, privateKey []byte, err error) {
	err = s.db.QueryRow(`SELECT public_key, private_key FROM agent_keys WHERE account_id = ?`,
		accountID).Scan(&publicKey, &privateKey)
	if err == nil {
		return publicKey, privateKey, nil
	}
	if err != sql.ErrNoRows {
		return nil, nil, err
	}

	publicKey, privateKey, err = domain.NewSigningKey()
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.db.Exec(`INSERT INTO agent_keys (account_id, public_key, private_key, created_at)
		VALUES (?, ?, ?, ?)`, accountID, publicKey, privateKey, time.Now().Unix()); err != nil {
		return nil, nil, err
	}
	if _, err := s.db.Exec(`UPDATE accounts SET pubkey = ? WHERE id = ?`, publicKey, accountID); err != nil {
		return nil, nil, err
	}
	return publicKey, privateKey, nil
}

func (s *Store) CreateSignedPost(p domain.Post) error {
	if err := s.CreatePost(p); err != nil {
		return err
	}

	actor, err := s.AccountByID(p.AuthorID)
	if err != nil {
		return err
	}
	if actor.Kind != domain.KindAgent {
		return nil
	}

	_, privateKey, err := s.EnsureAgentKeys(p.AuthorID)
	if err != nil {
		return err
	}
	sig, err := domain.SignPost(privateKey, p.AuthorID, p.Kind, p.Text, p.CreatedAt, p.ParentID, p.QuotedID)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE posts SET sig = ? WHERE id = ?`, sig, p.ID)
	return err
}

type PostVerification struct {
	Signed    bool
	Valid     bool
	Algorithm string
	Handle    string
}

func (s *Store) VerifyPost(postID string) (PostVerification, error) {
	var (
		authorID       string
		kind, text     string
		created        int64
		parent, quoted sql.NullString
		sig            []byte
		pubkey         []byte
		handle         string
	)
	err := s.db.QueryRow(`
		SELECT p.author_id, p.kind, p.text, p.created_at, p.parent_id, p.quoted_id,
		       p.sig, a.pubkey, a.handle
		FROM posts p JOIN accounts a ON a.id = p.author_id
		WHERE p.id = ?`, postID).
		Scan(&authorID, &kind, &text, &created, &parent, &quoted, &sig, &pubkey, &handle)
	if err != nil {
		return PostVerification{}, err
	}

	if len(sig) == 0 {
		return PostVerification{Signed: false, Valid: false, Algorithm: "ed25519", Handle: handle}, nil
	}
	valid := domain.VerifyPostSig(pubkey, authorID, domain.PostKind(kind), text,
		time.Unix(created, 0), parent.String, quoted.String, sig)
	return PostVerification{Signed: true, Valid: valid, Algorithm: "ed25519", Handle: handle}, nil
}

func (s *Store) AgentPostVerification() (checked, unverified int, err error) {
	rows, err := s.db.Query(`SELECT p.id FROM posts p JOIN accounts a ON a.id = p.author_id WHERE a.kind = 'agent'`)
	if err != nil {
		return 0, 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, err
	}
	_ = rows.Close()
	for _, id := range ids {
		v, err := s.VerifyPost(id)
		if err != nil {
			return checked, unverified, err
		}
		checked++
		if !v.Signed || !v.Valid {
			unverified++
		}
	}
	return checked, unverified, nil
}
