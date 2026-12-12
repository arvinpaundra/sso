// Package signout ends the SSO Session: the Clients' sign-out requests at /logout, and the sign-out
// app's confirmation at /api/sign-out.
package signout

import (
	"context"
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
	ResolveSession      *appsession.ResolveSession
	GetAccount          *appidentity.GetAccount
	SignOut             *appsession.SignOut
	StartSignOutRequest *appsession.StartSignOutRequest
	ConfirmSignOut      *appsession.ConfirmSignOut
	IDTokenHint         func(ctx context.Context, hint string) (oidc.IDTokenHint, error)
	Logger              *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Logout answers GET and POST /logout.
func (h *Handler) Logout(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented: FR2-T1", http.StatusInternalServerError)
}

// SignOut answers POST /api/sign-out.
func (h *Handler) SignOut(w http.ResponseWriter, _ *http.Request) {
	web.JSON(w, http.StatusInternalServerError, map[string]string{
		"_tag":      "Unexpected",
		"message":   "not implemented: FR2-T1",
		"reference": "STUB0000",
	})
}
