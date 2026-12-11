package identity

import (
	"context"
	"errors"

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
	return AccountView{}, errors.New("not implemented: FR1-T1")
}
