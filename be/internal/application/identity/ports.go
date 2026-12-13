package identity

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ErrAuthRequestNotLive means the Auth Request is unknown, expired or already done.
var ErrAuthRequestNotLive = errors.New("auth request is not live")

// ClientRef is the Client a sign-up or a new link started from, in the identity context's words.
type ClientRef struct {
	// ID is the Client's database ID, which a Confirmation Link stores.
	ID int64
	// PublicID is the client_id that sign-in links carry.
	PublicID string
	Brand    identity.Brand
}

// Clients gives the identity use cases what they need of the grant and client contexts.
type Clients interface {
	// OfAuthRequest returns the Client of a pending Auth Request, or ErrAuthRequestNotLive.
	OfAuthRequest(ctx context.Context, authRequestID string) (ClientRef, error)
	// ByID returns the Client with the given database ID.
	ByID(ctx context.Context, id int64) (ClientRef, error)
}

// liveClient returns the Client of an Auth Request that is still pending. The bool is false when
// there is no such request: an empty, unknown or expired ID all mean the Person did not start
// from a Client.
func liveClient(ctx context.Context, clients Clients, authRequestID string) (ClientRef, bool, error) {
	if authRequestID == "" {
		return ClientRef{}, false, nil
	}

	found, err := clients.OfAuthRequest(ctx, authRequestID)
	if errors.Is(err, ErrAuthRequestNotLive) {
		return ClientRef{}, false, nil
	}
	if err != nil {
		return ClientRef{}, false, fmt.Errorf("find auth request: %w", err)
	}

	return found, true, nil
}

// clientOrigin returns what a Confirmation Link stores of the Client and Auth Request it came
// from. Without a Client both are nil.
func clientOrigin(client ClientRef, hasClient bool, authRequestID *string) (*int64, *string) {
	if !hasClient {
		return nil, nil
	}

	clientID := client.ID

	return &clientID, authRequestID
}

// brandOf is the brand an email carries: the Client's, or none without a Client.
func brandOf(client ClientRef, hasClient bool) identity.Brand {
	if !hasClient {
		return identity.Brand{}
	}

	return client.Brand
}

// clientQuery is the query that carries the Auth Request and the Client into a link in an email. Without
// a live Client there is nothing to carry, so the query is empty.
func clientQuery(client ClientRef, hasClient bool, authRequestID string) string {
	if !hasClient {
		return ""
	}

	return "?" + url.Values{
		"auth_request_id": {authRequestID},
		"client_id":       {client.PublicID},
	}.Encode()
}

// confirmationURL is the link in the confirmation email: the sign-in app's page, with the token in
// the fragment so that it never reaches a server log.
func confirmationURL(issuer, token string) string {
	return issuer + "/confirm-email#" + token
}
