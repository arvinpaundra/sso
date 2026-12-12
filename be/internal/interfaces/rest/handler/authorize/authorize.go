// Package authorize guards the provider's /authorize: it refuses an unknown Client or return address
// with our own page, and signs a Person with a live SSO Session in without showing one.
package authorize

import (
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"go.uber.org/zap"
)

// Deps are what the handler needs.
type Deps struct {
	Provider       http.Handler // the OpenID provider, which handles the request once it passes
	ResolveClient  *appclient.ResolveClient
	ResolveSession *appsession.ResolveSession
	Clock          clock.Clock
	Logger         *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// ServeHTTP answers GET /authorize.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// not implemented: authorize
	h.deps.Provider.ServeHTTP(w, r)
}
