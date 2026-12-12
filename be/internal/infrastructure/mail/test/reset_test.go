package test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

const newPasswordLink = "https://sso.example.com/new-password?auth_request_id=0f8e&client_id=voca#abc_DEF-123"

func TestPasswordResetEmailForAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendPasswordReset(context.Background(), identity.PasswordResetEmail{
		To:    "ada@example.com",
		Name:  "Ada Lovelace",
		Link:  newPasswordLink,
		Brand: voca,
	})
	if err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Voca")
	wantTo(t, got, "ada@example.com")

	if got.Subject != "Reset your password for Voca" {
		t.Errorf("subject = %q, want %q", got.Subject, "Reset your password for Voca")
	}

	wantLogo(t, got, vocaLogo)
	wantSays(t, got,
		"Hi Ada Lovelace, we got a request to reset the password for your account.",
		"Choose a new password",
		"This link works once, for 1 hour. If you didn't ask for this, ignore this email: your password stays the same.",
	)
	wantLink(t, got, newPasswordLink)
}

func TestPasswordResetEmailWithoutAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendPasswordReset(context.Background(), identity.PasswordResetEmail{
		To:   "ada@example.com",
		Name: "Ada Lovelace",
		Link: "https://sso.example.com/new-password#abc_DEF-123",
	})
	if err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Your account team")

	if got.Subject != "Reset your password" {
		t.Errorf("subject = %q, want %q", got.Subject, "Reset your password")
	}

	wantNoLogo(t, got)
	wantLink(t, got, "https://sso.example.com/new-password#abc_DEF-123")
}

func TestGoogleAccountEmail(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendGoogleAccount(context.Background(), identity.GoogleAccountEmail{
		To:         "ada@example.com",
		Name:       "Ada Lovelace",
		SignInLink: signInLink,
		Brand:      voca,
	})
	if err != nil {
		t.Fatalf("SendGoogleAccount() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Voca")
	wantTo(t, got, "ada@example.com")

	if got.Subject != "Your account signs in with Google" {
		t.Errorf("subject = %q, want %q", got.Subject, "Your account signs in with Google")
	}

	wantLogo(t, got, vocaLogo)
	wantSays(t, got,
		"Hi Ada Lovelace, someone asked to reset the password for your account, but it signs in with Google and has no password.",
		"Sign in",
		"If this wasn't you, ignore this email: nothing has changed.",
	)
	wantLink(t, got, signInLink)
}

func TestGoogleAccountEmailWithoutAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendGoogleAccount(context.Background(), identity.GoogleAccountEmail{
		To:         "ada@example.com",
		Name:       "Ada Lovelace",
		SignInLink: "https://sso.example.com/login",
	})
	if err != nil {
		t.Fatalf("SendGoogleAccount() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Your account team")
	wantNoLogo(t, got)
	wantLink(t, got, "https://sso.example.com/login")
}

func TestResetEmailsEscapeTheName(t *testing.T) {
	const name = `<script>alert("hi")</script>`

	tests := []struct {
		name string
		send func(identity.Mailer) error
	}{
		{
			name: "password reset",
			send: func(m identity.Mailer) error {
				return m.SendPasswordReset(context.Background(), identity.PasswordResetEmail{
					To:   "ada@example.com",
					Name: name,
					Link: newPasswordLink,
				})
			},
		},
		{
			name: "google account",
			send: func(m identity.Mailer) error {
				return m.SendGoogleAccount(context.Background(), identity.GoogleAccountEmail{
					To:         "ada@example.com",
					Name:       name,
					SignInLink: signInLink,
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, resend := newFakeResend(t, http.StatusOK)

			if err := tt.send(resend); err != nil {
				t.Fatalf("send error = %v", err)
			}

			got := fake.only(t)

			if strings.Contains(got.HTML, "<script>") {
				t.Errorf("HTML carries the name unescaped:\n%s", got.HTML)
			}
			if !strings.Contains(visible(got.HTML), "Hi "+name+",") {
				t.Errorf("HTML does not show the name as written:\n%s", visible(got.HTML))
			}
		})
	}
}

func TestPasswordResetFailureKeepsTheTokenOut(t *testing.T) {
	_, resend := newFakeResend(t, http.StatusUnprocessableEntity)

	err := resend.SendPasswordReset(context.Background(), identity.PasswordResetEmail{
		To:   "ada@example.com",
		Name: "Ada Lovelace",
		Link: newPasswordLink,
	})
	if err == nil || strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("SendPasswordReset() error = %v, want an error when Resend answers 422", err)
	}
	if strings.Contains(err.Error(), apiKey) || strings.Contains(err.Error(), "abc_DEF-123") {
		t.Errorf("error = %q, want neither the API key nor the token in it", err)
	}
}
