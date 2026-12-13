package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ConfirmedEmail is what a used Confirmation Link leads to: the Account now signed in, and the
// Auth Request and Client the link came from, when it has them.
type ConfirmedEmail struct {
	AccountID     int64
	Email         string
	AuthRequestID *string
	ClientID      *int64
}

// ConfirmEmail confirms an Account's email with its Confirmation Link. A link works once.
type ConfirmEmail struct {
	uow   identity.UnitOfWork
	clock clock.Clock
}

func NewConfirmEmail(uow identity.UnitOfWork, clock clock.Clock) *ConfirmEmail {
	return &ConfirmEmail{
		uow:   uow,
		clock: clock,
	}
}

// Execute returns identity.ErrConfirmationLinkExpired for a token that is unknown, used, revoked or
// past its lifetime. The result still carries the Account's email when the link is known, so the
// caller can say whose link it was.
func (u *ConfirmEmail) Execute(ctx context.Context, token string) (ConfirmedEmail, error) {
	now := u.clock.Now()

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return ConfirmedEmail{}, fmt.Errorf("begin email confirmation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	link, err := tx.Links().FindByTokenHash(ctx, identity.TokenHash(token))
	if errors.Is(err, identity.ErrConfirmationLinkNotFound) {
		return ConfirmedEmail{}, identity.ErrConfirmationLinkExpired
	}
	if err != nil {
		return ConfirmedEmail{}, fmt.Errorf("find confirmation link: %w", err)
	}

	// An Account that was deleted leaves its links behind, and those answer as expired, with no email.
	account, err := tx.Accounts().FindByID(ctx, link.AccountID)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return ConfirmedEmail{}, identity.ErrConfirmationLinkExpired
	}
	if err != nil {
		return ConfirmedEmail{}, fmt.Errorf("find account of link: %w", err)
	}

	if err := link.Use(now); err != nil {
		return ConfirmedEmail{Email: account.Email}, err
	}

	account.ConfirmEmail(now)

	if err := tx.MarkConfirmationLinkUsed(ctx, link); err != nil {
		return ConfirmedEmail{}, fmt.Errorf("mark link used: %w", err)
	}

	if err := tx.ConfirmAccount(ctx, account); err != nil {
		return ConfirmedEmail{}, fmt.Errorf("confirm account: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ConfirmedEmail{}, fmt.Errorf("commit email confirmation: %w", err)
	}

	return ConfirmedEmail{
		AccountID:     account.ID,
		Email:         account.Email,
		AuthRequestID: link.AuthRequestID,
		ClientID:      link.ClientID,
	}, nil
}
