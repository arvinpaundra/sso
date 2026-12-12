package test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
)

var ada = apptest.GoogleUser{
	Subject:       "google-ada",
	Email:         "ada@example.com",
	EmailVerified: true,
	Name:          "Ada Lovelace",
	Picture:       "https://lh3.googleusercontent.com/ada",
}

type outcome struct {
	Tag   string `json:"_tag"`
	Email string `json:"email"`
}

// start presses Continue with Google and returns the state Google is asked to send back.
func start(t *testing.T, s *apptest.Server, authRequestID string) string {
	t.Helper()

	path := "/login/google"
	if authRequestID != "" {
		path += "?auth_request_id=" + authRequestID
	}

	response := s.Get(t, path)

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}

	location := response.Location(t)
	if !strings.HasPrefix(location.String(), s.Google.AuthURL()+"?") {
		t.Fatalf("redirect to %s, want Google's sign-in page", location)
	}

	state := location.Query().Get("state")
	if state == "" {
		t.Fatalf("redirect to %s has no state", location)
	}

	return state
}

// callback is Google sending the browser back with query.
func callback(t *testing.T, s *apptest.Server, query url.Values) apptest.Response {
	t.Helper()

	return s.Get(t, "/callback/google?"+query.Encode())
}

func signInAtGoogle(t *testing.T, s *apptest.Server, authRequestID string, claims map[string]any) apptest.Response {
	t.Helper()

	state := start(t, s, authRequestID)

	return callback(t, s, url.Values{
		"state": {state},
		"code":  {s.Google.Code(claims)},
	})
}

func wantRedirect(t *testing.T, response apptest.Response, path string) *url.URL {
	t.Helper()

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}

	location := response.Location(t)
	if location.Path != path {
		t.Fatalf("redirect to %s, want %s", location, path)
	}

	return location
}

func wantErrorPage(t *testing.T, s *apptest.Server, response apptest.Response) *url.URL {
	t.Helper()

	location := wantRedirect(t, response, "/error")
	if location.Query().Get("reference") == "" {
		t.Errorf("redirect to %s has no Reference code", location)
	}
	if response.Cookie("__Host-sid") != nil {
		t.Error("a failed Google sign-in set the SSO Session cookie")
	}
	if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 0 {
		t.Errorf("accounts = %d, want 0", n)
	}

	return location
}

func wantOutcomePage(t *testing.T, response apptest.Response, authRequestID string) {
	t.Helper()

	location := wantRedirect(t, response, "/google")

	if got := location.Query().Get("auth_request_id"); got != authRequestID {
		t.Errorf("auth_request_id = %q, want %q", got, authRequestID)
	}
	if authRequestID != "" && location.Query().Get("client_id") != apptest.VocaClientID {
		t.Errorf("client_id = %q, want %q for the brand", location.Query().Get("client_id"), apptest.VocaClientID)
	}
	for key := range location.Query() {
		if key != "auth_request_id" && key != "client_id" {
			t.Errorf("redirect to %s carries %s: the outcome is read from the API, never from the URL", location, key)
		}
	}
	if response.Cookie("__Host-sid") != nil {
		t.Error("an unfinished Google sign-in set the SSO Session cookie")
	}
}

