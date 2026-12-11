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
	CreatedAt           time.Time
	ExpiresAt           time.Time
}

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
