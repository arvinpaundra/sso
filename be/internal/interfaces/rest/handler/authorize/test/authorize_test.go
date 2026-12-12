package test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
)

const (
	notesCallback = "https://notes.example.com/callback"
	day           = 24 * time.Hour
)

func params(change func(url.Values)) url.Values {
	p := apptest.AuthorizeParams()
	change(p)

	return p
}

func wantInvalidLink(t *testing.T, s *apptest.Server, response apptest.Response) {
	t.Helper()

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}

	location := response.Location(t)
	if location.Host != "" && location.String() != s.URL+location.RequestURI() {
		t.Fatalf("redirect to %s, want our own host", location)
	}
	if location.Path != "/invalid-link" {
		t.Fatalf("redirect to %s, want /invalid-link", location)
	}
	if location.Query().Get("reference") == "" {
		t.Errorf("redirect to %s has no Reference code", location)
	}
	if n := s.Count(t, `SELECT count(*) FROM auth_requests`); n != 0 {
		t.Errorf("auth requests = %d, want 0", n)
	}
}

func wantSignInPage(t *testing.T, response apptest.Response) {
	t.Helper()

	location := response.Location(t)
	if location.Path != "/login" {
		t.Fatalf("redirect to %s, want the sign-in page", location)
	}
	if location.Query().Get("auth_request_id") == "" || location.Query().Get("client_id") != apptest.VocaClientID {
		t.Errorf("redirect to %s, want auth_request_id and client_id", location)
	}
}

// wantSilentSignIn follows a silent sign-in to Voca and returns the Subject Voca receives.
func wantSilentSignIn(t *testing.T, s *apptest.Server, response apptest.Response) string {
	t.Helper()

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %s)", response.StatusCode, response.Body)
	}

	location := response.Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want the provider's callback with no page shown", location)
	}

	return s.Exchange(t, s.CodeFrom(t, location.String())).Subject
}

func wantLoginRequired(t *testing.T, response apptest.Response) {
	t.Helper()

	location := response.Location(t)
	if !strings.HasPrefix(location.String(), apptest.VocaCallback+"?") {
		t.Fatalf("redirect to %s, want Voca's callback", location)
	}
	if location.Query().Get("error") != "login_required" {
		t.Errorf("error = %q, want login_required", location.Query().Get("error"))
	}
	if location.Query().Get("state") != "state-123" {
		t.Errorf("state = %q, want state-123", location.Query().Get("state"))
	}
	if location.Query().Get("code") != "" {
		t.Error("a Person with no SSO Session was given a code")
	}
}

func TestAuthorizeRefusesAnUnknownClientOrReturnAddress(t *testing.T) {
	tests := []struct {
		name   string
		change func(url.Values)
	}{
		{"an unregistered Client", func(p url.Values) { p.Set("client_id", "unknown") }},
		{"no Client", func(p url.Values) { p.Del("client_id") }},
		{"an unregistered return address", func(p url.Values) { p.Set("redirect_uri", "https://evil.example.com/callback") }},
		{"a return address with an extra path", func(p url.Values) { p.Set("redirect_uri", apptest.VocaCallback+"/x") }},
		{"a return address with a query", func(p url.Values) { p.Set("redirect_uri", apptest.VocaCallback+"?next=/") }},
		{"no return address", func(p url.Values) { p.Del("redirect_uri") }},
		{"another Client's return address", func(p url.Values) { p.Set("redirect_uri", notesCallback) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			s.SeedClient(t, "notes", "Notes", "notes-secret-0123456789abcdefghijklmn", notesCallback)

			response := s.Authorize(t, params(tt.change))

			wantInvalidLink(t, s, response)
		})
	}
}

func TestAuthorizeRefusesAnUnknownClientEvenWhenSignedIn(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	response := s.Authorize(t, params(func(p url.Values) {
		p.Set("redirect_uri", "https://evil.example.com/callback")
		p.Set("prompt", "none")
	}))

	wantInvalidLink(t, s, response)
}

func TestAuthorizeWithNoSessionShowsTheSignInPage(t *testing.T) {
	s := apptest.New(t)

	response := s.Authorize(t, apptest.AuthorizeParams())

	wantSignInPage(t, response)
}

