package grant

import (
	"context"
	"errors"
	"time"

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
	now    func() time.Time
}

func NewCompleteAuthRequest(reader grant.AuthRequestReader, writer grant.AuthRequestWriter, now func() time.Time) *CompleteAuthRequest {
	return &CompleteAuthRequest{
		reader: reader,
		writer: writer,
		now:    now,
	}
}

func (u *CompleteAuthRequest) Execute(ctx context.Context, input CompleteAuthRequestInput) error {
	return errors.New("not implemented: FR1-T4")
}
