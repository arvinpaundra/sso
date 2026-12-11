package identity

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// SignInWithPasswordInput is what the Person typed.
type SignInWithPasswordInput struct {
	Email    string
	Password string
}

// SignInWithPassword checks an email and password, and refuses it while the email is locked out.
type SignInWithPassword struct {
	accounts identity.AccountReader
	failures identity.SignInFailureStore
	hasher   identity.PasswordHasher
	clock    clock.Clock
}

func NewSignInWithPassword(
	accounts identity.AccountReader,
	failures identity.SignInFailureStore,
	hasher identity.PasswordHasher,
	clock clock.Clock,
) *SignInWithPassword {
	return &SignInWithPassword{
		accounts: accounts,
		failures: failures,
		hasher:   hasher,
		clock:    clock,
	}
}

func (u *SignInWithPassword) Execute(ctx context.Context, input SignInWithPasswordInput) (AccountView, error) {
	return AccountView{}, errors.New("not implemented: FR1-T1")
}
