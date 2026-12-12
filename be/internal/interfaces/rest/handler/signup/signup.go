// Package signup answers the sign-in app's account creation and email confirmation.
package signup

import (
	"net/http"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// Deps are what the handlers need.
type Deps struct{}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference"`
}

func notImplemented(w http.ResponseWriter) {
	web.JSON(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "not implemented: FR3-T1",
		Reference: "STUB-0000",
	})
}

// SignUp answers POST /api/sign-up.
func (h *Handler) SignUp(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}

// ConfirmEmail answers POST /api/confirm-email.
func (h *Handler) ConfirmEmail(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}

// SendLink answers POST /api/confirmation-links.
func (h *Handler) SendLink(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}
