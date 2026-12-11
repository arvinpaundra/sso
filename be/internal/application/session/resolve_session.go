package session

import (
	"context"
	"errors"
	"time"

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
	now      func() time.Time
}

func NewResolveSession(sessions session.SessionReader, now func() time.Time) *ResolveSession {
	return &ResolveSession{
		sessions: sessions,
		now:      now,
	}
}

func (u *ResolveSession) Execute(ctx context.Context, token string) (ActiveSession, error) {
	return ActiveSession{}, errors.New("not implemented: FR1-T2")
}
