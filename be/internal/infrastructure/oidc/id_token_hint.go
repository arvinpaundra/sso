package oidc

import (
	"context"
	"errors"
)

// IDTokenHint is what a sign-out's id_token_hint says: whom the Client signed in, and which Client it was.
type IDTokenHint struct {
	Subject  string
	ClientID string
}

// IDTokenHint checks that hint is an ID token this provider signed. An expired one is still accepted, since
// a Client often signs out long after it signed the Person in.
func (p *Provider) IDTokenHint(_ context.Context, _ string) (IDTokenHint, error) {
	return IDTokenHint{}, errors.New("not implemented: FR2-T1")
}
