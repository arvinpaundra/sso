package client

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
)

type UnlinkClientInput struct {
	AccountID int64
	ClientID  int64
}

// UnlinkClient unlinks a Client from an Account: the Connection, the Auth Requests the Client was given
// and the logout notices still owed to it end together, in one transaction.
type UnlinkClient struct {
	uow   client.UnlinkUnitOfWork
	clock clock.Clock
}

func NewUnlinkClient(uow client.UnlinkUnitOfWork, clock clock.Clock) *UnlinkClient {
	return &UnlinkClient{
		uow:   uow,
		clock: clock,
	}
}

func (u *UnlinkClient) Execute(ctx context.Context, input UnlinkClientInput) error {
	now := u.clock.Now()

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	if err := tx.RevokeConnection(ctx, input.AccountID, input.ClientID, now); err != nil {
		return err
	}

	if err := tx.RevokeAuthRequests(ctx, input.AccountID, input.ClientID, now); err != nil {
		return err
	}

	if err := tx.FailLogoutDeliveries(ctx, input.AccountID, input.ClientID, now); err != nil {
		return err
	}

	return tx.Commit()
}
