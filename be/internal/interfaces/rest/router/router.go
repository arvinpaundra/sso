// Package router wires the routes of the HTTP server.
package router

import (
	"net/http"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/middleware"
	"go.uber.org/zap"
)

// Settings are what the middleware needs.
type Settings struct {
	Issuer       string
	OriginSecret string
}

// Handlers are the server's handlers, built by the composition root.
type Handlers struct {
	SignIn         http.HandlerFunc
	Me             http.HandlerFunc
	ChangeProfile  http.HandlerFunc
	GoogleOutcome  http.HandlerFunc
	SignUp         http.HandlerFunc
	ConfirmEmail   http.HandlerFunc
	SendLink       http.HandlerFunc
	GoogleStart    http.HandlerFunc
	GoogleCallback http.HandlerFunc
	Logout         http.HandlerFunc
	SignOut        http.HandlerFunc
	SendResetLink  http.HandlerFunc
	CheckResetLink http.HandlerFunc
	ResetPassword  http.HandlerFunc
	UnlinkAccount  http.HandlerFunc
	DeleteAccount  http.HandlerFunc
	LookUpAccounts http.HandlerFunc
	Authorize      http.Handler
	Provider       http.Handler // the OpenID provider's own endpoints
}

type route struct {
	pattern string
	handler http.Handler
}

// routes is the route table. Only these OpenID Connect endpoints are served; the provider's others
// are never reached. The route test pins this table, so a route is never added or dropped by accident.
func routes(settings Settings, h Handlers) []route {
	return []route{
		{"GET /healthz", http.HandlerFunc(handler.Healthz)},

		{"POST /api/sign-in", middleware.SameOrigin(settings.Issuer)(h.SignIn)},
		{"GET /api/me", h.Me},
		{"PATCH /api/me", middleware.SameOrigin(settings.Issuer)(h.ChangeProfile)},
		{"GET /api/google-outcome", h.GoogleOutcome},
		{"POST /api/sign-up", middleware.SameOrigin(settings.Issuer)(h.SignUp)},
		{"POST /api/confirm-email", middleware.SameOrigin(settings.Issuer)(h.ConfirmEmail)},
		{"POST /api/confirmation-links", middleware.SameOrigin(settings.Issuer)(h.SendLink)},
		{"POST /api/sign-out", middleware.SameOrigin(settings.Issuer)(h.SignOut)},
		{"POST /api/reset-links", middleware.SameOrigin(settings.Issuer)(h.SendResetLink)},
		{"POST /api/reset-links/check", middleware.SameOrigin(settings.Issuer)(h.CheckResetLink)},
		{"POST /api/reset-password", middleware.SameOrigin(settings.Issuer)(h.ResetPassword)},

		// Clients' servers call this one with their own secret. They send no Origin and no cookie counts,
		// so the same-origin check does not apply.
		{"POST /api/accounts/lookup", h.LookUpAccounts},

		{"GET /login/google", h.GoogleStart},
		{"GET /callback/google", h.GoogleCallback},

		{"GET /logout", h.Logout},
		{"POST /logout", h.Logout},

		{"POST /account/unlink", h.UnlinkAccount},
		{"DELETE /account", h.DeleteAccount},

		{"GET /authorize", h.Authorize},
		{"GET /authorize/callback", h.Provider},
		{"POST /oauth/token", h.Provider},
		{"GET /userinfo", h.Provider},
		{"POST /userinfo", h.Provider},
		{"GET /keys", h.Provider},
		{"GET /.well-known/openid-configuration", h.Provider},
	}
}

// Patterns lists the route patterns in table order, for the route test.
func Patterns() []string {
	table := routes(Settings{}, Handlers{})

	patterns := make([]string, 0, len(table))
	for _, r := range table {
		patterns = append(patterns, r.pattern)
	}

	return patterns
}

// New returns the server's handler.
func New(logger *zap.Logger, settings Settings, h Handlers) http.Handler {
	mux := http.NewServeMux()

	for _, r := range routes(settings, h) {
		mux.Handle(r.pattern, r.handler)
	}

	var server http.Handler = mux
	server = middleware.NoStore(server)
	server = middleware.OriginSecret(settings.OriginSecret)(server)
	server = middleware.Recover(logger)(server)

	return server
}
