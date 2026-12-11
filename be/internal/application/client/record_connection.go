package client

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
)

type RecordConnectionInput struct {
	AccountID int64
	ClientID  int64
}

// RecordConnection notes that an Account signed in to a Client: first use once, last use every time.
type RecordConnection struct {
	connections client.ConnectionWriter
	clock       clock.Clock
}

func NewRecordConnection(connections client.ConnectionWriter, clock clock.Clock) *RecordConnection {
	return &RecordConnection{
		connections: connections,
		clock:       clock,
	}
}

func (u *RecordConnection) Execute(ctx context.Context, input RecordConnectionInput) error {
	now := u.clock.Now()

	return u.connections.Record(ctx, input.AccountID, input.ClientID, now)
}
