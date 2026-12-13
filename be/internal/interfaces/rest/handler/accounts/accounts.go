// Package accounts answers the Clients' servers that look up the people who use them.
package accounts

import (
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"go.uber.org/zap"
)

// Deps are what the handler needs.
type Deps struct {
	AuthenticateClient *appclient.AuthenticateClient
	LookUpAccounts     *appidentity.LookUpAccounts
	Logger             *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// LookUp answers POST /api/accounts/lookup.
func (h *Handler) LookUp(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented: FR8-T1", http.StatusNotImplemented)
}
