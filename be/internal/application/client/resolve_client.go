package client

import (
	"context"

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
	found, err := u.clients.FindByClientID(ctx, input.ClientID)
	if err != nil {
		return ClientView{}, err
	}

	if !found.HasRedirectURI(input.RedirectURI) {
		return ClientView{}, client.ErrRedirectNotRegistered
	}

	return viewOf(found), nil
}
