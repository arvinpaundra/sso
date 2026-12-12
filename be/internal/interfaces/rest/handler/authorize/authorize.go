// Package authorize guards the provider's /authorize: it refuses an unknown Client or return address
// with our own page, and signs a Person with a live SSO Session in without showing one.
package authorize

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// invalidLinkPath is our page for a sign-in request that names no registered Client or return address.
const invalidLinkPath = "/invalid-link"

// Deps are what the handler needs.
type Deps struct {
	Provider       http.Handler // the OpenID provider, which handles the request once it passes
	ResolveClient  *appclient.ResolveClient
	ResolveSession *appsession.ResolveSession
	Clock          clock.Clock
	Logger         *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// ServeHTTP answers GET /authorize.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	clientID := query.Get("client_id")
	redirectURI := query.Get("redirect_uri")

	// This comes first: the Person is never sent to a Client that is not registered for this return address.
	_, err := h.deps.ResolveClient.Execute(r.Context(), appclient.ResolveClientInput{
		ClientID:    clientID,
		RedirectURI: redirectURI,
	})
	if err != nil {
		h.refuse(w, r, err, clientID, redirectURI)

		return
	}

	prompts := strings.Fields(query.Get("prompt"))

	signedIn, ok := h.liveSession(r, prompts, query.Get("max_age"))
	if ok {
		ctx := oidc.WithSignedIn(r.Context(), signedIn)

		h.deps.Provider.ServeHTTP(w, r.WithContext(ctx))

		return
	}

	if slices.Contains(prompts, "none") {
		h.loginRequired(w, r, redirectURI, query.Get("state"))

		return
	}

	h.deps.Provider.ServeHTTP(w, r)
}

// liveSession returns the browser's SSO Session when it can sign the Person in for this request. A request that
// asks to sign in again, or whose max_age the session is older than, is not signed in.
func (h *Handler) liveSession(r *http.Request, prompts []string, maxAge string) (oidc.SignedIn, bool) {
	if slices.Contains(prompts, "login") {
		return oidc.SignedIn{}, false
	}

	token := web.SessionToken(r)
	if token == "" {
		return oidc.SignedIn{}, false
	}

	found, err := h.deps.ResolveSession.Execute(r.Context(), token)
	if errors.Is(err, session.ErrSessionNotFound) {
		return oidc.SignedIn{}, false
	}
	if err != nil {
		h.deps.Logger.Error("authorize: resolve sso session", zap.Error(err))

		return oidc.SignedIn{}, false
	}

	if seconds, err := strconv.Atoi(maxAge); err == nil {
		age := h.deps.Clock.Now().Sub(found.StartedAt)

		if age > time.Duration(seconds)*time.Second {
			return oidc.SignedIn{}, false
		}
	}

	return oidc.SignedIn{
		SessionID: found.ID,
		AccountID: found.AccountID,
		AuthTime:  found.StartedAt,
	}, true
}

// refuse sends the Person to our invalid-link page with a Reference code, and logs the reason under that code.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, cause error, clientID, redirectURI string) {
	reference := web.NewReference()

	h.deps.Logger.Warn(
		"authorize refused",
		zap.String("reference", reference),
		zap.String("client_id", clientID),
		zap.String("redirect_uri", redirectURI),
		zap.Error(cause),
	)

	target := invalidLinkPath + "?" + url.Values{"reference": {reference}}.Encode()

	http.Redirect(w, r, target, http.StatusFound)
}

// loginRequired answers a prompt=none request that has no usable SSO Session, at the registered return address.
func (h *Handler) loginRequired(w http.ResponseWriter, r *http.Request, redirectURI, state string) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		h.refuse(w, r, err, "", redirectURI)

		return
	}

	query := target.Query()

	query.Set("error", "login_required")

	if state != "" {
		query.Set("state", state)
	}

	target.RawQuery = query.Encode()

	http.Redirect(w, r, target.String(), http.StatusFound)
}
