// Package grant holds what Clients are given: Auth Requests and Authorization Codes.
package grant

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAuthRequestNotFound       = errors.New("auth request not found")
	ErrAuthorizationCodeNotFound = errors.New("authorization code not found or already used")
	ErrClientNotFound            = errors.New("client not found")
	ErrBadClientSecret           = errors.New("client secret does not match")
	ErrAccountNotFound           = errors.New("account not found")
	ErrNoGoogleOutcome           = errors.New("no google outcome")
)

// Lifetimes.
const (
	AuthRequestLifetime = 30 * time.Minute
	CodeLifetime        = 60 * time.Second
	TokenLifetime       = 10 * time.Minute
)

// AuthRequest is a Client's pending /authorize request.
type AuthRequest struct {
	ID                  string
	ClientID            int64
	RedirectURI         string
	State               string
	Nonce               string
	Scopes              []string
	ResponseType        string
	CodeChallenge       string
	CodeChallengeMethod string
	Prompt              []string
	LoginHint           string
	MaxAgeSeconds       *int
	AccountID           *int64
	SessionID           *int64
	AuthTime            *time.Time
	Done                bool
	GoogleOutcome       GoogleOutcome
	GoogleOutcomeEmail  string
	CreatedAt           time.Time
	ExpiresAt           time.Time

	// RevokedAt is set once the Client was unlinked from the Account; a revoked Auth Request is not found.
	RevokedAt *time.Time
}

// GoogleOutcome is how a Google sign-in ended without signing the Person in; empty when it did not.
type GoogleOutcome string

const (
	GoogleCancelled        GoogleOutcome = "cancelled"
	GoogleEmailHasPassword GoogleOutcome = "email_has_password"
	GoogleEmailNotVerified GoogleOutcome = "email_not_verified"
)

// Expired reports whether the Auth Request has passed its lifetime at now.
func (r *AuthRequest) Expired(now time.Time) bool {
	return !now.Before(r.ExpiresAt)
}

type AuthRequestReader interface {
	FindByID(ctx context.Context, id string) (*AuthRequest, error)
}

type AuthRequestWriter interface {
	Create(ctx context.Context, r *AuthRequest) error
	Complete(ctx context.Context, id string, accountID, sessionID int64, at time.Time) error
	SaveGoogleOutcome(ctx context.Context, id string, outcome GoogleOutcome, email string) error
}

// ClientInfo is what grant needs to know of a Client; the client context provides it (port).
type ClientInfo struct {
	ID           int64
	ClientID     string
	RedirectURIs []string
}

// Clients is the port to the client context.
type Clients interface {
	FindClient(ctx context.Context, clientID string) (ClientInfo, error)
	AuthenticateClient(ctx context.Context, clientID, secret string) error
}

// AccountProfile is what tokens say about the Person; the identity context provides it (port).
type AccountProfile struct {
	Subject    string
	Name       string
	Email      string
	PictureURL string
}

// Accounts is the port to the identity context.
type Accounts interface {
	Profile(ctx context.Context, accountID int64) (AccountProfile, error)
}

// SignIns is the port that records a Client sign-in once its code is issued: the session context
// extends the SSO Session's idle limit, and the client context records the Connection.
type SignIns interface {
	RecordClientSignIn(ctx context.Context, sessionID, accountID, clientID int64) error
}

// Sessions is the port to the session context: the sid that names an SSO Session to Clients.
type Sessions interface {
	SID(ctx context.Context, sessionID int64) (string, error)
}
