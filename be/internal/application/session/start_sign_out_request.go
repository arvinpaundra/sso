package session

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// StartSignOutRequestInput is a sign-out the Person must confirm. All but SessionID may be empty.
type StartSignOutRequestInput struct {
	SessionID             int64
	ClientID              string
	PostLogoutRedirectURI string
	State                 string
}

// StartSignOutRequest keeps a sign-out until the Person confirms it, and returns its id.
type StartSignOutRequest struct {
	requests session.SignOutRequestWriter
	clients  client.ClientReader
	clock    clock.Clock
}

func NewStartSignOutRequest(
	requests session.SignOutRequestWriter,
	clients client.ClientReader,
	clock clock.Clock,
) *StartSignOutRequest {
	return &StartSignOutRequest{
		requests: requests,
		clients:  clients,
		clock:    clock,
	}
}

func (u *StartSignOutRequest) Execute(ctx context.Context, input StartSignOutRequestInput) (string, error) {
	now := u.clock.Now()

	c, err := findClient(ctx, u.clients, input.ClientID)
	if err != nil {
		return "", err
	}

	request := &session.SignOutRequest{
		ID:        grant.NewID(),
		SessionID: input.SessionID,
		CreatedAt: now,
		ExpiresAt: now.Add(session.SignOutRequestLifetime),
	}

	if c != nil {
		request.ClientID = &c.ID
	}

	// The Client's address and state are kept only when the Client registered that address.
	if registeredAddress(c, input.PostLogoutRedirectURI) {
		request.PostLogoutRedirectURI = input.PostLogoutRedirectURI
		request.State = input.State
	}

	err = u.requests.CreateSignOutRequest(ctx, request)
	if err != nil {
		return "", err
	}

	return request.ID, nil
}
