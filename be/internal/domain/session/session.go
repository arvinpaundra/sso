// Package session holds the SSO Session: being signed in at auth.<domain>.
package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"
)

// ErrSessionNotFound means no live SSO Session: unknown, revoked or expired.
var ErrSessionNotFound = errors.New("sso session not found")

// Lifetimes.
const (
	IdleLimit     = 7 * 24 * time.Hour
	AbsoluteLimit = 30 * 24 * time.Hour
)

// Session is one SSO Session. Only the hash of its cookie value is kept.
type Session struct {
	ID         int64
	IDHash     []byte
	SID        string // names the Session to Clients; the database sets it
	AccountID  int64
	CreatedAt  time.Time
	LastUsedAt time.Time
	RevokedAt  *time.Time
}

// NewSession starts a Session for an Account at the given time. Its ID is set when it is stored.
func NewSession(idHash []byte, accountID int64, now time.Time) *Session {
	return &Session{
		IDHash:     idHash,
		AccountID:  accountID,
		CreatedAt:  now,
		LastUsedAt: now,
	}
}

// HashToken is the form a cookie value is stored in. The SHA-256 keeps a leaked table from being used as cookies.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// LiveAt reports whether the Session still signs its Account in at the given time.
// It ends IdleLimit after its last use, or AbsoluteLimit after it started, and a revoked Session has ended.
func (s *Session) LiveAt(now time.Time) bool {
	if s.RevokedAt != nil {
		return false
	}

	idleEnd := s.LastUsedAt.Add(IdleLimit)
	absoluteEnd := s.CreatedAt.Add(AbsoluteLimit)

	return now.Before(idleEnd) && now.Before(absoluteEnd)
}

type SessionReader interface {
	FindByIDHash(ctx context.Context, idHash []byte) (*Session, error)
	FindByID(ctx context.Context, id int64) (*Session, error)
}

type SessionWriter interface {
	Create(ctx context.Context, s *Session) error
	Touch(ctx context.Context, id int64, at time.Time) error
}
