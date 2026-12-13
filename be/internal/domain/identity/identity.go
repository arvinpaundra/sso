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
	ErrInvalidName              = errors.New("name is blank or longer than 100 characters")
	ErrConfirmationLinkNotFound = errors.New("confirmation link not found")
	ErrConfirmationLinkExpired  = errors.New("confirmation link expired, used or revoked")
	ErrResetLinkNotFound        = errors.New("reset link not found")
	ErrResetLinkExpired         = errors.New("reset link expired, used or revoked")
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

// ConnectedAccountReader finds the live Accounts that have signed in to a Client and are still linked to it.
type ConnectedAccountReader interface {
	// ListConnected returns those among subjects, each once and in no set order. The others are left out.
	ListConnected(ctx context.Context, clientID int64, subjects []Subject) ([]*Account, error)
}

// ConfirmationLinkReader finds Confirmation Links. Each method returns ErrConfirmationLinkNotFound
// when there is none.
type ConfirmationLinkReader interface {
	FindByTokenHash(ctx context.Context, tokenHash []byte) (*ConfirmationLink, error)
	// Newest returns the Account's newest link, used or not.
	Newest(ctx context.Context, accountID int64) (*ConfirmationLink, error)
}

// ResetLinkReader finds Reset Links and notices. Each method returns ErrResetLinkNotFound when
// there is none.
type ResetLinkReader interface {
	// FindByTokenHash reads a link without locking it, for a check that changes nothing.
	FindByTokenHash(ctx context.Context, tokenHash []byte) (*ResetLink, error)
	// LockByTokenHash locks the link, since the caller goes on to use it.
	LockByTokenHash(ctx context.Context, tokenHash []byte) (*ResetLink, error)
	// Newest returns the Account's newest row, a link or a notice, used or not.
	Newest(ctx context.Context, accountID int64) (*ResetLink, error)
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
	Resets() ResetLinkReader
	CreateGoogleAccount(ctx context.Context, account *Account, providerSubject string) error
	CreatePasswordAccount(ctx context.Context, account *Account) error
	UpdateProfile(ctx context.Context, account *Account) error
	// ChangeName saves the Account's name and nothing else.
	ChangeName(ctx context.Context, account *Account) error
	ConfirmAccount(ctx context.Context, account *Account) error
	CreateConfirmationLink(ctx context.Context, link *ConfirmationLink) error
	// RevokeConfirmationLinks revokes the Account's links that are neither used nor revoked yet.
	RevokeConfirmationLinks(ctx context.Context, accountID int64, at time.Time) error
	MarkConfirmationLinkUsed(ctx context.Context, link *ConfirmationLink) error
	// LockAccountByEmail locks the live Account of an email, the password one first, and returns it.
	LockAccountByEmail(ctx context.Context, email string) (*Account, error)
	// LockAccountByID locks the live Account with the given ID and returns it.
	LockAccountByID(ctx context.Context, id int64) (*Account, error)
	CreateResetLink(ctx context.Context, link *ResetLink) error
	// RevokeResetLinks revokes the Account's reset links that are neither used nor revoked yet.
	RevokeResetLinks(ctx context.Context, accountID int64, at time.Time) error
	MarkResetLinkUsed(ctx context.Context, link *ResetLink) error
	// ChangePassword saves the Account's password hash and its email confirmation.
	ChangePassword(ctx context.Context, account *Account) error
	// ClearSignInFailures clears the email's Sign-in Failures that are not cleared yet, so the email
	// is no longer locked out.
	ClearSignInFailures(ctx context.Context, email string, at time.Time) error
	// EndSessions ends every SSO Session of the Account that is still live, and owes the Clients
	// their logout notices.
	EndSessions(ctx context.Context, accountID int64, at time.Time) error
	// OweAccountDeletedNotices owes each Client still linked to the Account its deletion notice, when
	// the Client takes those notices.
	OweAccountDeletedNotices(ctx context.Context, accountID int64, at time.Time) error
	// RevokeConnections ends every live Connection of the Account, so no Client stays linked to it.
	RevokeConnections(ctx context.Context, accountID int64, at time.Time) error
	// RevokeAuthRequests revokes the Account's Auth Requests that are not revoked yet.
	RevokeAuthRequests(ctx context.Context, accountID int64, at time.Time) error
	// ForgetEmail blanks the email wherever a sign-in kept it: the Account's Sign-in Failures, and the
	// Auth Requests that carry it, whoever they belong to.
	ForgetEmail(ctx context.Context, accountID int64, email string, at time.Time) error
	// DeleteIdentities ends the Account's Identities and blanks what they name the Person by. The
	// rows stay.
	DeleteIdentities(ctx context.Context, accountID int64, at time.Time) error
	// DeleteAccount saves the Account as deleted and blanked. Its row stays.
	DeleteAccount(ctx context.Context, account *Account) error
	Commit() error
	Rollback() error
}
