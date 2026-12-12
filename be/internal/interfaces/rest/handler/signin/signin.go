// Package signin answers the sign-in app's password sign-in and its signed-in check.
package signin

import (
	"net/http"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
	SignInWithPassword  *appidentity.SignInWithPassword
	GetAccount          *appidentity.GetAccount
	StartSession        *appsession.StartSession
	ResolveSession      *appsession.ResolveSession
	CompleteAuthRequest *appgrant.CompleteAuthRequest
	CallbackURL         func(authRequestID string) string // the provider's callback that issues the code
	Logger              *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// SignIn answers POST /api/sign-in.
func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: signin-api", http.StatusInternalServerError)
}

// Me answers GET /api/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: signin-api", http.StatusInternalServerError)
}
