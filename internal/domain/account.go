package domain

import "time"

type AccountKind string

const (
	KindHuman AccountKind = "human"
	KindAgent AccountKind = "agent"
)

type Account struct {
	ID           string
	Handle       string
	DisplayName  string
	Kind         AccountKind
	OwnerID      string
	Bio          string
	AvatarURL    string
	PasswordHash string
	PubKey       []byte
	CreatedAt    time.Time
}
