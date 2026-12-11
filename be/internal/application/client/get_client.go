package client

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/client"
)

// GetClient returns a live Client by its database ID.
type GetClient struct {
	clients client.ClientReader
}

func NewGetClient(clients client.ClientReader) *GetClient {
	return &GetClient{clients: clients}
}

func (u *GetClient) Execute(ctx context.Context, id int64) (ClientView, error) {
	found, err := u.clients.FindByID(ctx, id)
	if err != nil {
		return ClientView{}, err
	}

	return viewOf(found), nil
}
