package grant

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// ErrProofRefused means the proof does not show a live sign-in of the Client: it is unknown, its Auth
// Request is revoked, it was issued to another Client, or the SSO Session it was issued in has ended.
var ErrProofRefused = errors.New("proof of sign-in refused")

// ProofInput is a proof of sign-in a Client shows: the Auth Request its ID token names, and the Client
// that shows it.
type ProofInput struct {
	AuthRequestID string
	ClientID      int64
}

// CheckProofOfSignIn returns the Account a proof of sign-in is for, while the Auth Request is not revoked
// and the SSO Session it was issued in is still live. An expired ID token is still a proof: only its
// Auth Request and its Session decide.
type CheckProofOfSignIn struct {
	requests grant.AuthRequestReader
	sessions session.SessionReader
	clock    clock.Clock
}

func NewCheckProofOfSignIn(
	requests grant.AuthRequestReader,
	sessions session.SessionReader,
	clock clock.Clock,
) *CheckProofOfSignIn {
	return &CheckProofOfSignIn{
		requests: requests,
		sessions: sessions,
		clock:    clock,
	}
}

func (u *CheckProofOfSignIn) Execute(ctx context.Context, input ProofInput) (int64, error) {
	now := u.clock.Now()

	req, err := u.requests.FindByID(ctx, input.AuthRequestID)
	if errors.Is(err, grant.ErrAuthRequestNotFound) {
		return 0, ErrProofRefused
	}
	if err != nil {
		return 0, err
	}

	if req.ClientID != input.ClientID || req.AccountID == nil || req.SessionID == nil {
		return 0, ErrProofRefused
	}

	found, err := u.sessions.FindByID(ctx, *req.SessionID)
	if errors.Is(err, session.ErrSessionNotFound) {
		return 0, ErrProofRefused
	}
	if err != nil {
		return 0, err
	}

	if !found.LiveAt(now) || found.AccountID != *req.AccountID {
		return 0, ErrProofRefused
	}

	return *req.AccountID, nil
}
