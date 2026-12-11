package session

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// ActiveSession is a live SSO Session.
type ActiveSession struct {
	ID        int64
	AccountID int64
	StartedAt time.Time
}

// ResolveSession finds the live SSO Session of a cookie value. It never extends it.
type ResolveSession struct {
	sessions session.SessionReader
	clock    clock.Clock
}

func NewResolveSession(sessions session.SessionReader, clock clock.Clock) *ResolveSession {
	return &ResolveSession{
		sessions: sessions,
		clock:    clock,
	}
}

func (u *ResolveSession) Execute(ctx context.Context, token string) (ActiveSession, error) {
	return ActiveSession{}, errors.New("not implemented: FR1-T2")
}
