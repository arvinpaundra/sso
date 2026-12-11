// Package identity holds the identity use cases.
package identity

import (
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// AccountView is what other layers see of an Account.
type AccountView struct {
	ID         int64
	Subject    string
	Name       string
	Email      string
	PictureURL string
}

func newAccountView(account *identity.Account) AccountView {
	return AccountView{
		ID:         account.ID,
		Subject:    string(account.Subject),
		Name:       account.Name,
		Email:      account.Email,
		PictureURL: account.PictureURL,
	}
}
