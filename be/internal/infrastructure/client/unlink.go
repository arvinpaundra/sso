package client

import (
	"context"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/client"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	infrasession "github.com/arvinpaundra/sso/internal/infrastructure/session"
	"gorm.io/gorm"
)

// UnlinkUnitOfWork implements client.UnlinkUnitOfWork.
type UnlinkUnitOfWork struct {
	db *gorm.DB
}

func NewUnlinkUnitOfWork(db *gorm.DB) *UnlinkUnitOfWork {
	return &UnlinkUnitOfWork{db: db}
}

func (u *UnlinkUnitOfWork) Begin(ctx context.Context) (client.UnlinkTx, error) {
	tx := u.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, fmt.Errorf("begin transaction: %w", tx.Error)
	}

	return &unlinkTx{db: tx}, nil
}

// unlinkTx implements client.UnlinkTx on one GORM transaction.
type unlinkTx struct {
	db *gorm.DB
}

// RevokeConnection names its columns and revokes only the Connection that is live, so the update cannot
// touch the rest of the row.
func (t *unlinkTx) RevokeConnection(ctx context.Context, accountID, clientID int64, at time.Time) error {
	err := t.db.WithContext(ctx).
		Model(&connectionRow{}).
		Where("account_id = ? AND client_id = ? AND revoked_at IS NULL", accountID, clientID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke connection: %w", err)
	}

	return nil
}

func (t *unlinkTx) RevokeAuthRequests(ctx context.Context, accountID, clientID int64, at time.Time) error {
	return infragrant.RevokeAuthRequests(t.db.WithContext(ctx), accountID, clientID, at)
}

func (t *unlinkTx) FailLogoutDeliveries(ctx context.Context, accountID, clientID int64, at time.Time) error {
	return infrasession.FailLogoutDeliveries(t.db.WithContext(ctx), accountID, clientID, at)
}

func (t *unlinkTx) Commit() error {
	return t.db.Commit().Error
}

func (t *unlinkTx) Rollback() error {
	return t.db.Rollback().Error
}
