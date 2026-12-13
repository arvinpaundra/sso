// Package account answers the Clients' own requests about a Person's Account: unlinking themselves
// from it, and deleting it. They come from a Client's server, never from a browser, so errors are
// OAuth's JSON and no cookie is read.
package account

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// maxFormBytes caps the form a Client sends, so that an oversized body is refused before it is read.
const maxFormBytes = 64 << 10

// Deps are what the handlers need.
type Deps struct {
	AuthenticateClient *appclient.AuthenticateClient
	CheckProofOfSignIn *appgrant.CheckProofOfSignIn
	UnlinkClient       *appclient.UnlinkClient
	IDTokenHint        func(ctx context.Context, hint string) (oidc.IDTokenHint, error)
	Logger             *zap.Logger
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

// authenticateClient checks the Client's client_secret_basic credentials. It answers the refusal itself and
// reports false; otherwise it returns the Client. The credentials are form-encoded inside the Basic header, as
// /oauth/token reads them.
func (h *Handler) authenticateClient(w http.ResponseWriter, r *http.Request) (appclient.ClientView, bool) {
	rawID, rawSecret, ok := r.BasicAuth()
	if !ok {
		invalidClient(w)

		return appclient.ClientView{}, false
	}

	clientID, err := url.QueryUnescape(rawID)
	if err != nil || !plausibleClientID(clientID) {
		invalidClient(w)

		return appclient.ClientView{}, false
	}

	secret, err := url.QueryUnescape(rawSecret)
	if err != nil {
		invalidClient(w)

		return appclient.ClientView{}, false
	}

	found, err := h.deps.AuthenticateClient.Execute(r.Context(), appclient.AuthenticateClientInput{
		ClientID: clientID,
		Secret:   secret,
	})
	if errors.Is(err, client.ErrClientNotFound) || errors.Is(err, client.ErrBadClientSecret) {
		invalidClient(w)

		return appclient.ClientView{}, false
	}
	if err != nil {
		h.unexpected(w, err)

		return appclient.ClientView{}, false
	}

	return found, true
}

// plausibleClientID reports whether a client_id can be one the SSO registered: valid UTF-8 without a NUL byte.
func plausibleClientID(id string) bool {
	return utf8.ValidString(id) && !strings.ContainsRune(id, 0)
}

// invalidRequest answers a request without the ID token it must carry.
func invalidRequest(w http.ResponseWriter) {
	web.JSON(w, http.StatusBadRequest, oauthError{
		Error:       "invalid_request",
		Description: "id_token is required in the form body",
	})
}

// invalidClient answers a Client that did not authenticate. The Basic challenge is part of OAuth's answer.
func invalidClient(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Basic")

	web.JSON(w, http.StatusUnauthorized, oauthError{
		Error:       "invalid_client",
		Description: "client authentication failed",
	})
}

// loginRequired answers an ID token that does not prove a live sign-in of the Client.
func loginRequired(w http.ResponseWriter) {
	web.JSON(w, http.StatusUnauthorized, oauthError{
		Error:       "login_required",
		Description: "the ID token does not prove a live sign-in to this client",
	})
}

// unexpected logs the error under a Reference code and answers without the error's text.
func (h *Handler) unexpected(w http.ResponseWriter, err error) {
	reference := web.NewReference()

	h.deps.Logger.Error(
		"account api failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	web.JSON(w, http.StatusInternalServerError, oauthError{
		Error:       "server_error",
		Description: "Something went wrong. If it happens again, quote the reference " + reference + ".",
	})
}

func notImplemented(w http.ResponseWriter, task string) {
	web.JSON(w, http.StatusInternalServerError, oauthError{
		Error:       "server_error",
		Description: "not implemented: " + task,
	})
}
