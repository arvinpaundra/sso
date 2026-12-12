// Package reset answers the sign-in app's password reset.
package reset

import (
	"net/http"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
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

type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference"`
}

func notImplemented(w http.ResponseWriter) {
	web.JSON(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "not implemented: FR4-T1",
		Reference: "STUB-0000",
	})
}

// SendLink answers POST /api/reset-links.
func (h *Handler) SendLink(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}

// CheckLink answers POST /api/reset-links/check.
func (h *Handler) CheckLink(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}

// ResetPassword answers POST /api/reset-password.
func (h *Handler) ResetPassword(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w)
}
