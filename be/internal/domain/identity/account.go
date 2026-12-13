package identity

import (
	"strings"
	"time"
	"unicode/utf8"
)

// MaxNameLength is the most characters a name may have, counted as the Person typed it.
const MaxNameLength = 100

// Account is one person's identity on the platform. Its Subject is the ID Clients see.
// SignsInWithGoogle is read with the Account: it tells whether a Google Identity is linked to it.
// GoogleName is the name Google sent at the Google Identity's last sign-in, or "" when none is recorded.
type Account struct {
	ID                int64
	Subject           Subject
	Name              string
	Email             string
	EmailConfirmedAt  *time.Time
	PasswordHash      string
	PictureURL        string
	SignsInWithGoogle bool
	GoogleName        string
	// DeletedAt is set by Delete, and is nil for a live Account.
	DeletedAt *time.Time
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
// so it is confirmed from the start, and the Account has no password. The name Google sent is
// recorded too, so that a later Google sign-in can tell whether the Person has changed it.
func NewGoogleAccount(subject Subject, name, email, pictureURL string, at time.Time) *Account {
	return &Account{
		Subject:          subject,
		Name:             name,
		Email:            NormalizeEmail(email),
		EmailConfirmedAt: &at,
		PictureURL:       pictureURL,
		GoogleName:       name,
	}
}

// RefreshProfile takes the name, email and picture that Google sent with the latest login. The
// name follows Google only while the Person has not changed it: an Account whose name is still the
// one Google sent, or whose Google Identity recorded no name, takes Google's new name. The name Google
// sent is recorded in every case.
func (a *Account) RefreshProfile(googleName, email, pictureURL string) {
	if a.GoogleName == "" || a.Name == a.GoogleName {
		a.Name = googleName
	}

	a.GoogleName = googleName
	a.Email = NormalizeEmail(email)
	a.PictureURL = pictureURL
}

// ChangeName sets the name the Person typed, trimmed. The length limit counts the name as typed,
// before trimming. A name that is blank once trimmed, or too long, is refused with ErrInvalidName and
// the Account keeps its name.
func (a *Account) ChangeName(typed string) error {
	trimmed := strings.TrimSpace(typed)

	if trimmed == "" || utf8.RuneCountInString(typed) > MaxNameLength {
		return ErrInvalidName
	}

	a.Name = trimmed

	return nil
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

// Delete ends the Account at the given time. Its row stays, so its Subject is never given to another
// Account, but everything that names the Person is blanked: the name, the email, the password and the
// picture.
func (a *Account) Delete(at time.Time) {
	a.DeletedAt = &at
	a.Name = ""
	a.Email = ""
	a.PasswordHash = ""
	a.PictureURL = ""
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
