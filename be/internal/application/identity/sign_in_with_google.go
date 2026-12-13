package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	if !profile.EmailVerified {
		return AccountView{}, identity.ErrEmailNotVerified
	}

	now := u.clock.Now()

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return AccountView{}, fmt.Errorf("begin google sign-in: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var account *identity.Account

	account, err = tx.Accounts().FindByIdentity(ctx, identity.ProviderGoogle, profile.Subject)

	switch {
	case err == nil:
		account.RefreshProfile(profile.Name, profile.Email, profile.PictureURL)

		if err := tx.UpdateProfile(ctx, account); err != nil {
			return AccountView{}, fmt.Errorf("update google profile: %w", err)
		}

	case errors.Is(err, identity.ErrAccountNotFound):
		account, err = u.createAccount(ctx, tx, profile, now)
		if err != nil {
			return AccountView{}, err
		}

	default:
		return AccountView{}, fmt.Errorf("find google identity: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AccountView{}, fmt.Errorf("commit google sign-in: %w", err)
	}

	return newAccountView(account), nil
}

// createAccount creates the Account and Identity of a first Google login. It refuses an email
// that belongs to a password Account, since Accounts are never joined by email.
func (u *SignInWithGoogle) createAccount(
	ctx context.Context,
	tx identity.Tx,
	profile GoogleProfile,
	now time.Time,
) (*identity.Account, error) {
	email := identity.NormalizeEmail(profile.Email)

	_, err := tx.Accounts().FindByPasswordEmail(ctx, email)
	if err == nil {
		return nil, identity.ErrEmailHasPasswordAccount
	}
	if !errors.Is(err, identity.ErrAccountNotFound) {
		return nil, fmt.Errorf("find password account: %w", err)
	}

	subject, err := identity.NewSubject()
	if err != nil {
		return nil, fmt.Errorf("new subject: %w", err)
	}

	account := identity.NewGoogleAccount(subject, profile.Name, email, profile.PictureURL, now)

	if err := tx.CreateGoogleAccount(ctx, account, profile.Subject); err != nil {
		return nil, fmt.Errorf("create google account: %w", err)
	}

	return account, nil
}
