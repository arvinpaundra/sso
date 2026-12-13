package oidc

import (
	"context"
	"errors"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// IDTokenHint is what an id_token_hint says: whom the Client signed in, which Client it was, and the Auth
// Request the sign-in was made with.
type IDTokenHint struct {
	Subject       string
	ClientID      string
	AuthRequestID string
}

// IDTokenHint checks that hint is an ID token this provider signed. An expired one is still accepted, since
// a Client often signs out long after it signed the Person in.
func (p *Provider) IDTokenHint(ctx context.Context, hint string) (IDTokenHint, error) {
	// The verifier reads the expected issuer from the context, which the library sets only while it serves its own
	// requests, so it is set here.
	ctx = op.ContextWithIssuer(ctx, p.issuer)

	claims, err := op.VerifyIDTokenHint[*oidc.IDTokenClaims](ctx, hint, p.op.IDTokenHintVerifier(ctx))

	var expired op.IDTokenHintExpiredError
	if errors.As(err, &expired) {
		err = nil
	}

	if err != nil {
		return IDTokenHint{}, err
	}

	clientID := claims.AuthorizedParty
	if clientID == "" && len(claims.Audience) > 0 {
		clientID = claims.Audience[0]
	}

	return IDTokenHint{
		Subject:       claims.Subject,
		ClientID:      clientID,
		AuthRequestID: claims.JWTID,
	}, nil
}
