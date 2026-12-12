package identity

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// GetAccount returns a live Account.
type GetAccount struct {
	accounts identity.AccountReader
}

func NewGetAccount(accounts identity.AccountReader) *GetAccount {
	return &GetAccount{accounts: accounts}
}

func (u *GetAccount) Execute(ctx context.Context, accountID int64) (AccountView, error) {
	account, err := u.accounts.FindByID(ctx, accountID)
	if err != nil {
		return AccountView{}, fmt.Errorf("find account: %w", err)
	}

	return newAccountView(account), nil
}
