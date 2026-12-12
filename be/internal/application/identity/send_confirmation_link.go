package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// SendConfirmationLinkInput is the email the Person typed, and the Auth Request they may be on.
type SendConfirmationLinkInput struct {
	AuthRequestID string
	Email         string
}

// SendConfirmationLink sends a new Confirmation Link to an unconfirmed password Account, at most
// once per ResendInterval. The earlier links stop working. An email with no such Account gets no
// email and no error, so the answer cannot tell which emails have one.
type SendConfirmationLink struct {
	uow     identity.UnitOfWork
	clock   clock.Clock
	mailer  identity.Mailer
	clients Clients
	issuer  string
}

func NewSendConfirmationLink(
	uow identity.UnitOfWork,
	clock clock.Clock,
	mailer identity.Mailer,
	clients Clients,
	issuer string,
) *SendConfirmationLink {
	return &SendConfirmationLink{
		uow:     uow,
		clock:   clock,
		mailer:  mailer,
		clients: clients,
		issuer:  issuer,
	}
}

func (u *SendConfirmationLink) Execute(ctx context.Context, input SendConfirmationLinkInput) error {
	due, err := u.issue(ctx, input)
	if err != nil {
		return err
	}

	if due == nil {
		return nil
	}

	if err := u.mailer.SendConfirmation(ctx, *due); err != nil {
		return fmt.Errorf("send confirmation: %w", err)
	}

	return nil
}

// issue stores the new link in one transaction and returns the email for it. It returns nil when
// no email is due.
func (u *SendConfirmationLink) issue(
	ctx context.Context,
	input SendConfirmationLinkInput,
) (*identity.ConfirmationEmail, error) {
	email := identity.NormalizeEmail(input.Email)

	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin new confirmation link: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	account, err := tx.Accounts().FindByPasswordEmail(ctx, email)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find password account: %w", err)
	}

	if account.HasConfirmedEmail() {
		return nil, nil
	}

	now := u.clock.Now()

	newest, err := tx.Links().Newest(ctx, account.ID)
	switch {
	case errors.Is(err, identity.ErrConfirmationLinkNotFound):
		newest = nil

	case err != nil:
		return nil, fmt.Errorf("find newest confirmation link: %w", err)
	}

	if !identity.CanSendNewLink(newest, now) {
		return nil, nil
	}

	client, hasClient, authRequestID, err := u.origin(ctx, input.AuthRequestID, newest)
	if err != nil {
		return nil, err
	}

	token, err := identity.NewToken()
	if err != nil {
		return nil, fmt.Errorf("new token: %w", err)
	}

	clientID, origin := clientOrigin(client, hasClient, authRequestID)
	link := identity.NewConfirmationLink(account.ID, clientID, origin, identity.TokenHash(token), now)

	if err := tx.RevokeConfirmationLinks(ctx, account.ID, now); err != nil {
		return nil, fmt.Errorf("revoke earlier links: %w", err)
	}

	if err := tx.CreateConfirmationLink(ctx, link); err != nil {
		return nil, fmt.Errorf("create confirmation link: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit new confirmation link: %w", err)
	}

	return &identity.ConfirmationEmail{
		To:    account.Email,
		Name:  account.Name,
		Link:  confirmationURL(u.issuer, token),
		Brand: brandOf(client, hasClient),
	}, nil
}

// origin returns the Client and Auth Request the new link keeps: the given Auth Request's when it
// is live, otherwise the newest link's. The Auth Request is nil when the newest link had none.
func (u *SendConfirmationLink) origin(
	ctx context.Context,
	authRequestID string,
	newest *identity.ConfirmationLink,
) (ClientRef, bool, *string, error) {
	client, hasClient, err := liveClient(ctx, u.clients, authRequestID)
	if err != nil {
		return ClientRef{}, false, nil, err
	}

	if hasClient {
		return client, true, &authRequestID, nil
	}

	if newest == nil || newest.ClientID == nil {
		return ClientRef{}, false, nil, nil
	}

	client, err = u.clients.ByID(ctx, *newest.ClientID)
	if err != nil {
		return ClientRef{}, false, nil, fmt.Errorf("find client of newest link: %w", err)
	}

	return client, true, newest.AuthRequestID, nil
}
