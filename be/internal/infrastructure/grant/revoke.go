package grant

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// RevokeAuthRequests revokes the Account's Auth Requests with a Client that are not revoked yet. The
// tokens and codes of those requests stop working. It runs on the caller's transaction, so the caller's
// commit makes the revocation true or nothing at all.
func RevokeAuthRequests(tx *gorm.DB, accountID, clientID int64, at time.Time) error {
	err := tx.
		Model(&authRequestRow{}).
		Where("account_id = ? AND client_id = ? AND revoked_at IS NULL", accountID, clientID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke auth requests: %w", err)
	}

	return nil
}
