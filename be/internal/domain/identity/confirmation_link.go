package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

// ConfirmationLinkLifetime is how long a Confirmation Link can confirm an email.
const ConfirmationLinkLifetime = 24 * time.Hour

// ResendInterval is the least time between two Confirmation Links of one Account.
const ResendInterval = time.Minute

// tokenBytes is the random part of a token: 256 bits.
const tokenBytes = 32

// ConfirmationLink is the link that asks a Person to confirm their email. Only the hash of its
// token is kept. It remembers the Client and the Auth Request the Person started from, so that
// confirming it can send them back there.
type ConfirmationLink struct {
	ID            int64
	TokenHash     []byte
	AccountID     int64
	ClientID      *int64
	AuthRequestID *string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	UsedAt        *time.Time
	RevokedAt     *time.Time
}

// NewConfirmationLink returns a link for an Account, live for ConfirmationLinkLifetime from now.
func NewConfirmationLink(
	accountID int64,
	clientID *int64,
	authRequestID *string,
	tokenHash []byte,
	now time.Time,
) *ConfirmationLink {
	return &ConfirmationLink{
		TokenHash:     tokenHash,
		AccountID:     accountID,
		ClientID:      clientID,
		AuthRequestID: authRequestID,
		CreatedAt:     now,
		ExpiresAt:     now.Add(ConfirmationLinkLifetime),
	}
}

// LiveAt reports whether the link can still confirm its email at the given time.
func (l *ConfirmationLink) LiveAt(now time.Time) bool {
	return l.UsedAt == nil && l.RevokedAt == nil && now.Before(l.ExpiresAt)
}

// Use marks the link as used. A link that is not live at the given time is left as it is.
func (l *ConfirmationLink) Use(at time.Time) error {
	if !l.LiveAt(at) {
		return ErrConfirmationLinkExpired
	}

	l.UsedAt = &at

	return nil
}

// CanSendNewLink reports whether a new link may be sent, given the Account's newest link. A new
// link waits until ResendInterval after the newest was created. Nil means the Account has none.
func CanSendNewLink(newest *ConfirmationLink, now time.Time) bool {
	if newest == nil {
		return true
	}

	return !now.Before(newest.CreatedAt.Add(ResendInterval))
}

// NewToken returns a new token: 32 random bytes from crypto/rand, base64url without padding. The
// token goes into the email and is never stored.
func NewToken() (string, error) {
	buf := make([]byte, tokenBytes)

	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// TokenHash is the form a token is stored in. The SHA-256 keeps a leaked table of links from
// being used as tokens.
func TokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}
