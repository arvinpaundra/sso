// Package google answers the Google sign-in redirects and the outcome the app shows when one did not finish.
package google

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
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

const (
	stateCookie   = "__Host-google-state"
	outcomeCookie = "__Host-google-outcome"

	// cookieMaxAge is 10 minutes: long enough for a Person to finish at Google, and short enough that a
	// cookie left behind is of no use.
	cookieMaxAge = 600

	// stateBytes is the random part of the state, which is 43 characters once base64url encoded.
	stateBytes = 32

	callbackPath = "/callback/google"
	homePath     = "/"
	outcomePath  = "/google"
	errorPath    = "/error"

	accessDenied = "access_denied"
)

var (
	errNotPending    = errors.New("auth request is not pending")
	errStateMismatch = errors.New("state does not match the one this sign-in started with")
	errNoOutcome     = errors.New("no google outcome")
)

// target is the Auth Request a Google sign-in is for, with the public client_id its pages carry. A
// sign-in opened directly has no target.
type target struct {
	authRequestID string
	clientID      string
}

// outcomeBody is the GoogleOutcome the app reads.
type outcomeBody struct {
	Tag   string `json:"_tag"`
	Email string `json:"email,omitempty"`
}

// errorBody is a tagged error the app reads.
type errorBody struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference,omitempty"`
}

// outcomeCookieValue is what the outcome cookie holds, base64url encoded so that an email's characters
// are always safe in a cookie.
type outcomeCookieValue struct {
	Outcome grant.GoogleOutcome `json:"outcome"`
	Email   string              `json:"email,omitempty"`
}

// Start answers GET /login/google.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	authRequestID := r.URL.Query().Get("auth_request_id")

	if authRequestID != "" {
		_, err := h.pending(r.Context(), authRequestID)
		if err != nil {
			h.failed(w, r, err, target{})

			return
		}
	}

	state, err := newState()
	if err != nil {
		h.failed(w, r, err, target{})

		return
	}

	// The cookie remembers the Auth Request too, so the callback knows which sign-in this one was.
	setCookie(w, stateCookie, state+"."+authRequestID, cookieMaxAge)

	http.Redirect(w, r, h.deps.Google.AuthCodeURL(state, h.redirectURI()), http.StatusFound)
}

// Callback answers GET /callback/google.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	// Every callback clears the state cookie, so a state works once, whatever the answer.
	setCookie(w, stateCookie, "", -1)

	state, authRequestID, err := stateFrom(r)
	if err != nil {
		h.failed(w, r, err, target{})

		return
	}

	// A constant-time comparison, so the time taken does not reveal how much of the state matched.
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1 {
		h.failed(w, r, errStateMismatch, target{})

		return
	}

	t, err := h.resolveTarget(r.Context(), authRequestID)
	if err != nil {
		h.failed(w, r, err, target{})

		return
	}

	switch googleError := query.Get("error"); googleError {
	case "":
		h.signIn(w, r, t, query.Get("code"))

	case accessDenied:
		h.outcome(w, r, t, grant.GoogleCancelled, "")

	default:
		h.failed(w, r, fmt.Errorf("google sent error %q", googleError), t)
	}
}

// Outcome answers GET /api/google-outcome.
func (h *Handler) Outcome(w http.ResponseWriter, r *http.Request) {
	body, err := h.outcomeOf(r)

	switch {
	case errors.Is(err, errNoOutcome):
		web.JSON(w, http.StatusNotFound, errorBody{
			Tag:     "NotFound",
			Message: "no Google sign-in outcome for this request",
		})

		return

	case err != nil:
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, body)
}

