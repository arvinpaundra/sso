package identity

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ListConnected reads the Accounts and their Connections in one query, so an Account unlinked or deleted
// before it is never returned.
func (r *Repository) ListConnected(ctx context.Context, clientID int64, subjects []identity.Subject) ([]*identity.Account, error) {
	values := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		values = append(values, string(subject))
	}

	var rows []accountModel

	err := r.db.WithContext(ctx).
		Model(&accountModel{}).
		Select("accounts.id, accounts.subject, accounts.name, accounts.picture_url").
		Joins(
			"JOIN connections ON connections.account_id = accounts.id "+
				"AND connections.client_id = ? AND connections.revoked_at IS NULL",
			clientID,
		).
		Where("accounts.subject IN ?", values).
		Where("accounts.deleted_at IS NULL").
		Find(&rows).
		Error
	if err != nil {
		return nil, fmt.Errorf("list connected accounts: %w", err)
	}

	accounts := make([]*identity.Account, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, &identity.Account{
			ID:         row.ID,
			Subject:    identity.Subject(row.Subject),
			Name:       row.Name,
			PictureURL: derefString(row.PictureURL),
		})
	}

	return accounts, nil
}
