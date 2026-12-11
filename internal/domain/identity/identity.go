// Package identity holds Accounts, their Identities and password sign-in.
package identity

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAccountNotFound         = errors.New("account not found")
	ErrBadCredentials          = errors.New("email and password don't match")
	ErrLocked                  = errors.New("password sign-in is locked for this email")
	ErrEmailNotConfirmed       = errors.New("email not confirmed")
	ErrEmailNotVerified        = errors.New("google email not verified")
	ErrEmailHasPasswordAccount = errors.New("email belongs to an account that signs in with a password")
)

// Lockout policy (ADR 16).
const (
	MaxSignInFailures = 5
	LockoutWindow     = 15 * time.Minute
)

// ProviderGoogle names Google in identities.provider.
const ProviderGoogle = "google"

// Account is one person's identity on the platform.
type Account struct {
	ID             int64
	Subject        string
	Name           string
	Email          string
	EmailConfirmed bool
	PasswordHash   string
	PictureURL     string
}

// AccountReader finds live Accounts. Each method returns ErrAccountNotFound when there is none.
type AccountReader interface {
	FindByID(ctx context.Context, id int64) (*Account, error)
	FindByPasswordEmail(ctx context.Context, email string) (*Account, error)
	FindByIdentity(ctx context.Context, provider, providerSubject string) (*Account, error)
}

// SignInFailureStore records and lists Sign-in Failures for an email.
type SignInFailureStore interface {
	Record(ctx context.Context, email string, at time.Time) error
	ListSince(ctx context.Context, email string, since time.Time) ([]time.Time, error)
}

// PasswordHasher hashes and checks passwords.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}

// UnitOfWork runs changes to several rows in one transaction.
type UnitOfWork interface {
	Begin(ctx context.Context) (Tx, error)
}

// Tx is one transaction: its repositories, then Commit or Rollback.
type Tx interface {
	Accounts() AccountReader
	CreateGoogleAccount(ctx context.Context, account *Account, providerSubject string) error
	UpdateProfile(ctx context.Context, account *Account) error
	Commit() error
	Rollback() error
}
