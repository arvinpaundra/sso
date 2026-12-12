package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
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

func (u *StartSignOutRequest) Execute(_ context.Context, _ StartSignOutRequestInput) (string, error) {
	return "", errors.New("not implemented: FR2-T1")
}
