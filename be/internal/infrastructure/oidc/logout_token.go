package oidc

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// LogoutNotifier sends back-channel logout tokens, signed with the provider's key, to the Clients' addresses.
type LogoutNotifier struct {
	issuer string
	key    *ecdsa.PrivateKey
	http   *http.Client
	clock  clock.Clock
}

func NewLogoutNotifier(issuer string, key *ecdsa.PrivateKey, httpClient *http.Client, clock clock.Clock) *LogoutNotifier {
	return &LogoutNotifier{
		issuer: issuer,
		key:    key,
		http:   httpClient,
		clock:  clock,
	}
}

func (n *LogoutNotifier) Notify(_ context.Context, _ session.LogoutDelivery) error {
	return errors.New("not implemented: FR2-T2")
}
