package identity

import (
	"strings"
	"time"
)

// Account is one person's identity on the platform. Its Subject is the ID Clients see.
// SignsInWithGoogle is read with the Account: it tells whether a Google Identity is linked to it.
type Account struct {
	ID                int64
	Subject           Subject
	Name              string
	Email             string
	EmailConfirmedAt  *time.Time
	PasswordHash      string
	PictureURL        string
	SignsInWithGoogle bool
}

// NewPasswordAccount returns the Account of a sign-up. Its email is unconfirmed until the Person
// opens the Confirmation Link.
func NewPasswordAccount(subject Subject, name, email, passwordHash string) *Account {
	return &Account{
		Subject:      subject,
		Name:         name,
		Email:        NormalizeEmail(email),
		PasswordHash: passwordHash,
	}
}

// NewGoogleAccount returns the Account for a first Google login. Google verified the email,
// so it is confirmed from the start, and the Account has no password.
func NewGoogleAccount(subject Subject, name, email, pictureURL string, at time.Time) *Account {
	return &Account{
		Subject:          subject,
		Name:             name,
		Email:            NormalizeEmail(email),
		EmailConfirmedAt: &at,
		PictureURL:       pictureURL,
	}
}

// RefreshProfile takes the name, email and picture that Google sent with the latest login.
func (a *Account) RefreshProfile(name, email, pictureURL string) {
	a.Name = name
	a.Email = NormalizeEmail(email)
	a.PictureURL = pictureURL
}

// HasConfirmedEmail reports whether the email has been confirmed.
func (a *Account) HasConfirmedEmail() bool {
	return a.EmailConfirmedAt != nil
}

// ConfirmEmail confirms the email at the given time. A confirmed email keeps its first time.
func (a *Account) ConfirmEmail(at time.Time) {
	if a.EmailConfirmedAt == nil {
		a.EmailConfirmedAt = &at
	}
}

// HasPassword reports whether the Account signs in with a password.
func (a *Account) HasPassword() bool {
	return a.PasswordHash != ""
}

// ChangePassword sets the password hash and confirms the email, since the reset went to it. A
// confirmed email keeps its first time.
func (a *Account) ChangePassword(passwordHash string, at time.Time) {
	a.PasswordHash = passwordHash
	a.ConfirmEmail(at)
}

// SignInState tells the sign-in app how an email's Account signs in.
type SignInState string

const (
	// SignInStateGoogle is an Account with no password, which signs in with Google.
	SignInStateGoogle SignInState = "google"
	// SignInStateUnconfirmed is a password Account whose email is not confirmed yet.
	SignInStateUnconfirmed SignInState = "unconfirmed"
	// SignInStatePassword is a password Account whose email is confirmed.
	SignInStatePassword SignInState = "password"
)

// SignInState returns how the Account signs in. A password Account without a confirmed email is
// unconfirmed, because it has not yet proved it owns the email.
func (a *Account) SignInState() SignInState {
	if !a.HasPassword() {
		return SignInStateGoogle
	}

	if !a.HasConfirmedEmail() {
		return SignInStateUnconfirmed
	}

	return SignInStatePassword
}

// AccountExistsError is returned when a sign-up's email already has an Account. It carries that
// Account's email and sign-in state, so the sign-in app can say how the Person signs in.
type AccountExistsError struct {
	Email string
	State SignInState
}

func (e *AccountExistsError) Error() string {
	return "email already has an account"
}

// NormalizeEmail trims and lower-cases an email, so that one address always reaches one row.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
