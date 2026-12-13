package identity

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

type LookUpAccountsInput struct {
	ClientID int64 // the Client's database ID
	Subjects []string
}

// ConnectedAccountView is what a Client may see of an Account linked to it. It has no email on purpose.
type ConnectedAccountView struct {
	Subject    string
	Name       string
	PictureURL string
}

// LookUpAccounts returns the current details of the Accounts linked to a Client, among the Subjects it asks
// for. Any other Subject, malformed ones included, is left out without a reason.
type LookUpAccounts struct {
	accounts identity.ConnectedAccountReader
}

func NewLookUpAccounts(accounts identity.ConnectedAccountReader) *LookUpAccounts {
	return &LookUpAccounts{accounts: accounts}
}

func (u *LookUpAccounts) Execute(_ context.Context, _ LookUpAccountsInput) ([]ConnectedAccountView, error) {
	return nil, errors.New("not implemented: FR8-T1")
}
