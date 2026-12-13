// Package reset answers the sign-in app's password reset.
package reset

import (
	"net/http"
	"time"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// backgroundTimeout bounds the work that follows the answer to a reset request, so that a provider
// that hangs cannot hold it forever.
const backgroundTimeout = 30 * time.Second

// Deps are what the handlers need.
type Deps struct {
	SendResetLink       *appidentity.SendResetLink
	CheckResetLink      *appidentity.CheckResetLink
	ResetPassword       *appidentity.ResetPassword
	StartSession        *appsession.StartSession
	RedirectAfterSignIn *appgrant.RedirectAfterSignIn
	// Background runs work after the answer is sent.
	Background func(work func())
	Logger     *zap.Logger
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

// linkExpired is the 410 body of a Reset Link that cannot be used.
type linkExpired struct {
	Tag     string `json:"_tag"`
	Message string `json:"message"`
}

// emailAnswer is whose Account a Reset Link changes. The send answers with the same shape whether or not
// the email has an Account.
type emailAnswer struct {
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
		"reset api failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	web.JSON(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "Something went wrong. Try again; if it happens again, quote the reference.",
		Reference: reference,
	})
}

// linkExpiredAnswer answers 410 for a Reset Link that was used, expired, replaced or never sent. It sets no
// SSO Session.
func linkExpiredAnswer(w http.ResponseWriter) {
	web.JSON(w, http.StatusGone, linkExpired{
		Tag:     "ResetLinkExpired",
		Message: "This link has expired. Ask for a new one.",
	})
}
