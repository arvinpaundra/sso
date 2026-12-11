package identity

import (
	"strings"
	"time"
)

// Account is one person's identity on the platform. Its Subject is the ID Clients see.
type Account struct {
	ID               int64
	Subject          Subject
	Name             string
	Email            string
	EmailConfirmedAt *time.Time
	PasswordHash     string
	PictureURL       string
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

// NormalizeEmail trims and lower-cases an email, so that one address always reaches one row.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
