package session

import (
	"context"
	"errors"
	"time"
)

// ErrSignOutRequestNotFound means no usable Sign-out Request: unknown, used, expired or another browser's.
var ErrSignOutRequestNotFound = errors.New("sign-out request not found")

// SignOutRequestLifetime is how long a sign-out confirmation page stays valid.
const SignOutRequestLifetime = 10 * time.Minute

// SignOutRequest is a sign-out waiting for the Person's confirmation. ClientID is the Client that sent the
// Person, if any; PostLogoutRedirectURI is set only when that Client registered it.
type SignOutRequest struct {
	ID                    string
	SessionID             int64
	ClientID              *int64
	PostLogoutRedirectURI string
	State                 string
	CreatedAt             time.Time
	ExpiresAt             time.Time
	UsedAt                *time.Time
}

type SignOutRequestReader interface {
	FindSignOutRequest(ctx context.Context, id string) (*SignOutRequest, error)
}

type SignOutRequestWriter interface {
	CreateSignOutRequest(ctx context.Context, r *SignOutRequest) error
	UseSignOutRequest(ctx context.Context, id string, at time.Time) error
}

// SessionRevoker ends SSO Sessions.
type SessionRevoker interface {
	// Revoke ends a live Session and, in the same transaction, owes a Logout Delivery to every Client signed
	// in during it that registered a back-channel logout address. It returns ErrSessionNotFound when the
	// Session had already ended.
	Revoke(ctx context.Context, id int64, at time.Time) error
}

// SessionClientRecorder records which Clients signed the Person in during a Session.
type SessionClientRecorder interface {
	RecordClient(ctx context.Context, sessionID, clientID int64, at time.Time) error
}
