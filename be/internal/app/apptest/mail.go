package apptest

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// Mailbox is a fake Mailer that keeps every email it is given. Set Fail to make sending fail.
type Mailbox struct {
	mu             sync.Mutex
	confirmations  []identity.ConfirmationEmail
	accountExists  []identity.AccountExistsEmail
	passwordResets []identity.PasswordResetEmail
	googleAccounts []identity.GoogleAccountEmail

	Fail error
	// Hold makes password reset emails wait until it is closed, as a slow provider would. Nil means no wait.
	Hold chan struct{}
}

func (m *Mailbox) SendConfirmation(_ context.Context, email identity.ConfirmationEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.Fail != nil {
		return m.Fail
	}

	m.confirmations = append(m.confirmations, email)

	return nil
}

func (m *Mailbox) SendAccountExists(_ context.Context, email identity.AccountExistsEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.Fail != nil {
		return m.Fail
	}

	m.accountExists = append(m.accountExists, email)

	return nil
}

func (m *Mailbox) SendPasswordReset(_ context.Context, email identity.PasswordResetEmail) error {
	m.wait()

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.Fail != nil {
		return m.Fail
	}

	m.passwordResets = append(m.passwordResets, email)

	return nil
}

func (m *Mailbox) SendGoogleAccount(_ context.Context, email identity.GoogleAccountEmail) error {
	m.wait()

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.Fail != nil {
		return m.Fail
	}

	m.googleAccounts = append(m.googleAccounts, email)

	return nil
}

func (m *Mailbox) wait() {
	if m.Hold != nil {
		<-m.Hold
	}
}

// PasswordResets returns the Reset Link emails sent so far, oldest first. They are sent in the
// background: call Server.Settle first.
func (m *Mailbox) PasswordResets() []identity.PasswordResetEmail {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]identity.PasswordResetEmail(nil), m.passwordResets...)
}

// GoogleAccounts returns the "Your account signs in with Google" emails sent so far, oldest first.
// They are sent in the background: call Server.Settle first.
func (m *Mailbox) GoogleAccounts() []identity.GoogleAccountEmail {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]identity.GoogleAccountEmail(nil), m.googleAccounts...)
}

// Confirmations returns the confirmation emails sent so far, oldest first.
func (m *Mailbox) Confirmations() []identity.ConfirmationEmail {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]identity.ConfirmationEmail(nil), m.confirmations...)
}

// AccountExists returns the "You already have an account" emails sent so far, oldest first.
func (m *Mailbox) AccountExists() []identity.AccountExistsEmail {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]identity.AccountExistsEmail(nil), m.accountExists...)
}

// LastToken returns the token of the newest Confirmation Link, checking that the link is
// <issuer>/confirm-email#<token>.
func (s *Server) LastToken(t *testing.T) string {
	t.Helper()

	sent := s.Mail.Confirmations()
	if len(sent) == 0 {
		t.Fatal("no confirmation email was sent")
	}

	link, err := url.Parse(sent[len(sent)-1].Link)
	if err != nil {
		t.Fatalf("confirmation link %q: %v", sent[len(sent)-1].Link, err)
	}

	if !strings.HasPrefix(link.String(), s.URL+"/confirm-email#") || link.RawQuery != "" {
		t.Fatalf("confirmation link = %s, want %s/confirm-email#<token>", link, s.URL)
	}
	if link.Fragment == "" {
		t.Fatalf("confirmation link %s has no token", link)
	}

	return link.Fragment
}

// LastResetToken returns the token of the newest Reset Link, checking that the link is
// <issuer>/new-password with the token in its fragment.
func (s *Server) LastResetToken(t *testing.T) string {
	t.Helper()

	sent := s.Mail.PasswordResets()
	if len(sent) == 0 {
		t.Fatalf("no password reset email was sent; server errors: %v", s.Errors())
	}

	link, err := url.Parse(sent[len(sent)-1].Link)
	if err != nil {
		t.Fatalf("reset link %q: %v", sent[len(sent)-1].Link, err)
	}

	if link.Scheme+"://"+link.Host != s.URL || link.Path != "/new-password" {
		t.Fatalf("reset link = %s, want %s/new-password#<token>", link, s.URL)
	}
	if link.Fragment == "" {
		t.Fatalf("reset link %s has no token", link)
	}

	return link.Fragment
}