func readOutcome(t *testing.T, s *apptest.Server, authRequestID string) outcome {
	t.Helper()

	path := "/api/google-outcome"
	if authRequestID != "" {
		path += "?auth_request_id=" + authRequestID
	}

	response := s.GetAPI(t, path)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("outcome status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var got outcome
	response.JSON(t, &got)

	return got
}

func TestStartAsksGoogleForTheProfile(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)

	response := s.Get(t, "/login/google?auth_request_id="+id)

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}

	query := response.Location(t).Query()
	if query.Get("client_id") != apptest.GoogleID {
		t.Errorf("client_id = %q, want %q", query.Get("client_id"), apptest.GoogleID)
	}
	if query.Get("redirect_uri") != s.URL+"/callback/google" {
		t.Errorf("redirect_uri = %q, want %q", query.Get("redirect_uri"), s.URL+"/callback/google")
	}
	if query.Get("response_type") != "code" {
		t.Errorf("response_type = %q, want code", query.Get("response_type"))
	}
	for _, scope := range []string{"openid", "email", "profile"} {
		if !strings.Contains(" "+query.Get("scope")+" ", " "+scope+" ") {
			t.Errorf("scope = %q, missing %s", query.Get("scope"), scope)
		}
	}
	if len(query.Get("state")) < 32 {
		t.Errorf("state = %q, want a long random value", query.Get("state"))
	}

	cookie := response.Cookie("__Host-google-state")
	if cookie == nil {
		t.Fatal("no __Host-google-state cookie")
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie = %+v, want Secure, HttpOnly, SameSite=Lax, Path=/", cookie)
	}
	if cookie.MaxAge <= 0 || cookie.MaxAge > 600 {
		t.Errorf("cookie Max-Age = %d, want at most 10 minutes", cookie.MaxAge)
	}
}

func TestStartForAnAuthRequestThatEnded(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)
	s.Clock.Advance(31 * time.Minute)

	response := s.Get(t, "/login/google?auth_request_id="+id)

	location := wantRedirect(t, response, "/error")
	if location.Query().Get("reference") == "" {
		t.Errorf("redirect to %s has no Reference code", location)
	}
}

func TestFirstGoogleSignInCreatesTheAccount(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)

	response := signInAtGoogle(t, s, id, ada.Claims())

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}
	if want := s.URL + "/authorize/callback?id=" + id; response.Header.Get("Location") != want {
		t.Fatalf("redirect to %s, want %s", response.Header.Get("Location"), want)
	}
	if response.Cookie("__Host-sid") == nil {
		t.Fatal("no SSO Session cookie")
	}

	claims := s.Exchange(t, s.CodeFrom(t, response.Header.Get("Location")))

	if !strings.HasPrefix(claims.Subject, "acc_") {
		t.Errorf("sub = %q, want acc_…", claims.Subject)
	}
	if claims.Email != ada.Email || claims.Name != ada.Name || claims.Picture != ada.Picture {
		t.Errorf("claims = %+v, want Ada's email, name and picture", claims)
	}

	if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 1 {
		t.Errorf("accounts = %d, want 1", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM identities WHERE provider = 'google' AND provider_subject = ?`, ada.Subject); n != 1 {
		t.Errorf("Google identities = %d, want 1", n)
	}

	requests := s.Google.Requests
	if len(requests) != 1 || requests[0].RedirectURI != s.URL+"/callback/google" {
		t.Errorf("token requests = %+v, want one with redirect_uri %s/callback/google", requests, s.URL)
	}
}

func TestGoogleSignInAgainReachesTheSameAccount(t *testing.T) {
	s := apptest.New(t)
	existing := s.SeedGoogleAccount(t, "Ada Lovelace", "ada@old.example.com", ada.Subject)
	id := s.StartSignIn(t)

	response := signInAtGoogle(t, s, id, ada.Claims())

	claims := s.Exchange(t, s.CodeFrom(t, response.Header.Get("Location")))

	if claims.Subject != existing.Subject {
		t.Errorf("sub = %q, want the existing %q", claims.Subject, existing.Subject)
	}
	if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 1 {
		t.Errorf("accounts = %d, want 1", n)
	}
}

func TestGoogleSignInOpenedDirectlyGoesHome(t *testing.T) {
	s := apptest.New(t)

	response := signInAtGoogle(t, s, "", ada.Claims())

	wantRedirect(t, response, "/")

	if response.Cookie("__Host-sid") == nil {
		t.Fatal("no SSO Session cookie")
	}
	if n := s.Count(t, `SELECT count(*) FROM sessions`); n != 1 {
		t.Errorf("sessions = %d, want 1", n)
	}
}

func TestGoogleEmailThatHasAPasswordAccount(t *testing.T) {
	s := apptest.New(t)
	s.SeedPasswordAccount(t, "Ada Lovelace", ada.Email, "correct horse battery staple", true)
	id := s.StartSignIn(t)

	response := signInAtGoogle(t, s, id, ada.Claims())

	wantOutcomePage(t, response, id)

	if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 1 {
		t.Errorf("accounts = %d, want only the password Account", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM identities`); n != 0 {
		t.Errorf("identities = %d, want 0: Accounts are never joined by email", n)
	}

	got := readOutcome(t, s, id)
	if got.Tag != "EmailHasPassword" || got.Email != ada.Email {
		t.Errorf("outcome = %+v, want EmailHasPassword for %s", got, ada.Email)
	}
}

