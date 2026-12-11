package client

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/client"
)

type RecordConnectionInput struct {
	AccountID int64
	ClientID  int64
}

// RecordConnection notes that an Account signed in to a Client: first use once, last use every time.
type RecordConnection struct {
	connections client.ConnectionWriter
	now         func() time.Time
}

func NewRecordConnection(connections client.ConnectionWriter, now func() time.Time) *RecordConnection {
	return &RecordConnection{
		connections: connections,
		now:         now,
	}
}

func (u *RecordConnection) Execute(ctx context.Context, input RecordConnectionInput) error {
	return errors.New("not implemented: FR1-T3")
}
