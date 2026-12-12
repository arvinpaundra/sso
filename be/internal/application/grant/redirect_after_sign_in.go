package grant

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

// RedirectAfterSignInInput is where a Person came from when they signed in with a new SSO Session.
type RedirectAfterSignInInput struct {
	// AuthRequestID is nil when the Person did not start from an Auth Request.
	AuthRequestID *string
	// ClientID is nil when the Person did not start from a Client.
	ClientID  *int64
	AccountID int64
	SessionID int64
}

// RedirectAfterSignIn returns where the browser goes once a Person has signed in. It completes the Auth
// Request while it is still pending, so the provider can issue its code. Otherwise it sends the Person to
// the Client's initiate login URI, which signs them in again, and without one to the home page.
type RedirectAfterSignIn struct {
	completeAuthRequest *CompleteAuthRequest
	getClient           *appclient.GetClient
	callbackURL         func(authRequestID string) string
	issuer              string
}

func NewRedirectAfterSignIn(
	completeAuthRequest *CompleteAuthRequest,
	getClient *appclient.GetClient,
	callbackURL func(authRequestID string) string,
	issuer string,
) *RedirectAfterSignIn {
	return &RedirectAfterSignIn{
		completeAuthRequest: completeAuthRequest,
		getClient:           getClient,
		callbackURL:         callbackURL,
		issuer:              issuer,
	}
}

func (u *RedirectAfterSignIn) Execute(ctx context.Context, input RedirectAfterSignInInput) (string, error) {
	if input.AuthRequestID != nil {
		err := u.completeAuthRequest.Execute(ctx, CompleteAuthRequestInput{
			AuthRequestID: *input.AuthRequestID,
			AccountID:     input.AccountID,
			SessionID:     input.SessionID,
		})

		switch {
		case err == nil:
			return u.callbackURL(*input.AuthRequestID), nil

		case !errors.Is(err, grant.ErrAuthRequestNotFound):
			return "", err
		}
	}

	if input.ClientID == nil {
		return "/", nil
	}

	found, err := u.getClient.Execute(ctx, *input.ClientID)
	if errors.Is(err, client.ErrClientNotFound) {
		return "/", nil
	}
	if err != nil {
		return "", fmt.Errorf("get client: %w", err)
	}

	if found.InitiateLoginURI == "" {
		return "/", nil
	}

	return u.initiateLoginURL(found.InitiateLoginURI)
}

// initiateLoginURL adds iss, the issuer, to the Client's initiate login URI and keeps its query.
func (u *RedirectAfterSignIn) initiateLoginURL(raw string) (string, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse initiate login uri: %w", err)
	}

	query := target.Query()
	query.Set("iss", u.issuer)
	target.RawQuery = query.Encode()

	return target.String(), nil
}
