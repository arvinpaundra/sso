package test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
)

// TestRecordConnectionLinksAgain: a Client sign-in after an unlink links the Account again.
func TestRecordConnectionLinksAgain(t *testing.T) {
	f := newFixture(t)
	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	later := first.Add(48 * time.Hour)

	var accountID int64
	err := f.db.
		Raw(`INSERT INTO accounts (subject, name, email) VALUES ('acc_aaaaaaaaaaaaaaaaaaaaaaaaaa', 'Ada', 'ada@example.com') RETURNING id`).
		Scan(&accountID).
		Error
	if err != nil {
		t.Fatal(err)
	}

	err = f.db.Exec(
		`INSERT INTO connections (account_id, client_id, first_used_at, last_used_at, revoked_at) VALUES (?, ?, ?, ?, ?)`,
		accountID,
		f.vocaID,
		first,
		first,
		first.Add(time.Hour),
	).Error
	if err != nil {
		t.Fatal(err)
	}

	record := appclient.NewRecordConnection(f.repo, &clock{now: later})

	err = record.Execute(context.Background(), appclient.RecordConnectionInput{
		AccountID: accountID,
		ClientID:  f.vocaID,
	})
	if err != nil {
		t.Fatalf("RecordConnection error = %v", err)
	}

	var (
		firstUsedAt time.Time
		lastUsedAt  time.Time
		revokedAt   sql.NullTime
	)
	err = f.db.
		Raw(`SELECT first_used_at, last_used_at, revoked_at FROM connections WHERE account_id = ? AND client_id = ?`, accountID, f.vocaID).
		Row().
		Scan(&firstUsedAt, &lastUsedAt, &revokedAt)
	if err != nil {
		t.Fatal(err)
	}

	if revokedAt.Valid {
		t.Errorf("revoked_at = %v, want NULL after signing in again (not implemented: FR8-T1)", revokedAt.Time)
	}
	if !firstUsedAt.Equal(first) {
		t.Errorf("first_used_at = %v, want it kept at %v", firstUsedAt, first)
	}
	if !lastUsedAt.Equal(later) {
		t.Errorf("last_used_at = %v, want %v", lastUsedAt, later)
	}
}
