// Package signup answers the sign-in app's account creation and email confirmation.
package signup

import (
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
	SignUp               *appidentity.SignUp
	ConfirmEmail         *appidentity.ConfirmEmail
	SendConfirmationLink *appidentity.SendConfirmationLink
	StartSession         *appsession.StartSession
	CompleteAuthRequest  *appgrant.CompleteAuthRequest
	GetClient            *appclient.GetClient
	CallbackURL          func(authRequestID string) string // the provider's callback that issues the code
	Issuer               string
	Logger               *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// apiError is the tagged error body of /api.
type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference,omitempty"`
}

// linkExpired is the 410 body. Email is null for a token that was never sent.
type linkExpired struct {
	Tag     string  `json:"_tag"`
	Message string  `json:"message"`
	Email   *string `json:"email"`
}

// linkSent is where the Person's link went; it is the same answer whether or not the email has an Account.
type linkSent struct {
	Email string `json:"email"`
}

// signedIn is where the browser goes next.
type signedIn struct {
	Redirect string `json:"redirect"`
}

// unexpected logs the error under a Reference code and answers without the error's text.
func (h *Handler) unexpected(w http.ResponseWriter, err error) {
	reference := web.NewReference()

	h.deps.Logger.Error(
		"signup api failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	web.JSON(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "Something went wrong. Try again; if it happens again, quote the reference.",
		Reference: reference,
	})
}
