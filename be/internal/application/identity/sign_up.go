package identity

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// SignUpInput is what the Person typed, after the handler has checked it.
type SignUpInput struct {
	// AuthRequestID is empty when the Person opened the sign-in app directly.
	AuthRequestID string
	Name          string
	Email         string
	Password      string
}

// SignUp creates an unconfirmed Account and sends its Confirmation Link. An email that already has
// an Account gets a notice instead, and nothing is created.
type SignUp struct {
	uow     identity.UnitOfWork
	hasher  identity.PasswordHasher
	clock   clock.Clock
	mailer  identity.Mailer
	clients Clients
	issuer  string
}

func NewSignUp(
	uow identity.UnitOfWork,
	hasher identity.PasswordHasher,
	clock clock.Clock,
	mailer identity.Mailer,
	clients Clients,
	issuer string,
) *SignUp {
	return &SignUp{
		uow:     uow,
		hasher:  hasher,
		clock:   clock,
		mailer:  mailer,
		clients: clients,
		issuer:  issuer,
	}
}

func (u *SignUp) Execute(ctx context.Context, input SignUpInput) error {
	email := identity.NormalizeEmail(input.Email)

	client, hasClient, err := liveClient(ctx, u.clients, input.AuthRequestID)
	if err != nil {
		return err
	}

	existing, token, err := u.register(ctx, input, email, client, hasClient)
	if err != nil {
		return err
	}

	if existing != nil {
		return u.sendAccountExists(ctx, existing, client, hasClient, input.AuthRequestID)
	}

	err = u.mailer.SendConfirmation(ctx, identity.ConfirmationEmail{
		To:    email,
		Name:  input.Name,
		Link:  confirmationURL(u.issuer, token),
		Brand: brandOf(client, hasClient),
	})
	if err != nil {
		return fmt.Errorf("send confirmation: %w", err)
	}

	return nil
}

// register creates the Account and its first link in one transaction. When the email already has
// an Account it creates nothing and returns that Account; the password is hashed either way, so
// both answers take as long.
func (u *SignUp) register(
	ctx context.Context,
	input SignUpInput,
	email string,
	client ClientRef,
	hasClient bool,
) (*identity.Account, string, error) {
	tx, err := u.uow.Begin(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("begin sign-up: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	existing, err := tx.Accounts().FindByEmail(ctx, email)

	switch {
	case err == nil:
		if _, err := u.hasher.Hash(input.Password); err != nil {
			return nil, "", fmt.Errorf("hash password: %w", err)
		}

		return existing, "", nil

	case !errors.Is(err, identity.ErrAccountNotFound):
		return nil, "", fmt.Errorf("find account by email: %w", err)
	}

	hash, err := u.hasher.Hash(input.Password)
	if err != nil {
		return nil, "", fmt.Errorf("hash password: %w", err)
	}

	subject, err := identity.NewSubject()
	if err != nil {
		return nil, "", fmt.Errorf("new subject: %w", err)
	}

	account := identity.NewPasswordAccount(subject, input.Name, email, hash)

	if err := tx.CreatePasswordAccount(ctx, account); err != nil {
		return nil, "", fmt.Errorf("create password account: %w", err)
	}

	token, err := identity.NewToken()
	if err != nil {
		return nil, "", fmt.Errorf("new token: %w", err)
	}

	clientID, authRequestID := clientOrigin(client, hasClient, &input.AuthRequestID)
	link := identity.NewConfirmationLink(
		account.ID,
		clientID,
		authRequestID,
		identity.TokenHash(token),
		u.clock.Now(),
	)

	if err := tx.CreateConfirmationLink(ctx, link); err != nil {
		return nil, "", fmt.Errorf("create confirmation link: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, "", fmt.Errorf("commit sign-up: %w", err)
	}

	return nil, token, nil
}

// sendAccountExists tells the owner of the email about the Account, with links to sign in or to
// reset the password. The links carry the Auth Request only while it is live.
func (u *SignUp) sendAccountExists(
	ctx context.Context,
	existing *identity.Account,
	client ClientRef,
	hasClient bool,
	authRequestID string,
) error {
	query := ""
	if hasClient {
		query = "?" + url.Values{
			"auth_request_id": {authRequestID},
			"client_id":       {client.PublicID},
		}.Encode()
	}

	err := u.mailer.SendAccountExists(ctx, identity.AccountExistsEmail{
		To:                existing.Email,
		Name:              existing.Name,
		SignsInWithGoogle: existing.SignsInWithGoogle,
		SignInLink:        u.issuer + "/login" + query,
		ResetLink:         u.issuer + "/reset-password" + query,
		Brand:             brandOf(client, hasClient),
	})
	if err != nil {
		return fmt.Errorf("send account exists: %w", err)
	}

	return nil
}
