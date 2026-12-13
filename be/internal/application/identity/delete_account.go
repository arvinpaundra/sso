package identity

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// DeleteAccountInput is the Account to delete.
type DeleteAccountInput struct {
	AccountID int64
}

// DeleteAccount deletes an Account: its sign-ins end, the Clients it is linked to are told, and the
// Account stops being found while its Subject and rows stay. Everything runs in one transaction.
type DeleteAccount struct {
	uow   identity.UnitOfWork
	clock clock.Clock
}

func NewDeleteAccount(uow identity.UnitOfWork, clock clock.Clock) *DeleteAccount {
	return &DeleteAccount{
		uow:   uow,
		clock: clock,
	}
}

// Execute returns identity.ErrAccountNotFound when the Account is already deleted. A failure at any step
// rolls back all of them, so the Account stays as it was.
func (u *DeleteAccount) Execute(ctx context.Context, input DeleteAccountInput) error {
	now := u.clock.Now()

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account deletion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Each step reads what the steps before it leave, so the order matters: the notices are owed to the
	// Connections that are still live, and the email is read before the Account is blanked.
	account, err := tx.LockAccountByID(ctx, input.AccountID)
	if err != nil {
		return fmt.Errorf("lock account: %w", err)
	}

	if err := tx.EndSessions(ctx, account.ID, now); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}

	if err := tx.OweAccountDeletedNotices(ctx, account.ID, now); err != nil {
		return fmt.Errorf("owe account deleted notices: %w", err)
	}

	if err := tx.RevokeConnections(ctx, account.ID, now); err != nil {
		return fmt.Errorf("revoke connections: %w", err)
	}

	if err := tx.RevokeAuthRequests(ctx, account.ID, now); err != nil {
		return fmt.Errorf("revoke auth requests: %w", err)
	}

	if err := tx.RevokeConfirmationLinks(ctx, account.ID, now); err != nil {
		return fmt.Errorf("revoke confirmation links: %w", err)
	}

	if err := tx.RevokeResetLinks(ctx, account.ID, now); err != nil {
		return fmt.Errorf("revoke reset links: %w", err)
	}

	if err := tx.ForgetEmail(ctx, account.ID, account.Email, now); err != nil {
		return fmt.Errorf("forget email: %w", err)
	}

	if err := tx.DeleteIdentities(ctx, account.ID, now); err != nil {
		return fmt.Errorf("delete identities: %w", err)
	}

	account.Delete(now)

	if err := tx.DeleteAccount(ctx, account); err != nil {
		return fmt.Errorf("delete account: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit account deletion: %w", err)
	}

	return nil
}
