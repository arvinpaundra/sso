package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// tokenBytes is the size of the random part of a cookie value.
const tokenBytes = 32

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
	now := u.clock.Now()

	token, err := newToken()
	if err != nil {
		return StartedSession{}, err
	}

	s := session.NewSession(session.HashToken(token), accountID, now)

	err = u.sessions.Create(ctx, s)
	if err != nil {
		return StartedSession{}, err
	}

	return StartedSession{
		ID:    s.ID,
		Token: token,
	}, nil
}

// newToken returns the cookie value: random bytes from crypto/rand, base64url without padding.
func newToken() (string, error) {
	buf := make([]byte, tokenBytes)

	_, err := rand.Read(buf)
	if err != nil {
		return "", fmt.Errorf("read random token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}
