package client

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// RevokeAccountConnections ends every live Connection of an Account, so that no Client stays linked to
// it. It runs on the caller's transaction, so the caller's commit makes the revocation true or nothing
// at all.
func RevokeAccountConnections(tx *gorm.DB, accountID int64, at time.Time) error {
	err := tx.
		Model(&connectionRow{}).
		Where("account_id = ? AND revoked_at IS NULL", accountID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke account connections: %w", err)
	}

	return nil
}
