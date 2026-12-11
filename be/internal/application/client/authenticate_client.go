package client

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/client"
)

type AuthenticateClientInput struct {
	ClientID string
	Secret   string
}

// AuthenticateClient checks a Client's secret, in constant time.
type AuthenticateClient struct {
	clients client.ClientReader
}

func NewAuthenticateClient(clients client.ClientReader) *AuthenticateClient {
	return &AuthenticateClient{clients: clients}
}

func (u *AuthenticateClient) Execute(ctx context.Context, input AuthenticateClientInput) (ClientView, error) {
	found, err := u.clients.FindByClientID(ctx, input.ClientID)
	if err != nil {
		return ClientView{}, err
	}

	if !found.SecretMatches(input.Secret) {
		return ClientView{}, client.ErrBadClientSecret
	}

	return viewOf(found), nil
}
