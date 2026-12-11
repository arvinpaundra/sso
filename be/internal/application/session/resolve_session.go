package session

import (
	"context"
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
	now := u.clock.Now()

	found, err := u.sessions.FindByIDHash(ctx, session.HashToken(token))
	if err != nil {
		return ActiveSession{}, err
	}

	if !found.LiveAt(now) {
		return ActiveSession{}, session.ErrSessionNotFound
	}

	return ActiveSession{
		ID:        found.ID,
		AccountID: found.AccountID,
		StartedAt: found.CreatedAt,
	}, nil
}
