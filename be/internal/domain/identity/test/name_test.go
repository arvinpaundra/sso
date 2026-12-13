package test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

func TestChangeName(t *testing.T) {
	long := strings.Repeat("é", identity.MaxNameLength)

	tests := []struct {
		name    string
		typed   string
		want    string
		wantErr error
	}{
		{name: "a new name", typed: "Ada King", want: "Ada King"},
		{name: "spaces around it are removed", typed: "  Ada King  ", want: "Ada King"},
		{name: "100 characters", typed: long, want: long},
		{name: "blank", typed: "", wantErr: identity.ErrInvalidName},
		{name: "only spaces", typed: "   ", wantErr: identity.ErrInvalidName},
		{name: "101 characters", typed: strings.Repeat("a", 101), wantErr: identity.ErrInvalidName},
		// The limit counts the name as typed, so spaces around a 100-character name are too many.
		{name: "100 characters with a space around them", typed: " " + long, wantErr: identity.ErrInvalidName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := identity.NewPasswordAccount("acc_testsubject", "Ada Lovelace", "ada@example.com", "hash")

			err := account.ChangeName(tt.typed)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ChangeName() error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr != nil {
				if account.Name != "Ada Lovelace" {
					t.Errorf("Name = %q, want the name kept", account.Name)
				}

				return
			}

			if account.Name != tt.want {
				t.Errorf("Name = %q, want %q", account.Name, tt.want)
			}
		})
	}
}

func TestRefreshProfileFollowsGoogleOnlyWhileTheNameIsUnchanged(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		account    identity.Account
		googleName string
		wantName   string
		wantGoogle string
	}{
		{
			name:       "the name is the one Google sent",
			account:    identity.Account{Name: "Ada L.", GoogleName: "Ada L."},
			googleName: "Countess Ada",
			wantName:   "Countess Ada",
			wantGoogle: "Countess Ada",
		},
		{
			name:       "the Person changed the name",
			account:    identity.Account{Name: "Ada King", GoogleName: "Ada L."},
			googleName: "Countess Ada",
			wantName:   "Ada King",
			wantGoogle: "Countess Ada",
		},
		{
			name:       "no name is recorded",
			account:    identity.Account{Name: "Grace Hopper", GoogleName: ""},
			googleName: "Admiral Hopper",
			wantName:   "Admiral Hopper",
			wantGoogle: "Admiral Hopper",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := tt.account
			account.EmailConfirmedAt = &at

			account.RefreshProfile(tt.googleName, " Ada@Example.COM ", "https://example.com/ada.png")

			if account.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", account.Name, tt.wantName)
			}

			if account.GoogleName != tt.wantGoogle {
				t.Errorf("GoogleName = %q, want %q", account.GoogleName, tt.wantGoogle)
			}

			if account.Email != "ada@example.com" || account.PictureURL != "https://example.com/ada.png" {
				t.Errorf("email and picture = %q and %q, want the ones Google sent", account.Email, account.PictureURL)
			}
		})
	}
}
