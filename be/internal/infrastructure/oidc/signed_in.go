package oidc

import (
	"context"
	"time"
)

// SignedIn is the live SSO Session of the browser asking to authorize.
type SignedIn struct {
	SessionID int64
	AccountID int64
	AuthTime  time.Time // when the Person signed in
}

type signedInKey struct{}

// WithSignedIn tells the provider that the request comes from a browser with a live SSO Session, so
// the Auth Request it creates is signed in at once and the Person never sees the sign-in page.
func WithSignedIn(ctx context.Context, signedIn SignedIn) context.Context {
	return context.WithValue(ctx, signedInKey{}, signedIn)
}

func signedInFrom(ctx context.Context) (SignedIn, bool) {
	signedIn, ok := ctx.Value(signedInKey{}).(SignedIn)

	return signedIn, ok
}
