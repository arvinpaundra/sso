package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// SendResetLinkInput is the email the Person typed, and the Auth Request they may be on.
type SendResetLinkInput struct {
	AuthRequestID string
	Email         string
}

// SendResetLink sends a Reset Link to the Account of an email, or a notice when the Account signs in
// with Google. At most one email goes out per ResendInterval. An email with no Account gets nothing,
// and the caller answers the same either way, so the answer cannot tell which emails have one.
type SendResetLink struct {
	uow     identity.UnitOfWork
	clock   clock.Clock
	mailer  identity.Mailer
	clients Clients
	issuer  string
}

func NewSendResetLink(
	uow identity.UnitOfWork,
	clock clock.Clock,
	mailer identity.Mailer,
	clients Clients,
	issuer string,
) *SendResetLink {
	return &SendResetLink{
		uow:     uow,
		clock:   clock,
		mailer:  mailer,
		clients: clients,
		issuer:  issuer,
	}
}

// dueEmail is the email one request owes. It is decided in the transaction and sent after the commit.
// At most one of its fields is set.
type dueEmail struct {
	password *identity.PasswordResetEmail
	google   *identity.GoogleAccountEmail
}

func (u *SendResetLink) Execute(ctx context.Context, input SendResetLinkInput) error {
	due, err := u.issue(ctx, input)
	if err != nil {
		return err
	}

	if due.password != nil {
		if err := u.mailer.SendPasswordReset(ctx, *due.password); err != nil {
			return fmt.Errorf("send password reset: %w", err)
		}
	}

	if due.google != nil {
		if err := u.mailer.SendGoogleAccount(ctx, *due.google); err != nil {
			return fmt.Errorf("send google account: %w", err)
		}
	}

	return nil
}

// issue stores the new row in one transaction and returns the email it owes. The Account is locked
// first, so two requests for one email cannot both pass the interval check.
func (u *SendResetLink) issue(ctx context.Context, input SendResetLinkInput) (dueEmail, error) {
	email := identity.NormalizeEmail(input.Email)
	now := u.clock.Now()

	client, hasClient, err := liveClient(ctx, u.clients, input.AuthRequestID)
	if err != nil {
		return dueEmail{}, err
	}

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return dueEmail{}, fmt.Errorf("begin reset link: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	account, err := tx.LockAccountByEmail(ctx, email)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return dueEmail{}, nil
	}
	if err != nil {
		return dueEmail{}, fmt.Errorf("lock account by email: %w", err)
	}

	newest, err := tx.Resets().Newest(ctx, account.ID)
	switch {
	case errors.Is(err, identity.ErrResetLinkNotFound):
		newest = nil

	case err != nil:
		return dueEmail{}, fmt.Errorf("find newest reset link: %w", err)
	}

	if !identity.CanSendResetLink(newest, now) {
		return dueEmail{}, nil
	}

	if !account.HasPassword() {
		return u.googleNotice(ctx, tx, account, client, hasClient, input.AuthRequestID, now)
	}

	return u.passwordLink(ctx, tx, account, client, hasClient, input.AuthRequestID, now)
}

// passwordLink revokes the Account's earlier links, stores a new one and returns its email.
func (u *SendResetLink) passwordLink(
	ctx context.Context,
	tx identity.Tx,
	account *identity.Account,
	client ClientRef,
	hasClient bool,
	authRequestID string,
	now time.Time,
) (dueEmail, error) {
	token, err := identity.NewToken()
	if err != nil {
		return dueEmail{}, fmt.Errorf("new token: %w", err)
	}

	clientID, origin := clientOrigin(client, hasClient, &authRequestID)
	link := identity.NewResetLink(account.ID, clientID, origin, identity.TokenHash(token), now)

	if err := tx.RevokeResetLinks(ctx, account.ID, now); err != nil {
		return dueEmail{}, fmt.Errorf("revoke earlier reset links: %w", err)
	}

	if err := tx.CreateResetLink(ctx, link); err != nil {
		return dueEmail{}, fmt.Errorf("create reset link: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return dueEmail{}, fmt.Errorf("commit reset link: %w", err)
	}

	return dueEmail{
		password: &identity.PasswordResetEmail{
			To:    account.Email,
			Name:  account.Name,
			Link:  resetURL(u.issuer, token, client, hasClient, authRequestID),
			Brand: brandOf(client, hasClient),
		},
	}, nil
}

// googleNotice records the request for an Account with no password, and returns the email that
// points it to Google's sign-in.
func (u *SendResetLink) googleNotice(
	ctx context.Context,
	tx identity.Tx,
	account *identity.Account,
	client ClientRef,
	hasClient bool,
	authRequestID string,
	now time.Time,
) (dueEmail, error) {
	notice := identity.NewGoogleNotice(account.ID, now)

	if err := tx.CreateResetLink(ctx, notice); err != nil {
		return dueEmail{}, fmt.Errorf("create google notice: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return dueEmail{}, fmt.Errorf("commit google notice: %w", err)
	}

	return dueEmail{
		google: &identity.GoogleAccountEmail{
			To:         account.Email,
			Name:       account.Name,
			SignInLink: u.issuer + "/login" + clientQuery(client, hasClient, authRequestID),
			Brand:      brandOf(client, hasClient),
		},
	}, nil
}

// resetURL is the link in the reset email: the sign-in app's page for a new password, with the token in
// the fragment so that it never reaches a server log.
func resetURL(issuer, token string, client ClientRef, hasClient bool, authRequestID string) string {
	return issuer + "/new-password" + clientQuery(client, hasClient, authRequestID) + "#" + token
}
