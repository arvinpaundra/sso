// Package google answers the Google sign-in redirects and the outcome the app shows when one did not finish.
package google

import (
	"context"
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"go.uber.org/zap"
)

// Google is the sign-in at Google, server to server.
type Google interface {
	AuthCodeURL(state, redirectURI string) string
	Exchange(ctx context.Context, code, redirectURI string) (appidentity.GoogleProfile, error)
}

// Deps are what the handlers need.
type Deps struct {
	Issuer              string // Google sends the Person back to Issuer + "/callback/google"
	Google              Google
	SignInWithGoogle    *appidentity.SignInWithGoogle
	StartSession        *appsession.StartSession
	GetAuthRequest      *appgrant.GetAuthRequest
	CompleteAuthRequest *appgrant.CompleteAuthRequest
	SaveGoogleOutcome   *appgrant.SaveGoogleOutcome
	GetGoogleOutcome    *appgrant.GetGoogleOutcome
	GetClient           *appclient.GetClient
	CallbackURL         func(authRequestID string) string // the provider's callback that issues the code
	Logger              *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Start answers GET /login/google.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: google", http.StatusInternalServerError)
}

// Callback answers GET /callback/google.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: google", http.StatusInternalServerError)
}

// Outcome answers GET /api/google-outcome.
func (h *Handler) Outcome(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: google", http.StatusInternalServerError)
}
