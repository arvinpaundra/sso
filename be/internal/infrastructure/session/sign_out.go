package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// sessionClientRow is the session_clients table as GORM sees it.
type sessionClientRow struct {
	SessionID       int64     `gorm:"column:session_id"`
	ClientID        int64     `gorm:"column:client_id"`
	FirstSignedInAt time.Time `gorm:"column:first_signed_in_at"`
}

func (sessionClientRow) TableName() string {
	return "session_clients"
}

// signOutRequestRow is the sign_out_requests table as GORM sees it.
type signOutRequestRow struct {
	ID                    string     `gorm:"column:id;primaryKey"`
	SessionID             int64      `gorm:"column:session_id"`
	ClientID              *int64     `gorm:"column:client_id"`
	PostLogoutRedirectURI string     `gorm:"column:post_logout_redirect_uri"`
	State                 string     `gorm:"column:state"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	ExpiresAt             time.Time  `gorm:"column:expires_at"`
	UsedAt                *time.Time `gorm:"column:used_at"`
}

func (signOutRequestRow) TableName() string {
	return "sign_out_requests"
}

// Revoke ends a live SSO Session. In the same transaction it owes one logout delivery to every Client
// signed in during the Session that has a back-channel logout address, so a crash never loses a notice.
func (r *Repository) Revoke(ctx context.Context, id int64, at time.Time) error {
	return r.db.
		WithContext(ctx).
		Transaction(func(tx *gorm.DB) error {
			if err := owe(tx, at, "sc.session_id = ?", id); err != nil {
				return err
			}

			result := tx.
				Model(&model{}).
				Where("id = ? AND revoked_at IS NULL", id).
				Update("revoked_at", at)
			if result.Error != nil {
				return result.Error
			}

			if result.RowsAffected == 0 {
				return session.ErrSessionNotFound
			}

			return nil
		})
}

// RevokeAccountSessions ends every live SSO Session of an Account and owes their logout deliveries.
// It runs on the caller's transaction, so the caller's commit makes both true or neither.
func RevokeAccountSessions(tx *gorm.DB, accountID int64, at time.Time) error {
	if err := owe(tx, at, "s.account_id = ?", accountID); err != nil {
		return err
	}

	err := tx.
		Model(&model{}).
		Where("account_id = ? AND revoked_at IS NULL", accountID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke account sessions: %w", err)
	}

	return nil
}

// owe inserts one logout delivery for each back-channel Client of the live Sessions that where
// selects. It must run before those Sessions are revoked, since it reads the ones still live.
func owe(tx *gorm.DB, at time.Time, where string, args ...any) error {
	query := `INSERT INTO logout_deliveries (client_id, account_id, sid, created_at, attempts, next_attempt_at)
		SELECT sc.client_id, s.account_id, s.sid, ?, 0, ?
		FROM session_clients sc
		JOIN sessions s ON s.id = sc.session_id
		JOIN clients c ON c.id = sc.client_id
		WHERE ` + where + `
		  AND s.revoked_at IS NULL
		  AND c.backchannel_logout_uri IS NOT NULL
		  AND c.backchannel_logout_uri <> ''
		  AND c.deleted_at IS NULL`

	values := append([]any{at, at}, args...)

	if err := tx.Exec(query, values...).Error; err != nil {
		return fmt.Errorf("owe logout deliveries: %w", err)
	}

	return nil
}

// RecordClient records that a Client signed the Person in during an SSO Session. A Client already recorded
// for the Session is left as it was.
func (r *Repository) RecordClient(ctx context.Context, sessionID, clientID int64, at time.Time) error {
	row := sessionClientRow{
		SessionID:       sessionID,
		ClientID:        clientID,
		FirstSignedInAt: at,
	}

	return r.db.
		WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row).
		Error
}

func (r *Repository) CreateSignOutRequest(ctx context.Context, req *session.SignOutRequest) error {
	row := signOutRequestRow{
		ID:                    req.ID,
		SessionID:             req.SessionID,
		ClientID:              req.ClientID,
		PostLogoutRedirectURI: req.PostLogoutRedirectURI,
		State:                 req.State,
		CreatedAt:             req.CreatedAt,
		ExpiresAt:             req.ExpiresAt,
		UsedAt:                req.UsedAt,
	}

	return r.db.
		WithContext(ctx).
		Create(&row).
		Error
}

func (r *Repository) FindSignOutRequest(ctx context.Context, id string) (*session.SignOutRequest, error) {
	var row signOutRequestRow

	err := r.db.
		WithContext(ctx).
		Where("id = ?", id).
		Take(&row).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, session.ErrSignOutRequestNotFound
	}
	if err != nil {
		return nil, err
	}

	return &session.SignOutRequest{
		ID:                    row.ID,
		SessionID:             row.SessionID,
		ClientID:              row.ClientID,
		PostLogoutRedirectURI: row.PostLogoutRedirectURI,
		State:                 row.State,
		CreatedAt:             row.CreatedAt,
		ExpiresAt:             row.ExpiresAt,
		UsedAt:                row.UsedAt,
	}, nil
}

// UseSignOutRequest marks a Sign-out Request used. It only succeeds while the request is unused and not
// expired, so a confirmation cannot be spent twice.
func (r *Repository) UseSignOutRequest(ctx context.Context, id string, at time.Time) error {
	result := r.db.
		WithContext(ctx).
		Model(&signOutRequestRow{}).
		Where("id = ? AND used_at IS NULL AND expires_at > ?", id, at).
		Update("used_at", at)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return session.ErrSignOutRequestNotFound
	}

	return nil
}
