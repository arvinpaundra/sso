package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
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

// Execute ends the browser's SSO Session. A confirmation must name the browser's own live SSO Session and be
// unused and unexpired; any other is session.ErrSignOutRequestNotFound and ends nothing.
func (u *ConfirmSignOut) Execute(ctx context.Context, input ConfirmSignOutInput) (SignOutTarget, error) {
	now := u.clock.Now()

	current, err := liveSession(ctx, u.sessions, input.Token, now)
	if err != nil {
		return SignOutTarget{}, err
	}

	if input.RequestID == "" {
		err = endSession(ctx, u.revoker, current, now)
		if err != nil {
			return SignOutTarget{}, err
		}

		return SignOutTarget{}, nil
	}

	// A malformed ID is refused before the lookup, so it never reaches the database.
	if !grant.IsID(input.RequestID) {
		return SignOutTarget{}, session.ErrSignOutRequestNotFound
	}

	request, err := u.requests.FindSignOutRequest(ctx, input.RequestID)
	if err != nil {
		return SignOutTarget{}, err
	}

	if current == nil || request.SessionID != current.ID || !now.Before(request.ExpiresAt) || request.UsedAt != nil {
		return SignOutTarget{}, session.ErrSignOutRequestNotFound
	}

	err = u.used.UseSignOutRequest(ctx, input.RequestID, now)
	if err != nil {
		return SignOutTarget{}, err
	}

	err = endSession(ctx, u.revoker, current, now)
	if err != nil {
		return SignOutTarget{}, err
	}

	c, err := u.clientOf(ctx, request)
	if err != nil {
		return SignOutTarget{}, err
	}

	return targetFor(c, request.PostLogoutRedirectURI, request.State)
}

// clientOf returns the Client that sent the Person, or nil when there was none.
func (u *ConfirmSignOut) clientOf(ctx context.Context, request *session.SignOutRequest) (*client.Client, error) {
	if request.ClientID == nil {
		return nil, nil
	}

	c, err := u.clients.FindByID(ctx, *request.ClientID)
	if errors.Is(err, client.ErrClientNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return c, nil
}
