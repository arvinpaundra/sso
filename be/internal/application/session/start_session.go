// Package session holds the SSO Session use cases.
package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// StartedSession carries the cookie value; it is never stored.
type StartedSession struct {
	ID    int64
	Token string
}

// StartSession signs an Account in at auth.<domain>.
type StartSession struct {
	sessions session.SessionWriter
	clock    clock.Clock
}

func NewStartSession(sessions session.SessionWriter, clock clock.Clock) *StartSession {
	return &StartSession{
		sessions: sessions,
		clock:    clock,
	}
}

func (u *StartSession) Execute(ctx context.Context, accountID int64) (StartedSession, error) {
	return StartedSession{}, errors.New("not implemented: FR1-T2")
}
