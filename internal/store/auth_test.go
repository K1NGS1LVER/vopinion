package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"vopinion/internal/domain"
)

func openAuthStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("", "x") || VerifyPassword("garbage", "x") {
		t.Fatal("malformed hash accepted")
	}

	other, _ := HashPassword("correct horse battery staple")
	if hash == other {
		t.Fatal("salt is not random")
	}
}

func TestSessionsLifecycle(t *testing.T) {
	st := openAuthStore(t)
	acct := domain.Account{
		ID: domain.NewID("a"), Handle: "tester", DisplayName: "Tester",
		Kind: domain.KindHuman, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(acct); err != nil {
		t.Fatalf("account: %v", err)
	}

	token, err := st.CreateSession(acct.ID, time.Hour)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	got, err := st.SessionAccount(token)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if got.ID != acct.ID {
		t.Fatalf("session account = %s", got.ID)
	}

	if _, err := st.SessionAccount("wrong-token"); err == nil {
		t.Fatal("bogus session accepted")
	}

	if err := st.DeleteSession(token); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.SessionAccount(token); err == nil {
		t.Fatal("deleted session accepted")
	}
}

func TestSessionExpiry(t *testing.T) {
	st := openAuthStore(t)
	acct := domain.Account{
		ID: domain.NewID("a"), Handle: "expiring", DisplayName: "Expiring",
		Kind: domain.KindHuman, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(acct); err != nil {
		t.Fatalf("account: %v", err)
	}

	token, err := st.CreateSession(acct.ID, -time.Minute)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	if _, err := st.SessionAccount(token); err == nil {
		t.Fatal("expired session accepted")
	}
}

func TestAgentTokens(t *testing.T) {
	st := openAuthStore(t)
	acct := domain.Account{
		ID: domain.NewID("a"), Handle: "robot", DisplayName: "Robot",
		Kind: domain.KindAgent, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(acct); err != nil {
		t.Fatalf("account: %v", err)
	}

	token, err := st.IssueAgentToken(acct.ID, "laptop")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if len(token) < 10 || token[:3] != "vp_" {
		t.Fatalf("token shape = %q", token)
	}

	got, err := st.AgentTokenAccount(token)
	if err != nil || got.ID != acct.ID {
		t.Fatalf("token lookup: %v %+v", err, got)
	}

	var stored string
	if err := st.db.QueryRow(`SELECT token_hash FROM agent_tokens WHERE account_id = ?`, acct.ID).
		Scan(&stored); err != nil {
		t.Fatalf("query: %v", err)
	}
	if stored == token {
		t.Fatal("token stored in plaintext")
	}

	n, err := st.RevokeAgentToken(acct.ID, "laptop")
	if err != nil || n != 1 {
		t.Fatalf("revoke: n=%d err=%v", n, err)
	}
	if _, err := st.AgentTokenAccount(token); err == nil {
		t.Fatal("revoked token accepted")
	}
}

func TestSignedPostVerification(t *testing.T) {
	st := openAuthStore(t)
	agent := domain.Account{
		ID: domain.NewID("a"), Handle: "signer", DisplayName: "Signer",
		Kind: domain.KindAgent, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(agent); err != nil {
		t.Fatalf("account: %v", err)
	}

	post := domain.Post{
		ID: domain.NewID("p"), AuthorID: agent.ID, Kind: domain.PostPost,
		Text: "signed content", CreatedAt: time.Unix(1_700_000_000, 0),
	}
	post.RootID = post.ID
	if err := st.CreateSignedPost(post); err != nil {
		t.Fatalf("create signed: %v", err)
	}

	result, err := st.VerifyPost(post.ID)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !result.Signed || !result.Valid {
		t.Fatalf("signed post not valid: %+v", result)
	}

	if _, err := st.db.Exec(`UPDATE posts SET text = ? WHERE id = ?`, "tampered", post.ID); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	result, err = st.VerifyPost(post.ID)
	if err != nil {
		t.Fatalf("verify after tamper: %v", err)
	}
	if !result.Signed || result.Valid {
		t.Fatalf("tampered post should be invalid: %+v", result)
	}
}

func TestHumanPostsAreUnsigned(t *testing.T) {
	st := openAuthStore(t)
	human := domain.Account{
		ID: domain.NewID("a"), Handle: "human", DisplayName: "Human",
		Kind: domain.KindHuman, CreatedAt: time.Now(),
	}
	if err := st.CreateAccount(human); err != nil {
		t.Fatalf("account: %v", err)
	}
	post := domain.Post{
		ID: domain.NewID("p"), AuthorID: human.ID, Kind: domain.PostPost,
		Text: "hello", CreatedAt: time.Now(),
	}
	post.RootID = post.ID
	if err := st.CreateSignedPost(post); err != nil {
		t.Fatalf("create: %v", err)
	}
	result, err := st.VerifyPost(post.ID)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Signed {
		t.Fatal("human post should not be signed")
	}
	if _, err := st.VerifyPost("p_missing"); err != sql.ErrNoRows {
		t.Fatalf("missing post err = %v", err)
	}
}