// signIn finishes a Google sign-in whose callback carries the code.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request, t target, code string) {
	ctx := r.Context()

	if code == "" {
		h.failed(w, r, errors.New("callback has no code"), t)

		return
	}

	profile, err := h.deps.Google.Exchange(ctx, code, h.redirectURI())
	if err != nil {
		h.failed(w, r, err, t)

		return
	}

	account, err := h.deps.SignInWithGoogle.Execute(ctx, profile)

	switch {
	case errors.Is(err, identity.ErrEmailNotVerified):
		h.outcome(w, r, t, grant.GoogleEmailNotVerified, profile.Email)

		return

	case errors.Is(err, identity.ErrEmailHasPasswordAccount):
		h.outcome(w, r, t, grant.GoogleEmailHasPassword, profile.Email)

		return

	case err != nil:
		h.failed(w, r, err, t)

		return
	}

	started, err := h.deps.StartSession.Execute(ctx, account.ID)
	if err != nil {
		h.failed(w, r, err, t)

		return
	}

	next := homePath

	if t.authRequestID != "" {
		err = h.deps.CompleteAuthRequest.Execute(ctx, appgrant.CompleteAuthRequestInput{
			AuthRequestID: t.authRequestID,
			AccountID:     account.ID,
			SessionID:     started.ID,
		})
		if err != nil {
			h.failed(w, r, err, t)

			return
		}

		next = h.deps.CallbackURL(t.authRequestID)
	}

	web.SetSession(w, started.Token)

	http.Redirect(w, r, next, http.StatusFound)
}

// outcome ends a Google sign-in without signing the Person in. The outcome goes on the Auth Request when
// there is one; otherwise it goes in a short-lived cookie that the outcome API reads.
func (h *Handler) outcome(w http.ResponseWriter, r *http.Request, t target, outcome grant.GoogleOutcome, email string) {
	if t.authRequestID == "" {
		value, err := json.Marshal(outcomeCookieValue{Outcome: outcome, Email: email})
		if err != nil {
			h.failed(w, r, err, t)

			return
		}

		setCookie(w, outcomeCookie, base64.RawURLEncoding.EncodeToString(value), cookieMaxAge)

		http.Redirect(w, r, outcomePath, http.StatusFound)

		return
	}

	err := h.deps.SaveGoogleOutcome.Execute(r.Context(), appgrant.SaveGoogleOutcomeInput{
		AuthRequestID: t.authRequestID,
		Outcome:       outcome,
		Email:         email,
	})
	if err != nil {
		h.failed(w, r, err, t)

		return
	}

	// The outcome page reads the outcome from the API, so the email never travels in this URL.
	query := url.Values{}
	query.Set("auth_request_id", t.authRequestID)
	query.Set("client_id", t.clientID)

	http.Redirect(w, r, outcomePath+"?"+query.Encode(), http.StatusFound)
}

// outcomeOf reads the outcome the outcome API answers with: the one saved on the Auth Request named in the
// query, or without one the one in the outcome cookie.
func (h *Handler) outcomeOf(r *http.Request) (outcomeBody, error) {
	if authRequestID := r.URL.Query().Get("auth_request_id"); authRequestID != "" {
		view, err := h.deps.GetGoogleOutcome.Execute(r.Context(), authRequestID)
		if errors.Is(err, grant.ErrAuthRequestNotFound) || errors.Is(err, grant.ErrNoGoogleOutcome) {
			return outcomeBody{}, errNoOutcome
		}
		if err != nil {
			return outcomeBody{}, fmt.Errorf("get google outcome: %w", err)
		}

		return bodyOf(view.Outcome, view.Email)
	}

	return outcomeFromCookie(r)
}

// outcomeFromCookie reads the outcome cookie. A missing, malformed or unknown cookie has no outcome.
func outcomeFromCookie(r *http.Request) (outcomeBody, error) {
	cookie, err := r.Cookie(outcomeCookie)
	if err != nil {
		return outcomeBody{}, errNoOutcome
	}

	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return outcomeBody{}, errNoOutcome
	}

	var value outcomeCookieValue
	if err := json.Unmarshal(raw, &value); err != nil {
		return outcomeBody{}, errNoOutcome
	}

	body, err := bodyOf(value.Outcome, value.Email)
	if err != nil {
		return outcomeBody{}, errNoOutcome
	}

	return body, nil
}

