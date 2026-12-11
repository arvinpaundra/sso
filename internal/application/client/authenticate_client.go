package client

import (
	"context"
	"errors"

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
	return ClientView{}, errors.New("not implemented: FR1-T3")
}