func TestGoogleEmailNotVerified(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)
	unverified := ada
	unverified.EmailVerified = false

	response := signInAtGoogle(t, s, id, unverified.Claims())

	wantOutcomePage(t, response, id)

	if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 0 {
		t.Errorf("accounts = %d, want 0", n)
	}

	got := readOutcome(t, s, id)
	if got.Tag != "EmailNotVerified" || got.Email != ada.Email {
		t.Errorf("outcome = %+v, want EmailNotVerified for %s", got, ada.Email)
	}
}

func TestGoogleSignInCancelled(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)
	state := start(t, s, id)

	response := callback(t, s, url.Values{
		"state": {state},
		"error": {"access_denied"},
	})

	wantOutcomePage(t, response, id)

	if got := readOutcome(t, s, id); got.Tag != "Cancelled" {
		t.Errorf("outcome = %+v, want Cancelled", got)
	}
	if len(s.Google.Requests) != 0 {
		t.Error("a cancelled sign-in called Google's token endpoint")
	}
}

func TestOutcomesOfASignInOpenedDirectly(t *testing.T) {
	tests := []struct {
		name    string
		seed    func(t *testing.T, s *apptest.Server)
		finish  func(t *testing.T, s *apptest.Server, state string) apptest.Response
		wantTag string
		email   string
	}{
		{
			name: "cancelled",
			seed: func(*testing.T, *apptest.Server) {},
			finish: func(t *testing.T, s *apptest.Server, state string) apptest.Response {
				return callback(t, s, url.Values{"state": {state}, "error": {"access_denied"}})
			},
			wantTag: "Cancelled",
		},
		{
			name: "email has a password Account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedPasswordAccount(t, "Ada Lovelace", ada.Email, "correct horse battery staple", true)
			},
			finish: func(t *testing.T, s *apptest.Server, state string) apptest.Response {
				return callback(t, s, url.Values{"state": {state}, "code": {s.Google.Code(ada.Claims())}})
			},
			wantTag: "EmailHasPassword",
			email:   ada.Email,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			tt.seed(t, s)
			state := start(t, s, "")

			response := tt.finish(t, s, state)

			wantOutcomePage(t, response, "")

			cookie := response.Cookie("__Host-google-outcome")
			if cookie == nil || !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" {
				t.Fatalf("cookie = %+v, want a Secure, HttpOnly __Host-google-outcome", cookie)
			}
			if cookie.MaxAge <= 0 || cookie.MaxAge > 600 {
				t.Errorf("cookie Max-Age = %d, want at most 10 minutes", cookie.MaxAge)
			}

			got := readOutcome(t, s, "")
			if got.Tag != tt.wantTag || got.Email != tt.email {
				t.Errorf("outcome = %+v, want %s %q", got, tt.wantTag, tt.email)
			}
		})
	}
}

func TestCallbackRefusesAStateItDidNotStart(t *testing.T) {
	tests := []struct {
		name  string
		state func(t *testing.T, s *apptest.Server) string
	}{
		{"no sign-in started", func(*testing.T, *apptest.Server) string {
			return "state-from-elsewhere-0123456789abcdef"
		}},
		{"another state", func(t *testing.T, s *apptest.Server) string {
			start(t, s, s.StartSignIn(t))

			return "state-from-elsewhere-0123456789abcdef"
		}},
		{"no state", func(t *testing.T, s *apptest.Server) string {
			start(t, s, s.StartSignIn(t))

			return ""
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			state := tt.state(t, s)

			response := callback(t, s, url.Values{
				"state": {state},
				"code":  {s.Google.Code(ada.Claims())},
			})

			wantErrorPage(t, s, response)

			if len(s.Google.Requests) != 0 {
				t.Error("the code was sent to Google without a matching state")
			}
		})
	}
}

