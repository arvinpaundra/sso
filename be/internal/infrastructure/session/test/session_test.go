package test

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	"github.com/arvinpaundra/sso/internal/domain/session"
	infrasession "github.com/arvinpaundra/sso/internal/infrastructure/session"
	"gorm.io/gorm"
)

type clock struct {
	now time.Time
}

func (c *clock) Now() time.Time {
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

type fixture struct {
	db        *gorm.DB
	clock     *clock
	accountID int64
	start     *appsession.StartSession
	resolve   *appsession.ResolveSession
	signIn    *appsession.RecordClientSignIn
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := databasetest.New(t)
	c := &clock{now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}

	var accountID int64
	err := db.
		Raw(`INSERT INTO accounts (subject, name, email, email_confirmed_at)
		     VALUES ('acc_aaaaaaaaaaaaaaaaaaaaaaaaaa', 'Ada Lovelace', 'ada@example.com', now())
		     RETURNING id`).
		Scan(&accountID).
		Error
	if err != nil {
		t.Fatal(err)
	}

	repo := infrasession.NewRepository(db)

	return fixture{
		db:        db,
		clock:     c,
		accountID: accountID,
		start:     appsession.NewStartSession(repo, c),
		resolve:   appsession.NewResolveSession(repo, c),
		signIn:    appsession.NewRecordClientSignIn(repo, repo, c),
	}
}

func (f fixture) mustStart(t *testing.T) appsession.StartedSession {
	t.Helper()

	started, err := f.start.Execute(context.Background(), f.accountID)
	if err != nil {
		t.Fatalf("StartSession error = %v", err)
	}

	return started
}

func (f fixture) live(t *testing.T, token string) bool {
	t.Helper()

	_, err := f.resolve.Execute(context.Background(), token)
	if errors.Is(err, session.ErrSessionNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("ResolveSession error = %v", err)
	}

	return true
}

func TestStartStoresOnlyTheHash(t *testing.T) {
	f := newFixture(t)

	started := f.mustStart(t)

	if len(started.Token) < 43 {
		t.Fatalf("token %q is shorter than 32 random bytes in base64url", started.Token)
	}

	var stored struct {
		IDHash    []byte
		AccountID int64
	}
	err := f.db.
		Raw(`SELECT id_hash, account_id FROM sessions WHERE id = ?`, started.ID).
		Scan(&stored).
		Error
	if err != nil {
		t.Fatal(err)
	}

	want := sha256.Sum256([]byte(started.Token))
	if string(stored.IDHash) != string(want[:]) {
		t.Errorf("id_hash is not the SHA-256 of the token")
	}
	if stored.AccountID != f.accountID {
		t.Errorf("account_id = %d, want %d", stored.AccountID, f.accountID)
	}

	second := f.mustStart(t)
	if second.Token == started.Token {
		t.Errorf("two sessions got the same token")
	}
}

func TestResolve(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	got, err := f.resolve.Execute(context.Background(), started.Token)
	if err != nil {
		t.Fatalf("ResolveSession error = %v", err)
	}

	if got.ID != started.ID || got.AccountID != f.accountID {
		t.Errorf("ResolveSession = %+v, want ID %d and account %d", got, started.ID, f.accountID)
	}
	if !got.StartedAt.Equal(f.clock.now) {
		t.Errorf("StartedAt = %v, want %v", got.StartedAt, f.clock.now)
	}

	if f.live(t, "not-a-token") {
		t.Errorf("an unknown token resolved")
	}
	if f.live(t, "") {
		t.Errorf("an empty token resolved")
	}
}

func TestIdleLimit(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	f.clock.Advance(7*24*time.Hour - time.Second)
	if !f.live(t, started.Token) {
		t.Fatalf("session ended before 7 days")
	}

	f.clock.Advance(time.Second)
	if f.live(t, started.Token) {
		t.Fatalf("session still live 7 days after sign-in with no Client sign-in")
	}
}

func TestResolveDoesNotExtend(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	f.clock.Advance(6 * 24 * time.Hour)
	if !f.live(t, started.Token) {
		t.Fatalf("session ended after 6 days")
	}

	f.clock.Advance(24 * time.Hour)
	if f.live(t, started.Token) {
		t.Fatalf("visiting auth.<domain> extended the session; only a Client sign-in may")
	}
}

func TestClientSignInExtends(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	f.clock.Advance(6 * 24 * time.Hour)
	if err := f.signIn.Execute(context.Background(), started.ID); err != nil {
		t.Fatalf("RecordClientSignIn error = %v", err)
	}

	f.clock.Advance(7*24*time.Hour - time.Second)
	if !f.live(t, started.Token) {
		t.Fatalf("session ended within 7 days of the last Client sign-in")
	}

	f.clock.Advance(time.Second)
	if f.live(t, started.Token) {
		t.Fatalf("session still live 7 days after the last Client sign-in")
	}
}

func TestAbsoluteLimit(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	for range 4 {
		f.clock.Advance(6 * 24 * time.Hour)
		if err := f.signIn.Execute(context.Background(), started.ID); err != nil {
			t.Fatalf("RecordClientSignIn error = %v", err)
		}
	}

	f.clock.Advance(6*24*time.Hour - time.Second)
	if !f.live(t, started.Token) {
		t.Fatalf("session ended before 30 days")
	}

	f.clock.Advance(time.Second)
	if f.live(t, started.Token) {
		t.Fatalf("session still live 30 days after sign-in")
	}
}

func TestClientSignInOnEndedSession(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	f.clock.Advance(7 * 24 * time.Hour)

	err := f.signIn.Execute(context.Background(), started.ID)
	if !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("RecordClientSignIn on an ended session error = %v, want ErrSessionNotFound", err)
	}

	if f.live(t, started.Token) {
		t.Fatalf("a Client sign-in revived an ended session")
	}
}

