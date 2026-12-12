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

func (u *RecordSessionClient) Execute(ctx context.Context, sessionID, clientID int64) error {
	return u.recorder.RecordClient(ctx, sessionID, clientID, u.clock.Now())
}
