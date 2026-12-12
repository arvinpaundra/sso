package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// CheckResetLink tells whose Reset Link a token is, without using the link up.
type CheckResetLink struct {
	uow   identity.UnitOfWork
	clock clock.Clock
}

func NewCheckResetLink(uow identity.UnitOfWork, clock clock.Clock) *CheckResetLink {
	return &CheckResetLink{
		uow:   uow,
		clock: clock,
	}
}

// Execute returns the email of the Account the link changes. A token that is unknown, used, revoked or
// past its lifetime returns identity.ErrResetLinkExpired, and nothing else is told.
func (u *CheckResetLink) Execute(ctx context.Context, token string) (string, error) {
	now := u.clock.Now()

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin reset link check: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	link, err := tx.Resets().FindByTokenHash(ctx, identity.TokenHash(token))
	if errors.Is(err, identity.ErrResetLinkNotFound) {
		return "", identity.ErrResetLinkExpired
	}
	if err != nil {
		return "", fmt.Errorf("find reset link: %w", err)
	}

	if !link.LiveAt(now) {
		return "", identity.ErrResetLinkExpired
	}

	account, err := tx.Accounts().FindByID(ctx, link.AccountID)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return "", identity.ErrResetLinkExpired
	}
	if err != nil {
		return "", fmt.Errorf("find account of reset link: %w", err)
	}

	return account.Email, nil
}