func TestRevokeAccountSessionsLeavesEndedSessionsAsTheyWere(t *testing.T) {
	f := newFixture(t)
	ended := f.mustStart(t)
	live := f.mustStart(t)

	var clientID int64
	err := f.db.
		Raw(`INSERT INTO clients (client_id, name, secret_hash, redirect_uris, backchannel_logout_uri)
		     VALUES ('cli_backchannel', 'Backchannel', 'hash', '{}', 'https://app.example.com/logout')
		     RETURNING id`).
		Scan(&clientID).
		Error
	if err != nil {
		t.Fatal(err)
	}

	endedAt := f.clock.now.Add(-time.Hour)
	if err := f.db.Exec(`UPDATE sessions SET revoked_at = ? WHERE id = ?`, endedAt, ended.ID).Error; err != nil {
		t.Fatal(err)
	}

	for _, id := range []int64{ended.ID, live.ID} {
		err := f.db.
			Exec(`INSERT INTO session_clients (session_id, client_id, first_signed_in_at) VALUES (?, ?, ?)`,
				id, clientID, f.clock.now).
			Error
		if err != nil {
			t.Fatal(err)
		}
	}

	f.clock.Advance(time.Minute)

	err = f.db.Transaction(func(tx *gorm.DB) error {
		return infrasession.RevokeAccountSessions(tx, f.accountID, f.clock.now)
	})
	if err != nil {
		t.Fatalf("RevokeAccountSessions error = %v", err)
	}

	var endedRevokedAt time.Time
	err = f.db.
		Raw(`SELECT revoked_at FROM sessions WHERE id = ?`, ended.ID).
		Scan(&endedRevokedAt).
		Error
	if err != nil {
		t.Fatal(err)
	}
	if !endedRevokedAt.Equal(endedAt) {
		t.Errorf("an ended session's revoked_at = %v, want it left at %v", endedRevokedAt, endedAt)
	}

	owed := func(id int64) int64 {
		t.Helper()

		var sid string
		if err := f.db.Raw(`SELECT sid FROM sessions WHERE id = ?`, id).Scan(&sid).Error; err != nil {
			t.Fatal(err)
		}

		var count int64
		err := f.db.
			Raw(`SELECT count(*) FROM logout_deliveries WHERE sid = ?`, sid).
			Scan(&count).
			Error
		if err != nil {
			t.Fatal(err)
		}

		return count
	}

	if got := owed(ended.ID); got != 0 {
		t.Errorf("logout notices owed for an already ended session = %d, want 0", got)
	}
	if got := owed(live.ID); got != 1 {
		t.Errorf("logout notices owed for the live session = %d, want 1", got)
	}
}

func TestRevokedSession(t *testing.T) {
	f := newFixture(t)
	started := f.mustStart(t)

	if err := f.db.Exec(`UPDATE sessions SET revoked_at = ? WHERE id = ?`, f.clock.now, started.ID).Error; err != nil {
		t.Fatal(err)
	}

	if f.live(t, started.Token) {
		t.Fatalf("a revoked session resolved")
	}

	err := f.signIn.Execute(context.Background(), started.ID)
	if !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("RecordClientSignIn on a revoked session error = %v, want ErrSessionNotFound", err)
	}
}
