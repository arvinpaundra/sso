package identity

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// GoogleProfile is what Google's ID token says about the Person.
type GoogleProfile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	PictureURL    string
}

// SignInWithGoogle finds or creates the Account of a Google login, never joining by email.
type SignInWithGoogle struct {
	uow   identity.UnitOfWork
	clock clock.Clock
}

func NewSignInWithGoogle(uow identity.UnitOfWork, clock clock.Clock) *SignInWithGoogle {
	return &SignInWithGoogle{
		uow:   uow,
		clock: clock,
	}
}

func (u *SignInWithGoogle) Execute(ctx context.Context, profile GoogleProfile) (AccountView, error) {
	return AccountView{}, errors.New("not implemented: FR1-T1")
}
