package client

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/client"
)

type ResolveClientInput struct {
	ClientID    string
	RedirectURI string
}

// ResolveClient checks that a sign-in request names a registered Client and one of its redirect URIs, exactly.
type ResolveClient struct {
	clients client.ClientReader
}

func NewResolveClient(clients client.ClientReader) *ResolveClient {
	return &ResolveClient{clients: clients}
}

func (u *ResolveClient) Execute(ctx context.Context, input ResolveClientInput) (ClientView, error) {
	return ClientView{}, errors.New("not implemented: FR1-T3")
}
