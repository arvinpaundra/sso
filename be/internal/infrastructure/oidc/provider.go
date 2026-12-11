// Package oidc adapts the grant context to zitadel/oidc's OpenID provider.
package oidc

import (
	"crypto/ecdsa"
	"errors"
	"net/http"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// ProviderConfig holds the provider's settings.
type ProviderConfig struct {
	Issuer        string
	SigningKey    *ecdsa.PrivateKey
	LoginPath     string // the sign-in page; the provider sends the Person to LoginPath?auth_request_id=<id>&client_id=<client_id>
	AllowInsecure bool   // http issuers, for tests and local runs only
	Clock         clock.Clock
}

// Provider serves the OpenID Connect endpoints at the issuer's root.
type Provider struct {
	op op.OpenIDProvider
}

func NewProvider(
	config ProviderConfig,
	requests *infragrant.Repository,
	clients grant.Clients,
	accounts grant.Accounts,
) (*Provider, error) {
	return nil, errors.New("not implemented: FR1-T4")
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: FR1-T4", http.StatusInternalServerError)
}

// CallbackURL is where the sign-in page sends the browser once the Auth Request is complete.
func (p *Provider) CallbackURL(authRequestID string) string {
	_ = p.op

	return "not implemented: FR1-T4"
}
