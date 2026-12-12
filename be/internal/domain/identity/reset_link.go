package identity

import "time"

// ResetLinkLifetime is how long a Reset Link can change the password.
const ResetLinkLifetime = time.Hour

// ResetLink is the link that lets a Person choose a new password. Only the hash of its token is
// kept. It remembers the Client and the Auth Request the Person started from, so that the reset can
// send them back there.
//
// A row with no token is a notice: it tells the Person that the Account signs in with Google. It
// can never be opened, but it counts towards ResendInterval like any link.
type ResetLink struct {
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

// NewResetLink returns a link for an Account, live for ResetLinkLifetime from now.
func NewResetLink(
	accountID int64,
	clientID *int64,
	authRequestID *string,
	tokenHash []byte,
	now time.Time,
) *ResetLink {
	return &ResetLink{
		TokenHash:     tokenHash,
		AccountID:     accountID,
		ClientID:      clientID,
		AuthRequestID: authRequestID,
		CreatedAt:     now,
		ExpiresAt:     now.Add(ResetLinkLifetime),
	}
}

// NewGoogleNotice returns the row that records a reset request for an Account with no password.
// It has no token, and it is expired from the start, so no link can ever open it.
func NewGoogleNotice(accountID int64, now time.Time) *ResetLink {
	return &ResetLink{
		AccountID: accountID,
		CreatedAt: now,
		ExpiresAt: now,
	}
}

// IsNotice reports whether the row is a notice for a Google Account rather than a link.
func (l *ResetLink) IsNotice() bool {
	return l.TokenHash == nil
}

// LiveAt reports whether the link can still change the password at the given time.
func (l *ResetLink) LiveAt(now time.Time) bool {
	return !l.IsNotice() && l.UsedAt == nil && l.RevokedAt == nil && now.Before(l.ExpiresAt)
}

// Use marks the link as used. A link that is not live at the given time is left as it is.
func (l *ResetLink) Use(at time.Time) error {
	if !l.LiveAt(at) {
		return ErrResetLinkExpired
	}

	l.UsedAt = &at

	return nil
}

// CanSendResetLink reports whether an email may be sent for the Account, given its newest reset
// row, a link or a notice. It waits until ResendInterval after that row was created. Nil means the
// Account has none.
func CanSendResetLink(newest *ResetLink, now time.Time) bool {
	if newest == nil {
		return true
	}

	return !now.Before(newest.CreatedAt.Add(ResendInterval))
}