// bodyOf maps a saved outcome to the tag the app reads.
func bodyOf(outcome grant.GoogleOutcome, email string) (outcomeBody, error) {
	switch outcome {
	case grant.GoogleCancelled:
		return outcomeBody{Tag: "Cancelled"}, nil

	case grant.GoogleEmailHasPassword:
		return outcomeBody{Tag: "EmailHasPassword", Email: email}, nil

	case grant.GoogleEmailNotVerified:
		return outcomeBody{Tag: "EmailNotVerified", Email: email}, nil
	}

	return outcomeBody{}, fmt.Errorf("unknown google outcome %q", outcome)
}

// pending returns the Auth Request if it is still waiting for the Person. An ended one is not pending.
func (h *Handler) pending(ctx context.Context, authRequestID string) (appgrant.AuthRequestView, error) {
	request, err := h.deps.GetAuthRequest.Execute(ctx, authRequestID)
	if err != nil {
		return appgrant.AuthRequestView{}, err
	}

	if request.Done {
		return appgrant.AuthRequestView{}, errNotPending
	}

	return request, nil
}

// resolveTarget resolves the Auth Request a callback is for, which must still be pending.
func (h *Handler) resolveTarget(ctx context.Context, authRequestID string) (target, error) {
	if authRequestID == "" {
		return target{}, nil
	}

	request, err := h.pending(ctx, authRequestID)
	if err != nil {
		return target{}, err
	}

	client, err := h.deps.GetClient.Execute(ctx, request.ClientID)
	if err != nil {
		return target{}, err
	}

	return target{authRequestID: authRequestID, clientID: client.ClientID}, nil
}

// failed sends the Person to our error page with a Reference code, and logs the cause under that code.
// The Person keeps the way back to the Client when the sign-in was for an Auth Request.
func (h *Handler) failed(w http.ResponseWriter, r *http.Request, cause error, t target) {
	reference := web.NewReference()

	h.deps.Logger.Error("google sign-in failed", zap.String("reference", reference), zap.Error(cause))

	query := url.Values{}
	query.Set("reference", reference)

	if t.authRequestID != "" && t.clientID != "" {
		query.Set("auth_request_id", t.authRequestID)
		query.Set("client_id", t.clientID)
	}

	http.Redirect(w, r, errorPath+"?"+query.Encode(), http.StatusFound)
}

// unexpected answers an internal error with a generic message and a Reference code, and logs the cause.
func (h *Handler) unexpected(w http.ResponseWriter, cause error) {
	reference := web.NewReference()

	h.deps.Logger.Error("google outcome failed", zap.String("reference", reference), zap.Error(cause))

	web.JSON(w, http.StatusInternalServerError, errorBody{
		Tag:       "Unexpected",
		Message:   "something went wrong",
		Reference: reference,
	})
}

func (h *Handler) redirectURI() string {
	return h.deps.Issuer + callbackPath
}

// newState returns a random state for one sign-in, from crypto/rand.
func newState() (string, error) {
	buf := make([]byte, stateBytes)

	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random state: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// stateFrom reads the state cookie: the state Google must send back, and the Auth Request it was started for.
func stateFrom(r *http.Request) (string, string, error) {
	cookie, err := r.Cookie(stateCookie)
	if err != nil {
		return "", "", fmt.Errorf("read state cookie: %w", err)
	}

	state, authRequestID, found := strings.Cut(cookie.Value, ".")
	if !found || state == "" {
		return "", "", errors.New("state cookie is malformed")
	}

	return state, authRequestID, nil
}

// setCookie sets a Google cookie: Secure, HttpOnly, SameSite=Lax, and host-only on path /, which the
// __Host- prefix enforces. A negative maxAge clears it.
func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
