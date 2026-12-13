package domain

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"
)

func NewSigningKey() (publicKey, privateKey []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("sign: generate key: %w", err)
	}
	return pub, priv, nil
}

func CanonicalPost(authorID string, kind PostKind, text string, createdAt time.Time, parentID, quotedID string) []byte {
	h := sha256.New()
	writeString := func(s string) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}

	writeString(authorID)
	writeString(string(kind))
	writeString(text)

	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(createdAt.Unix()))
	h.Write(ts[:])

	writeString(parentID)
	writeString(quotedID)

	return h.Sum(nil)
}

func SignPost(privateKey []byte, authorID string, kind PostKind, text string, createdAt time.Time, parentID, quotedID string) ([]byte, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("sign: invalid private key size %d", len(privateKey))
	}
	return ed25519.Sign(ed25519.PrivateKey(privateKey),
		CanonicalPost(authorID, kind, text, createdAt, parentID, quotedID)), nil
}

func VerifyPostSig(publicKey []byte, authorID string, kind PostKind, text string, createdAt time.Time, parentID, quotedID string, sig []byte) bool {
	if len(publicKey) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(publicKey),
		CanonicalPost(authorID, kind, text, createdAt, parentID, quotedID), sig)
}
