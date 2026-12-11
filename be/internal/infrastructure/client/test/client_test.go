package test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	"github.com/arvinpaundra/sso/internal/domain/client"
	infraclient "github.com/arvinpaundra/sso/internal/infrastructure/client"
	"gorm.io/gorm"
)

const (
	voca         = "voca"
	vocaSecret   = "voca-secret-0123456789abcdefghijklmnop"
	vocaCallback = "https://voca.example.com/auth/callback"
	vocaLogo     = "https://voca.example.com/logo.svg"
)

func secretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

type fixture struct {
	db     *gorm.DB
	repo   *infraclient.Repository
	vocaID int64
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := databasetest.New(t)

	var vocaID int64
	err := db.
		Raw(`INSERT INTO clients (client_id, name, logo_url, secret_hash, redirect_uris)
		     VALUES (?, 'Voca', ?, ?, ?)
		     RETURNING id`,
			voca,
			vocaLogo,
			secretHash(vocaSecret),
			"{"+vocaCallback+",https://voca.example.com/other}",
		).
		Scan(&vocaID).
		Error
	if err != nil {
		t.Fatal(err)
	}

	err = db.
		Exec(`INSERT INTO clients (client_id, name, secret_hash, redirect_uris, deleted_at)
		      VALUES ('gone', 'Gone', ?, '{https://gone.example.com/cb}', now())`,
			secretHash("gone-secret"),
		).
		Error
	if err != nil {
		t.Fatal(err)
	}

	return fixture{
		db:     db,
		repo:   infraclient.NewRepository(db),
		vocaID: vocaID,
	}
}

func TestResolveClient(t *testing.T) {
	f := newFixture(t)
	resolve := appclient.NewResolveClient(f.repo)

	got, err := resolve.Execute(context.Background(), appclient.ResolveClientInput{
		ClientID:    voca,
		RedirectURI: vocaCallback,
	})
	if err != nil {
		t.Fatalf("ResolveClient error = %v", err)
	}

	if got.ID != f.vocaID || got.ClientID != voca || got.Name != "Voca" || got.LogoURL != vocaLogo {
		t.Errorf("ResolveClient = %+v", got)
	}
	if !slices.Contains(got.RedirectURIs, vocaCallback) {
		t.Errorf("RedirectURIs = %v, want it to contain %s", got.RedirectURIs, vocaCallback)
	}
}

func TestResolveClientRefuses(t *testing.T) {
	f := newFixture(t)
	resolve := appclient.NewResolveClient(f.repo)

	tests := []struct {
		name        string
		clientID    string
		redirectURI string
		want        error
	}{
		{"unknown client", "nobody", vocaCallback, client.ErrClientNotFound},
		{"deleted client", "gone", "https://gone.example.com/cb", client.ErrClientNotFound},
		{"unregistered redirect", voca, "https://evil.example.com/auth/callback", client.ErrRedirectNotRegistered},
		{"trailing slash", voca, vocaCallback + "/", client.ErrRedirectNotRegistered},
		{"extra query", voca, vocaCallback + "?next=/", client.ErrRedirectNotRegistered},
		{"other case", voca, "https://VOCA.example.com/auth/callback", client.ErrRedirectNotRegistered},
		{"http instead of https", voca, "http://voca.example.com/auth/callback", client.ErrRedirectNotRegistered},
		{"empty redirect", voca, "", client.ErrRedirectNotRegistered},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolve.Execute(context.Background(), appclient.ResolveClientInput{
				ClientID:    tt.clientID,
				RedirectURI: tt.redirectURI,
			})

			if !errors.Is(err, tt.want) {
				t.Fatalf("ResolveClient error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestGetClient(t *testing.T) {
	f := newFixture(t)
	get := appclient.NewGetClient(f.repo)

	got, err := get.Execute(context.Background(), f.vocaID)
	if err != nil {
		t.Fatalf("GetClient error = %v", err)
	}

	if got.Name != "Voca" || got.LogoURL != vocaLogo {
		t.Errorf("GetClient = %+v, want Voca's brand", got)
	}

	_, err = get.Execute(context.Background(), f.vocaID+1000)
	if !errors.Is(err, client.ErrClientNotFound) {
		t.Errorf("GetClient of an unknown id error = %v, want ErrClientNotFound", err)
	}
}

func TestAuthenticateClient(t *testing.T) {
	f := newFixture(t)
	authenticate := appclient.NewAuthenticateClient(f.repo)

	got, err := authenticate.Execute(context.Background(), appclient.AuthenticateClientInput{
		ClientID: voca,
		Secret:   vocaSecret,
	})
	if err != nil {
		t.Fatalf("AuthenticateClient error = %v", err)
	}
	if got.ID != f.vocaID {
		t.Errorf("AuthenticateClient ID = %d, want %d", got.ID, f.vocaID)
	}

	tests := []struct {
		name     string
		clientID string
		secret   string
		want     error
	}{
		{"wrong secret", voca, "wrong", client.ErrBadClientSecret},
		{"empty secret", voca, "", client.ErrBadClientSecret},
		{"the hash itself", voca, secretHash(vocaSecret), client.ErrBadClientSecret},
		{"unknown client", "nobody", vocaSecret, client.ErrClientNotFound},
		{"deleted client", "gone", "gone-secret", client.ErrClientNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := authenticate.Execute(context.Background(), appclient.AuthenticateClientInput{
				ClientID: tt.clientID,
				Secret:   tt.secret,
			})

			if !errors.Is(err, tt.want) {
				t.Fatalf("AuthenticateClient error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRecordConnection(t *testing.T) {
	f := newFixture(t)

	var accountID int64
	err := f.db.
		Raw(`INSERT INTO accounts (subject, name, email) VALUES ('acc_aaaaaaaaaaaaaaaaaaaaaaaaaa', 'Ada', 'ada@example.com') RETURNING id`).
		Scan(&accountID).
		Error
	if err != nil {
		t.Fatal(err)
	}

	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	later := first.Add(48 * time.Hour)
	clock := &clock{now: first}
	record := appclient.NewRecordConnection(f.repo, clock)
	input := appclient.RecordConnectionInput{AccountID: accountID, ClientID: f.vocaID}

	if err := record.Execute(context.Background(), input); err != nil {
		t.Fatalf("RecordConnection error = %v", err)
	}

	clock.now = later
	if err := record.Execute(context.Background(), input); err != nil {
		t.Fatalf("second RecordConnection error = %v", err)
	}

	var rows []struct {
		FirstUsedAt time.Time
		LastUsedAt  time.Time
	}
	err = f.db.
		Raw(`SELECT first_used_at, last_used_at FROM connections WHERE account_id = ? AND client_id = ?`, accountID, f.vocaID).
		Scan(&rows).
		Error
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 1 {
		t.Fatalf("connections = %d rows, want 1", len(rows))
	}
	if !rows[0].FirstUsedAt.Equal(first) {
		t.Errorf("first_used_at = %v, want %v", rows[0].FirstUsedAt, first)
	}
	if !rows[0].LastUsedAt.Equal(later) {
		t.Errorf("last_used_at = %v, want %v", rows[0].LastUsedAt, later)
	}
}

type clock struct {
	now time.Time
}

func (c *clock) Now() time.Time {
	return c.now
}
