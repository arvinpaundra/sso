package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// SignOutTarget is where the browser goes after a Sign-out. RedirectURI is the address the Client
// registered for after sign-out, with its state; it is "" when there is none, and the Person sees
// the signed-out page, branded for ClientID when a Client sent them.
type SignOutTarget struct {
	ClientID    string
	RedirectURI string
}

// SignOutInput is a sign-out the Client asked for. All but Token may be empty.
type SignOutInput struct {
	Token                 string
	ClientID              string
	PostLogoutRedirectURI string
	State                 string
}

// SignOut ends the browser's SSO Session at once, with no confirmation.
type SignOut struct {
	sessions session.SessionReader
	revoker  session.SessionRevoker
	clients  client.ClientReader
	clock    clock.Clock
}

func NewSignOut(
	sessions session.SessionReader,
	revoker session.SessionRevoker,
	clients client.ClientReader,
	clock clock.Clock,
) *SignOut {
	return &SignOut{
		sessions: sessions,
		revoker:  revoker,
		clients:  clients,
		clock:    clock,
	}
}

func (u *SignOut) Execute(_ context.Context, _ SignOutInput) (SignOutTarget, error) {
	return SignOutTarget{}, errors.New("not implemented: FR2-T1")
}