func TestCallbackStateIsSingleUse(t *testing.T) {
	s := apptest.New(t)
	state := start(t, s, "")

	first := callback(t, s, url.Values{
		"state": {state},
		"code":  {s.Google.Code(ada.Claims())},
	})
	wantRedirect(t, first, "/")

	cleared := first.Cookie("__Host-google-state")
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("state cookie = %+v, want it cleared", cleared)
	}

	replay := callback(t, s, url.Values{
		"state": {state},
		"code":  {s.Google.Code(ada.Claims())},
	})

	location := wantRedirect(t, replay, "/error")
	if location.Query().Get("reference") == "" {
		t.Errorf("redirect to %s has no Reference code", location)
	}
}

func TestCallbackChecksTheIDToken(t *testing.T) {
	tests := []struct {
		name  string
		claim string
		value any
	}{
		{"for another app", "aud", "someone-else.apps.googleusercontent.com"},
		{"from another issuer", "iss", "https://evil.example.com"},
		{"expired", "exp", time.Now().Add(-time.Minute).Unix()},
		{"with no subject", "sub", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			id := s.StartSignIn(t)
			claims := ada.Claims()
			claims[tt.claim] = tt.value

			response := signInAtGoogle(t, s, id, claims)

			location := wantErrorPage(t, s, response)
			if location.Query().Get("auth_request_id") != id || location.Query().Get("client_id") != apptest.VocaClientID {
				t.Errorf("redirect to %s, want auth_request_id and client_id, so Try again returns to the Client", location)
			}
		})
	}
}

func TestCallbackWhenGoogleRefusesTheCode(t *testing.T) {
	s := apptest.New(t)
	state := start(t, s, s.StartSignIn(t))

	response := callback(t, s, url.Values{
		"state": {state},
		"code":  {"a-code-google-never-issued"},
	})

	wantErrorPage(t, s, response)
}

func TestCallbackWithAGoogleError(t *testing.T) {
	s := apptest.New(t)
	state := start(t, s, s.StartSignIn(t))

	response := callback(t, s, url.Values{
		"state": {state},
		"error": {"server_error"},
	})

	wantErrorPage(t, s, response)
}

func TestOutcomeNotFound(t *testing.T) {
	tests := []struct {
		name string
		path func(t *testing.T, s *apptest.Server) string
	}{
		{"an unknown Auth Request", func(*testing.T, *apptest.Server) string {
			return "/api/google-outcome?auth_request_id=0b8f3c2e-6a51-4d2f-9a7e-2f1c4b5d6e7f"
		}},
		{"not an id", func(*testing.T, *apptest.Server) string {
			return "/api/google-outcome?auth_request_id=not-an-id"
		}},
		{"an Auth Request with no outcome", func(t *testing.T, s *apptest.Server) string {
			return "/api/google-outcome?auth_request_id=" + s.StartSignIn(t)
		}},
		{"an expired Auth Request", func(t *testing.T, s *apptest.Server) string {
			id := s.StartSignIn(t)
			state := start(t, s, id)
			callback(t, s, url.Values{"state": {state}, "error": {"access_denied"}})
			s.Clock.Advance(31 * time.Minute)

			return "/api/google-outcome?auth_request_id=" + id
		}},
		{"no Auth Request and no cookie", func(*testing.T, *apptest.Server) string {
			return "/api/google-outcome"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			path := tt.path(t, s)

			response := s.GetAPI(t, path)

			if response.StatusCode != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (body %s)", response.StatusCode, response.Body)
			}

			var got outcome
			response.JSON(t, &got)

			if got.Tag != "NotFound" {
				t.Errorf("_tag = %q, want NotFound", got.Tag)
			}
		})
	}
}
