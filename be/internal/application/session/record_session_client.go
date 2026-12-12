package session

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// RecordSessionClient records that a Client signed the Person in during an SSO Session, so a
// Sign-out notifies it.
type RecordSessionClient struct {
	recorder session.SessionClientRecorder
	clock    clock.Clock
}

func NewRecordSessionClient(recorder session.SessionClientRecorder, clock clock.Clock) *RecordSessionClient {
	return &RecordSessionClient{
		recorder: recorder,
		clock:    clock,
	}
}

// Execute records nothing yet, so Client sign-ins keep working until recording is built.
func (u *RecordSessionClient) Execute(_ context.Context, _, _ int64) error {
	return nil
}
