package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// resetLinkModel is the password_resets table. Only the hash of the token is stored; a notice has none.
type resetLinkModel struct {
	ID            int64      `gorm:"column:id;primaryKey"`
	TokenHash     []byte     `gorm:"column:token_hash"`
	AccountID     int64      `gorm:"column:account_id"`
	ClientID      *int64     `gorm:"column:client_id"`
	AuthRequestID *string    `gorm:"column:auth_request_id"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	ExpiresAt     time.Time  `gorm:"column:expires_at"`
	UsedAt        *time.Time `gorm:"column:used_at"`
	RevokedAt     *time.Time `gorm:"column:revoked_at"`
}

func (resetLinkModel) TableName() string {
	return "password_resets"
}

// ResetLinks implements identity.ResetLinkReader on one database or transaction.
type ResetLinks struct {
	db *gorm.DB
}

// FindByTokenHash reads the row with the token's hash, without locking it.
func (r *ResetLinks) FindByTokenHash(ctx context.Context, tokenHash []byte) (*identity.ResetLink, error) {
	return r.findByTokenHash(ctx, tokenHash, false)
}

// LockByTokenHash locks the row with the token's hash, since the caller goes on to use it.
func (r *ResetLinks) LockByTokenHash(ctx context.Context, tokenHash []byte) (*identity.ResetLink, error) {
	return r.findByTokenHash(ctx, tokenHash, true)
}

func (r *ResetLinks) findByTokenHash(ctx context.Context, tokenHash []byte, lock bool) (*identity.ResetLink, error) {
	var row resetLinkModel

	query := r.db.
		WithContext(ctx).
		Where("token_hash = ?", tokenHash)

	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	err := query.Take(&row).Error

	return toResetLink(row, err)
}

// Newest returns the Account's newest row, a link or a notice.
func (r *ResetLinks) Newest(ctx context.Context, accountID int64) (*identity.ResetLink, error) {
	var row resetLinkModel

	err := r.db.
		WithContext(ctx).
		Where("account_id = ?", accountID).
		Order("created_at DESC, id DESC").
		Take(&row).
		Error

	return toResetLink(row, err)
}

// toResetLink maps a row to the domain, and a missing row to identity.ErrResetLinkNotFound.
func toResetLink(row resetLinkModel, err error) (*identity.ResetLink, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, identity.ErrResetLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find reset link: %w", err)
	}

	return &identity.ResetLink{
		ID:            row.ID,
		TokenHash:     row.TokenHash,
		AccountID:     row.AccountID,
		ClientID:      row.ClientID,
		AuthRequestID: row.AuthRequestID,
		CreatedAt:     row.CreatedAt,
		ExpiresAt:     row.ExpiresAt,
		UsedAt:        row.UsedAt,
		RevokedAt:     row.RevokedAt,
	}, nil
}
