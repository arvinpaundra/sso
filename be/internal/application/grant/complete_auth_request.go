package grant

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

type CompleteAuthRequestInput struct {
	AuthRequestID string
	AccountID     int64
	SessionID     int64
}

// CompleteAuthRequest marks an Auth Request signed in, so the provider can issue its code.
type CompleteAuthRequest struct {
	reader grant.AuthRequestReader
	writer grant.AuthRequestWriter
	clock  clock.Clock
}

func NewCompleteAuthRequest(reader grant.AuthRequestReader, writer grant.AuthRequestWriter, clock clock.Clock) *CompleteAuthRequest {
	return &CompleteAuthRequest{
		reader: reader,
		writer: writer,
		clock:  clock,
	}
}

func (u *CompleteAuthRequest) Execute(ctx context.Context, input CompleteAuthRequestInput) error {
	now := u.clock.Now()

	req, err := u.reader.FindByID(ctx, input.AuthRequestID)
	if err != nil {
		return err
	}

	if req.Expired(now) {
		return grant.ErrAuthRequestNotFound
	}

	return u.writer.Complete(ctx, input.AuthRequestID, input.AccountID, input.SessionID, now)
}
