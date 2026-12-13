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
			var rows []model

			result := tx.
				Model(&rows).
				Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
				Where("id = ? AND revoked_at IS NULL", id).
				Update("revoked_at", at)
			if result.Error != nil {
				return result.Error
			}

			if result.RowsAffected == 0 {
				return session.ErrSessionNotFound
			}

			return owe(tx, at, sessionIDs(rows))
		})
}

// RevokeAccountSessions ends every live SSO Session of an Account and owes their logout deliveries.
// It runs on the caller's transaction, so the caller's commit makes both true or neither.
func RevokeAccountSessions(tx *gorm.DB, accountID int64, at time.Time) error {
	var rows []model

	err := tx.
		Model(&rows).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
		Where("account_id = ? AND revoked_at IS NULL", accountID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke account sessions: %w", err)
	}

	return owe(tx, at, sessionIDs(rows))
}

// OweAccountDeleted owes one deletion notice to each Client still linked to an Account, when the Client has
// an address for those notices. A deletion notice is about the whole Account, so it names no SSO Session.
// It runs on the caller's transaction, and it must run before the Connections are revoked, since only the
// live ones are linked.
func OweAccountDeleted(tx *gorm.DB, accountID int64, at time.Time) error {
	query := `INSERT INTO logout_deliveries
			(client_id, account_id, sid, event, created_at, attempts, next_attempt_at)
		SELECT cn.client_id, cn.account_id, CAST(NULL AS UUID), ?, ?, 0, ?
		FROM connections cn
		JOIN clients c ON c.id = cn.client_id
		WHERE cn.account_id = ?
		  AND cn.revoked_at IS NULL
		  AND c.deleted_at IS NULL
		  AND c.account_deletion_uri IS NOT NULL
		  AND c.account_deletion_uri <> ''`

	err := tx.Exec(
		query,
		string(session.EventAccountDeleted),
		at,
		at,
		accountID,
	).Error
	if err != nil {
		return fmt.Errorf("owe account deletion notices: %w", err)
	}

	return nil
}

// FailLogoutDeliveries gives up the logout notices owed to a Client for an Account that are neither
// delivered nor given up yet. It runs on the caller's transaction, so the caller's commit makes it true
// or nothing at all.
func FailLogoutDeliveries(tx *gorm.DB, accountID, clientID int64, at time.Time) error {
	err := tx.
		Table("logout_deliveries").
		Where("account_id = ? AND client_id = ? AND delivered_at IS NULL AND failed_at IS NULL", accountID, clientID).
		Update("failed_at", at).
		Error
	if err != nil {
		return fmt.Errorf("fail logout deliveries: %w", err)
	}

	return nil
}

// sessionIDs returns the IDs of the Sessions an update ended, so only those owe logout deliveries.
func sessionIDs(rows []model) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}

	return ids
}

// owe inserts one logout delivery for each back-channel Client signed in during the Sessions with the
// given IDs. It runs after those Sessions are revoked, and only the Sessions that update ended are passed
// in, so a notice is owed once and never for a Session that was already ended. A Client whose Connection
// is revoked is unlinked from the Account, so it is owed nothing.
func owe(tx *gorm.DB, at time.Time, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	query := `INSERT INTO logout_deliveries (client_id, account_id, sid, created_at, attempts, next_attempt_at)
		SELECT sc.client_id, s.account_id, s.sid, ?, 0, ?
		FROM session_clients sc
		JOIN sessions s ON s.id = sc.session_id
		JOIN clients c ON c.id = sc.client_id
		WHERE sc.session_id IN ?
		  AND c.backchannel_logout_uri IS NOT NULL
		  AND c.backchannel_logout_uri <> ''
		  AND c.deleted_at IS NULL
		  AND NOT EXISTS (
		      SELECT 1
		      FROM connections cn
		      WHERE cn.account_id = s.account_id
		        AND cn.client_id = sc.client_id
		        AND cn.revoked_at IS NOT NULL
		  )`

	if err := tx.Exec(query, at, at, ids).Error; err != nil {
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
