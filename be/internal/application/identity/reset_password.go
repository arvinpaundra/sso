package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ResetPasswordInput is the token from the Reset Link and the new password the Person typed.
type ResetPasswordInput struct {
	Token    string
	Password string
}

// ResetPasswordResult is the Account the password changed, and the Auth Request and Client the link
// came from, when it has them.
type ResetPasswordResult struct {
	AccountID     int64
	AuthRequestID *string
	ClientID      *int64
}

// ResetPassword changes an Account's password with a Reset Link, confirms its email, and ends the
// Account's other sign-ins. A link works once.
type ResetPassword struct {
	uow    identity.UnitOfWork
	hasher identity.PasswordHasher
	clock  clock.Clock
}

func NewResetPassword(uow identity.UnitOfWork, hasher identity.PasswordHasher, clock clock.Clock) *ResetPassword {
	return &ResetPassword{
		uow:    uow,
		hasher: hasher,
		clock:  clock,
	}
}

// Execute does everything in one transaction, so a failure leaves the password, the sign-in failures,
// the links and the sessions as they were. A token that is unknown, used, revoked or expired returns
// identity.ErrResetLinkExpired.
func (u *ResetPassword) Execute(ctx context.Context, input ResetPasswordInput) (ResetPasswordResult, error) {
	now := u.clock.Now()

	// The hash is made before the transaction starts, so the row locks are not held while it runs.
	hash, err := u.hasher.Hash(input.Password)
	if err != nil {
		return ResetPasswordResult{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return ResetPasswordResult{}, fmt.Errorf("begin password reset: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tokenHash := identity.TokenHash(input.Token)

	// The Account is locked before the link, the order that a send for the same Account uses too.
	found, err := tx.Resets().FindByTokenHash(ctx, tokenHash)
	if errors.Is(err, identity.ErrResetLinkNotFound) {
		return ResetPasswordResult{}, identity.ErrResetLinkExpired
	}
	if err != nil {
		return ResetPasswordResult{}, fmt.Errorf("find reset link: %w", err)
	}

	account, err := tx.LockAccountByID(ctx, found.AccountID)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return ResetPasswordResult{}, identity.ErrResetLinkExpired
	}
	if err != nil {
		return ResetPasswordResult{}, fmt.Errorf("lock account of reset link: %w", err)
	}

	link, err := tx.Resets().LockByTokenHash(ctx, tokenHash)
	if errors.Is(err, identity.ErrResetLinkNotFound) {
		return ResetPasswordResult{}, identity.ErrResetLinkExpired
	}
	if err != nil {
		return ResetPasswordResult{}, fmt.Errorf("lock reset link: %w", err)
	}

	if err := link.Use(now); err != nil {
		return ResetPasswordResult{}, err
	}

	account.ChangePassword(hash, now)

	if err := tx.ChangePassword(ctx, account); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("change password: %w", err)
	}

	if err := tx.MarkResetLinkUsed(ctx, link); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("mark reset link used: %w", err)
	}

	if err := tx.ClearSignInFailures(ctx, account.Email, now); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("clear sign-in failures: %w", err)
	}

	if err := tx.RevokeConfirmationLinks(ctx, account.ID, now); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("revoke confirmation links: %w", err)
	}

	if err := tx.EndSessions(ctx, account.ID, now); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("end sessions: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ResetPasswordResult{}, fmt.Errorf("commit password reset: %w", err)
	}

	return ResetPasswordResult{
		AccountID:     account.ID,
		AuthRequestID: link.AuthRequestID,
		ClientID:      link.ClientID,
	}, nil
}
