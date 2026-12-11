// Package session holds the SSO Session: being signed in at auth.<domain>.
package session

import (
	"context"
	"errors"
	"time"
)

// ErrSessionNotFound means no live SSO Session: unknown, revoked or expired.
var ErrSessionNotFound = errors.New("sso session not found")

// Lifetimes (ADR 12).
const (
	IdleLimit     = 7 * 24 * time.Hour
	AbsoluteLimit = 30 * 24 * time.Hour
)

// Session is one SSO Session. Only the hash of its cookie value is kept.
type Session struct {
	ID         int64
	IDHash     []byte
	AccountID  int64
	CreatedAt  time.Time
	LastUsedAt time.Time
	RevokedAt  *time.Time
}

type SessionReader interface {
	FindByIDHash(ctx context.Context, idHash []byte) (*Session, error)
	FindByID(ctx context.Context, id int64) (*Session, error)
}

type SessionWriter interface {
	Create(ctx context.Context, s *Session) error
	Touch(ctx context.Context, id int64, at time.Time) error
}
