// Package account answers the Clients' own requests about a Person's Account: unlinking themselves
// from it, and deleting it. They come from a Client's server, never from a browser, so errors are
// OAuth's JSON and no cookie is read.
package account

import (
	"net/http"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handlers need.
type Deps struct {
	Logger *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// oauthError is the error body of the OAuth endpoints.
type oauthError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func notImplemented(w http.ResponseWriter, task string) {
	web.JSON(w, http.StatusInternalServerError, oauthError{
		Error:       "server_error",
		Description: "not implemented: " + task,
	})
}
