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

// RevokeAccountAuthRequests revokes every Auth Request of an Account, with any Client, that is not revoked
// yet. It runs on the caller's transaction, like RevokeAuthRequests.
func RevokeAccountAuthRequests(tx *gorm.DB, accountID int64, at time.Time) error {
	err := tx.
		Model(&authRequestRow{}).
		Where("account_id = ? AND revoked_at IS NULL", accountID).
		Update("revoked_at", at).
		Error
	if err != nil {
		return fmt.Errorf("revoke account auth requests: %w", err)
	}

	return nil
}

// ForgetEmail blanks an email that Auth Requests keep: the login hint the Client sent, and the email of a
// Google outcome. A column is blanked where it equals the email, whoever the request belongs to. Every
// request of the Account is blanked in both columns. It runs on the caller's transaction.
func ForgetEmail(tx *gorm.DB, accountID int64, email string) error {
	query := `UPDATE auth_requests
		SET login_hint = CASE
		        WHEN account_id = ? OR lower(login_hint) = ? THEN ''
		        ELSE login_hint
		    END,
		    google_outcome_email = CASE
		        WHEN account_id = ? OR lower(google_outcome_email) = ? THEN ''
		        ELSE google_outcome_email
		    END
		WHERE account_id = ? OR lower(login_hint) = ? OR lower(google_outcome_email) = ?`

	err := tx.Exec(
		query,
		accountID, email,
		accountID, email,
		accountID, email, email,
	).Error
	if err != nil {
		return fmt.Errorf("forget email in auth requests: %w", err)
	}

	return nil
}
