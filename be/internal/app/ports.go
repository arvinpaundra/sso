package app

import (
	"context"
	"errors"
	"fmt"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/domain/session"
	infragoogle "github.com/arvinpaundra/sso/internal/infrastructure/google"
)

// clientsPort gives the grant context what it needs of the client context.
type clientsPort struct {
	clients      client.ClientReader
	authenticate *appclient.AuthenticateClient
}

func (p clientsPort) FindClient(ctx context.Context, clientID string) (grant.ClientInfo, error) {
	found, err := p.clients.FindByClientID(ctx, clientID)
	if errors.Is(err, client.ErrClientNotFound) {
		return grant.ClientInfo{}, grant.ErrClientNotFound
	}
	if err != nil {
		return grant.ClientInfo{}, err
	}

	return grant.ClientInfo{
		ID:           found.ID,
		ClientID:     found.ClientID,
		RedirectURIs: found.RedirectURIs,
	}, nil
}

func (p clientsPort) AuthenticateClient(ctx context.Context, clientID, secret string) error {
	_, err := p.authenticate.Execute(ctx, appclient.AuthenticateClientInput{
		ClientID: clientID,
		Secret:   secret,
	})

	switch {
	case errors.Is(err, client.ErrClientNotFound):
		return grant.ErrClientNotFound
	case errors.Is(err, client.ErrBadClientSecret):
		return grant.ErrBadClientSecret
	}

	return err
}

// accountsPort gives the grant context what tokens say about the Person.
type accountsPort struct {
	getAccount *appidentity.GetAccount
}

func (p accountsPort) Profile(ctx context.Context, accountID int64) (grant.AccountProfile, error) {
	account, err := p.getAccount.Execute(ctx, accountID)
	if errors.Is(err, identity.ErrAccountNotFound) {
		return grant.AccountProfile{}, grant.ErrAccountNotFound
	}
	if err != nil {
		return grant.AccountProfile{}, err
	}

	return grant.AccountProfile{
		Subject:    account.Subject,
		Name:       account.Name,
		Email:      account.Email,
		PictureURL: account.PictureURL,
	}, nil
}

// signInsPort records a Client sign-in in the session and client contexts.
type signInsPort struct {
	recordClientSignIn  *appsession.RecordClientSignIn
	recordSessionClient *appsession.RecordSessionClient
	recordConnection    *appclient.RecordConnection
}

func (p signInsPort) RecordClientSignIn(ctx context.Context, sessionID, accountID, clientID int64) error {
	if err := p.recordClientSignIn.Execute(ctx, sessionID); err != nil {
		return fmt.Errorf("record client sign-in: %w", err)
	}

	if err := p.recordSessionClient.Execute(ctx, sessionID, clientID); err != nil {
		return fmt.Errorf("record session client: %w", err)
	}

	err := p.recordConnection.Execute(ctx, appclient.RecordConnectionInput{
		AccountID: accountID,
		ClientID:  clientID,
	})
	if err != nil {
		return fmt.Errorf("record connection: %w", err)
	}

	return nil
}

// sessionsPort gives the grant context the sid of an SSO Session.
type sessionsPort struct {
	sessions session.SessionReader
}

func (p sessionsPort) SID(ctx context.Context, sessionID int64) (string, error) {
	found, err := p.sessions.FindByID(ctx, sessionID)
	if err != nil {
		return "", err
	}

	return found.SID, nil
}

// identityClientsPort gives the identity context the Client of an Auth Request and the brand of a Client.
type identityClientsPort struct {
	getAuthRequest *appgrant.GetAuthRequest
	getClient      *appclient.GetClient
}

func (p identityClientsPort) OfAuthRequest(ctx context.Context, authRequestID string) (appidentity.ClientRef, error) {
	request, err := p.getAuthRequest.Execute(ctx, authRequestID)
	if errors.Is(err, grant.ErrAuthRequestNotFound) {
		return appidentity.ClientRef{}, appidentity.ErrAuthRequestNotLive
	}
	if err != nil {
		return appidentity.ClientRef{}, fmt.Errorf("get auth request: %w", err)
	}

	return p.ByID(ctx, request.ClientID)
}

func (p identityClientsPort) ByID(ctx context.Context, id int64) (appidentity.ClientRef, error) {
	found, err := p.getClient.Execute(ctx, id)
	if err != nil {
		return appidentity.ClientRef{}, fmt.Errorf("get client: %w", err)
	}

	return appidentity.ClientRef{
		ID:       found.ID,
		PublicID: found.ClientID,
		Brand: identity.Brand{
			Name:    found.Name,
			LogoURL: found.LogoURL,
		},
	}, nil
}

// googleAdapter gives the Google handlers the Person's profile in the identity context's words.
type googleAdapter struct {
	client *infragoogle.Client
}

func (a googleAdapter) AuthCodeURL(state, redirectURI string) string {
	return a.client.AuthCodeURL(state, redirectURI)
}

func (a googleAdapter) Exchange(ctx context.Context, code, redirectURI string) (appidentity.GoogleProfile, error) {
	profile, err := a.client.Exchange(ctx, code, redirectURI)
	if err != nil {
		return appidentity.GoogleProfile{}, err
	}

	return appidentity.GoogleProfile{
		Subject:       profile.Subject,
		Email:         profile.Email,
		EmailVerified: profile.EmailVerified,
		Name:          profile.Name,
		PictureURL:    profile.PictureURL,
	}, nil
}