func TestAuthorizeSignsInSilentlyWithALiveSession(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	now := s.Clock.Now()
	sessionID := s.SeedSession(t, ada.ID, now.Add(-3*day), now.Add(-2*day))

	response := s.Authorize(t, apptest.AuthorizeParams())

	if got := wantSilentSignIn(t, s, response); got != ada.Subject {
		t.Errorf("sub = %q, want %q", got, ada.Subject)
	}

	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND last_used_at = ?`, sessionID, now); n != 1 {
		t.Error("the Client sign-in did not extend the SSO Session's idle limit")
	}
	if n := s.Count(t, `SELECT count(*) FROM connections WHERE account_id = ? AND client_id = ?`, ada.ID, s.VocaID); n != 1 {
		t.Error("the Client sign-in did not record the Connection")
	}
}

func TestAuthorizeSignsInSilentlyAtASecondClient(t *testing.T) {
	s := apptest.New(t)
	notesID := s.SeedClient(t, "notes", "Notes", "notes-secret-0123456789abcdefghijklmn", notesCallback)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	wantSilentSignIn(t, s, s.Authorize(t, apptest.AuthorizeParams()))

	response := s.Authorize(t, params(func(p url.Values) {
		p.Set("client_id", "notes")
		p.Set("redirect_uri", notesCallback)
	}))

	location := response.Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want the provider's callback with no page shown", location)
	}

	toNotes := s.Get(t, location.String()).Location(t)
	if !strings.HasPrefix(toNotes.String(), notesCallback+"?") || toNotes.Query().Get("code") == "" {
		t.Fatalf("redirect to %s, want Notes' callback with a code", toNotes)
	}

	if n := s.Count(t, `SELECT count(*) FROM connections WHERE account_id = ?`, ada.ID); n != 2 {
		t.Errorf("connections = %d, want one per Client", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM connections WHERE client_id = ?`, notesID); n != 1 {
		t.Errorf("Notes connections = %d, want 1", n)
	}
}

func TestAuthorizeWithASessionThatEnded(t *testing.T) {
	tests := []struct {
		name     string
		started  time.Duration
		lastUsed time.Duration
	}{
		{"idle for 7 days", 8 * day, 7 * day},
		{"started 30 days ago", 30 * day, time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
			now := s.Clock.Now()
			s.SeedSession(t, ada.ID, now.Add(-tt.started), now.Add(-tt.lastUsed))

			wantSignInPage(t, s.Authorize(t, apptest.AuthorizeParams()))

			silent := s.Authorize(t, params(func(p url.Values) { p.Set("prompt", "none") }))
			wantLoginRequired(t, silent)
		})
	}
}

func TestAuthorizeSilentCheckWithNoSession(t *testing.T) {
	s := apptest.New(t)

	response := s.Authorize(t, params(func(p url.Values) { p.Set("prompt", "none") }))

	wantLoginRequired(t, response)
}

func TestAuthorizeSilentCheckWithALiveSession(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	response := s.Authorize(t, params(func(p url.Values) { p.Set("prompt", "none") }))

	if got := wantSilentSignIn(t, s, response); got != ada.Subject {
		t.Errorf("sub = %q, want %q", got, ada.Subject)
	}
}

func TestAuthorizeAskingToSignInAgain(t *testing.T) {
	tests := []struct {
		name   string
		change func(url.Values)
		silent bool
	}{
		{"prompt=login", func(p url.Values) { p.Set("prompt", "login") }, false},
		{"max_age shorter than the session", func(p url.Values) { p.Set("max_age", "3600") }, false},
		{"max_age longer than the session", func(p url.Values) { p.Set("max_age", "86400") }, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
			now := s.Clock.Now()
			s.SeedSession(t, ada.ID, now.Add(-2*time.Hour), now.Add(-time.Hour))

			response := s.Authorize(t, params(tt.change))

			if tt.silent {
				wantSilentSignIn(t, s, response)
			} else {
				wantSignInPage(t, response)
			}
		})
	}
}

func TestSignInOnThePageRecordsTheClientSignIn(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	id := s.StartSignIn(t)

	// The sign-in page completed the Auth Request with a new SSO Session.
	now := s.Clock.Now()
	sessionID := s.SeedSession(t, ada.ID, now.Add(-time.Minute), now.Add(-time.Minute))
	err := s.DB.Exec(
		`UPDATE auth_requests SET done = true, account_id = ?, session_id = ?, auth_time = ? WHERE id = ?`,
		ada.ID,
		sessionID,
		now,
		id,
	).Error
	if err != nil {
		t.Fatal(err)
	}

	claims := s.Exchange(t, s.CodeFrom(t, s.URL+"/authorize/callback?id="+id))

	if claims.Subject != ada.Subject {
		t.Errorf("sub = %q, want %q", claims.Subject, ada.Subject)
	}
	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND last_used_at = ?`, sessionID, now); n != 1 {
		t.Error("the Client sign-in did not extend the SSO Session's idle limit")
	}
	if n := s.Count(t, `SELECT count(*) FROM connections WHERE account_id = ? AND client_id = ?`, ada.ID, s.VocaID); n != 1 {
		t.Error("the Client sign-in did not record the Connection")
	}
}
