package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// dummyPassword is hashed once so that an unknown email costs the same time as a known one.
const dummyPassword = "no account has this password"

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

	dummyOnce sync.Once
	dummy     string
	dummyErr  error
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
	email := identity.NormalizeEmail(input.Email)
	now := u.clock.Now()

	// Five failures unlock after one LockoutWindow, so the failures that can still lock the
	// email all lie within two windows before now.
	failures, err := u.failures.ListSince(ctx, email, now.Add(-2*identity.LockoutWindow))
	if err != nil {
		return AccountView{}, fmt.Errorf("list sign-in failures: %w", err)
	}

	if now.Before(identity.LockedUntil(failures)) {
		return AccountView{}, identity.ErrLocked
	}

	account, err := u.accounts.FindByPasswordEmail(ctx, email)
	if err != nil && !errors.Is(err, identity.ErrAccountNotFound) {
		return AccountView{}, fmt.Errorf("find password account: %w", err)
	}

	matches, err := u.matches(account, input.Password)
	if err != nil {
		return AccountView{}, err
	}

	if !matches {
		if err := u.failures.Record(ctx, email, now); err != nil {
			return AccountView{}, fmt.Errorf("record sign-in failure: %w", err)
		}

		return AccountView{}, identity.ErrBadCredentials
	}

	if !account.HasConfirmedEmail() {
		return AccountView{}, identity.ErrEmailNotConfirmed
	}

	return newAccountView(account), nil
}

// matches checks the password against the Account's hash. Without an Account the password is
// still checked, against the dummy hash, and never matches.
func (u *SignInWithPassword) matches(account *identity.Account, password string) (bool, error) {
	if account == nil {
		hash, err := u.dummyHash()
		if err != nil {
			return false, err
		}

		if _, err := u.hasher.Verify(hash, password); err != nil {
			return false, fmt.Errorf("verify dummy password: %w", err)
		}

		return false, nil
	}

	ok, err := u.hasher.Verify(account.PasswordHash, password)
	if err != nil {
		return false, fmt.Errorf("verify password: %w", err)
	}

	return ok, nil
}

// dummyHash hashes dummyPassword on first use, so the cost is paid once and only when needed.
func (u *SignInWithPassword) dummyHash() (string, error) {
	u.dummyOnce.Do(func() {
		u.dummy, u.dummyErr = u.hasher.Hash(dummyPassword)
	})

	if u.dummyErr != nil {
		return "", fmt.Errorf("hash dummy password: %w", u.dummyErr)
	}

	return u.dummy, nil
}
