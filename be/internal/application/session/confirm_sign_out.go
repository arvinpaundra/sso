package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// ConfirmSignOutInput is the Person confirming a sign-out. Without RequestID they signed out from
// the signed-in page, or after a confirmation page expired.
type ConfirmSignOutInput struct {
	Token     string
	RequestID string
}

// ConfirmSignOut ends the browser's SSO Session once the Person confirmed.
type ConfirmSignOut struct {
	sessions session.SessionReader
	requests session.SignOutRequestReader
	used     session.SignOutRequestWriter
	revoker  session.SessionRevoker
	clients  client.ClientReader
	clock    clock.Clock
}

func NewConfirmSignOut(
	sessions session.SessionReader,
	requests session.SignOutRequestReader,
	used session.SignOutRequestWriter,
	revoker session.SessionRevoker,
	clients client.ClientReader,
	clock clock.Clock,
) *ConfirmSignOut {
	return &ConfirmSignOut{
		sessions: sessions,
		requests: requests,
		used:     used,
		revoker:  revoker,
		clients:  clients,
		clock:    clock,
	}
}

func (u *ConfirmSignOut) Execute(_ context.Context, _ ConfirmSignOutInput) (SignOutTarget, error) {
	return SignOutTarget{}, errors.New("not implemented: FR2-T1")
}
