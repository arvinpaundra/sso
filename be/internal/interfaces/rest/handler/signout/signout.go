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

// apiError is the tagged error body of /api. Reference is set only on the errors that carry one.
type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference,omitempty"`
}

func fail(w http.ResponseWriter, status int, body apiError) {
	web.JSON(w, status, body)
}

// unexpected logs the error under a Reference code and answers without the error's text.
func (h *Handler) unexpected(w http.ResponseWriter, err error) {
	reference := web.NewReference()

	h.deps.Logger.Error(
		"sign-out failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	fail(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "Something went wrong. Try again; if it happens again, quote the reference.",
		Reference: reference,
	})
}
