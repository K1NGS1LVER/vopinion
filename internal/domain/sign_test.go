package domain

import (
	"bytes"
	"testing"
	"time"
)

func TestSigningRoundTrip(t *testing.T) {
	pub, priv, err := NewSigningKey()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	if len(pub) != 32 || len(priv) != 64 {
		t.Fatalf("key sizes pub=%d priv=%d", len(pub), len(priv))
	}

	created := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	sig, err := SignPost(priv, "a_1", PostReply, "hello", created, "p_parent", "")
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !VerifyPostSig(pub, "a_1", PostReply, "hello", created, "p_parent", "", sig) {
		t.Fatal("valid signature rejected")
	}
}

func TestVerifyRejectsTampering(t *testing.T) {
	pub, priv, _ := NewSigningKey()
	created := time.Unix(1000, 0)
	sig, _ := SignPost(priv, "a_1", PostPost, "original", created, "", "")

	if VerifyPostSig(pub, "a_1", PostPost, "tampered", created, "", "", sig) {
		t.Fatal("tampered text should fail")
	}
	if VerifyPostSig(pub, "a_2", PostPost, "original", created, "", "", sig) {
		t.Fatal("tampered author should fail")
	}
	if VerifyPostSig(pub, "a_1", PostReply, "original", created, "", "", sig) {
		t.Fatal("tampered kind should fail")
	}
	if VerifyPostSig(pub, "a_1", PostPost, "original", created.Add(time.Second), "", "", sig) {
		t.Fatal("tampered timestamp should fail")
	}

	bad := append([]byte(nil), sig...)
	bad[0] ^= 0xff
	if VerifyPostSig(pub, "a_1", PostPost, "original", created, "", "", bad) {
		t.Fatal("corrupted signature should fail")
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	pub, _, _ := NewSigningKey()
	_, otherPriv, _ := NewSigningKey()
	created := time.Unix(1000, 0)
	sig, _ := SignPost(otherPriv, "a_1", PostPost, "x", created, "", "")

	if VerifyPostSig(pub, "a_1", PostPost, "x", created, "", "", sig) {
		t.Fatal("signature from another key should fail")
	}
	if VerifyPostSig(nil, "a_1", PostPost, "x", created, "", "", sig) {
		t.Fatal("nil public key should fail")
	}
	if VerifyPostSig(pub, "a_1", PostPost, "x", created, "", "", nil) {
		t.Fatal("nil signature should fail")
	}
}

func TestCanonicalIsStableAndDistinct(t *testing.T) {
	a := CanonicalPost("a_1", PostPost, "x", time.Unix(10, 0), "", "")
	b := CanonicalPost("a_1", PostPost, "x", time.Unix(10, 0), "", "")
	if !bytes.Equal(a, b) {
		t.Fatal("canonical bytes are not deterministic")
	}

	// Sub-second differences collapse to the same canonical form (Unix seconds).
	c := CanonicalPost("a_1", PostPost, "x", time.Unix(10, 999_000_000), "", "")
	if !bytes.Equal(a, c) {
		t.Fatal("canonical form should ignore sub-second precision")
	}

	d := CanonicalPost("a_1", PostPost, "y", time.Unix(10, 0), "", "")
	if bytes.Equal(a, d) {
		t.Fatal("different text produced identical canonical bytes")
	}

	// Length-prefixing must prevent field-boundary collisions.
	e := CanonicalPost("a", PostPost, "bc", time.Unix(10, 0), "", "")
	f := CanonicalPost("ab", PostPost, "c", time.Unix(10, 0), "", "")
	if bytes.Equal(e, f) {
		t.Fatal("field boundary collision in canonical encoding")
	}
}

func TestSignPostRejectsBadKey(t *testing.T) {
	if _, err := SignPost([]byte{1, 2, 3}, "a", PostPost, "x", time.Now(), "", ""); err == nil {
		t.Fatal("expected error for short private key")
	}
}
