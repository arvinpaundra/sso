// Package identity holds Accounts, their Identities and password sign-in.
package identity

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAccountNotFound          = errors.New("account not found")
	ErrBadCredentials           = errors.New("email and password don't match")
	ErrLocked                   = errors.New("password sign-in is locked for this email")
	ErrEmailNotConfirmed        = errors.New("email not confirmed")
	ErrEmailNotVerified         = errors.New("google email not verified")
	ErrEmailHasPasswordAccount  = errors.New("email belongs to an account that signs in with a password")
	ErrConfirmationLinkNotFound = errors.New("confirmation link not found")
	ErrConfirmationLinkExpired  = errors.New("confirmation link expired, used or revoked")
)

// Lockout policy.
const (
	MaxSignInFailures = 5
	LockoutWindow     = 15 * time.Minute
)

// ProviderGoogle names Google in identities.provider.
const ProviderGoogle = "google"

// AccountReader finds live Accounts. Each method returns ErrAccountNotFound when there is none.
type AccountReader interface {
	FindByID(ctx context.Context, id int64) (*Account, error)
	FindByPasswordEmail(ctx context.Context, email string) (*Account, error)
	// FindByEmail returns the Account of an email whether it signs in with a password or with
	// Google, the password Account first when there are several.
	FindByEmail(ctx context.Context, email string) (*Account, error)
	FindByIdentity(ctx context.Context, provider, providerSubject string) (*Account, error)
}

// ConfirmationLinkReader finds Confirmation Links. Each method returns ErrConfirmationLinkNotFound
// when there is none.
type ConfirmationLinkReader interface {
	FindByTokenHash(ctx context.Context, tokenHash []byte) (*ConfirmationLink, error)
	// Newest returns the Account's newest link, used or not.
	Newest(ctx context.Context, accountID int64) (*ConfirmationLink, error)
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

// Tx is one transaction: its repositories, then Commit or Rollback. Reads that lead to a write
// lock their rows.
type Tx interface {
	Accounts() AccountReader
	Links() ConfirmationLinkReader
	CreateGoogleAccount(ctx context.Context, account *Account, providerSubject string) error
	CreatePasswordAccount(ctx context.Context, account *Account) error
	UpdateProfile(ctx context.Context, account *Account) error
	ConfirmAccount(ctx context.Context, account *Account) error
	CreateConfirmationLink(ctx context.Context, link *ConfirmationLink) error
	// RevokeConfirmationLinks revokes the Account's links that are neither used nor revoked yet.
	RevokeConfirmationLinks(ctx context.Context, accountID int64, at time.Time) error
	MarkConfirmationLinkUsed(ctx context.Context, link *ConfirmationLink) error
	Commit() error
	Rollback() error
}
