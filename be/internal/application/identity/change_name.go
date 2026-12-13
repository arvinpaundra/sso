package identity

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ChangeNameInput is the name the signed-in Person typed, and the Account of their SSO Session.
type ChangeNameInput struct {
	AccountID int64
	Name      string
}

// ChangeName changes the name of an Account. Only the name changes: the email and the name Google
// sent stay as they are.
type ChangeName struct {
	uow identity.UnitOfWork
}

func NewChangeName(uow identity.UnitOfWork) *ChangeName {
	return &ChangeName{uow: uow}
}

// Execute returns identity.ErrInvalidName for a name that is blank or too long, and
// identity.ErrAccountNotFound for an Account that is gone. Neither changes anything.
func (u *ChangeName) Execute(ctx context.Context, input ChangeNameInput) (AccountView, error) {
	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return AccountView{}, fmt.Errorf("begin name change: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	account, err := tx.LockAccountByID(ctx, input.AccountID)
	if err != nil {
		return AccountView{}, fmt.Errorf("lock account: %w", err)
	}

	if err := account.ChangeName(input.Name); err != nil {
		return AccountView{}, err
	}

	if err := tx.ChangeName(ctx, account); err != nil {
		return AccountView{}, fmt.Errorf("save name: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AccountView{}, fmt.Errorf("commit name change: %w", err)
	}

	return newAccountView(account), nil
}
