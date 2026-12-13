package client

import (
	"context"
	"time"
)

// UnlinkUnitOfWork runs an unlink in one transaction.
type UnlinkUnitOfWork interface {
	Begin(ctx context.Context) (UnlinkTx, error)
}

// UnlinkTx is one unlink transaction. Each step runs in it; Commit makes all of them true, Rollback
// makes none of them.
type UnlinkTx interface {
	// RevokeConnection revokes the Connection of the Account and the Client, unless it is revoked already.
	RevokeConnection(ctx context.Context, accountID, clientID int64, at time.Time) error
	// RevokeAuthRequests revokes the Account's Auth Requests with the Client, unless they are revoked already.
	RevokeAuthRequests(ctx context.Context, accountID, clientID int64, at time.Time) error
	// FailLogoutDeliveries gives up the logout notices owed to the Client for the Account that are neither
	// delivered nor given up.
	FailLogoutDeliveries(ctx context.Context, accountID, clientID int64, at time.Time) error
	Commit() error
	Rollback() error
}
