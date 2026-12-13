// Package signin answers the sign-in app's password sign-in and its signed-in check.
package signin

import (
	"net/http"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
	SignInWithPassword  *appidentity.SignInWithPassword
	GetAccount          *appidentity.GetAccount
	ChangeName          *appidentity.ChangeName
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

// apiError is the tagged error body of /api. Email and Reference are set only on the errors that carry them.
type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Email     string `json:"email,omitempty"`
	Reference string `json:"reference,omitempty"`
}

func fail(w http.ResponseWriter, status int, body apiError) {
	web.JSON(w, status, body)
}

// unexpected logs the error under a Reference code and answers without the error's text.
func (h *Handler) unexpected(w http.ResponseWriter, err error) {
	reference := web.NewReference()

	h.deps.Logger.Error(
		"sign-in api failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	fail(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "Something went wrong. Try again; if it happens again, quote the reference.",
		Reference: reference,
	})
}
