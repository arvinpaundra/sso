package test

import (
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

func TestSignInState(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	subject := identity.Subject("acc_testsubject")

	tests := []struct {
		name    string
		account *identity.Account
		want    identity.SignInState
	}{
		{
			name:    "google account",
			account: identity.NewGoogleAccount(subject, "Ada", "ada@example.com", "", at),
			want:    identity.SignInStateGoogle,
		},
		{
			name:    "google account is reported as google even when its email is unconfirmed",
			account: &identity.Account{PasswordHash: "", EmailConfirmedAt: nil},
			want:    identity.SignInStateGoogle,
		},
		{
			name:    "unconfirmed password account",
			account: identity.NewPasswordAccount(subject, "Ada", "ada@example.com", "hash"),
			want:    identity.SignInStateUnconfirmed,
		},
		{
			name: "confirmed password account",
			account: &identity.Account{
				PasswordHash:     "hash",
				EmailConfirmedAt: &at,
			},
			want: identity.SignInStatePassword,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.account.SignInState(); got != tt.want {
				t.Errorf("SignInState() = %q, want %q", got, tt.want)
			}
		})
	}
}
