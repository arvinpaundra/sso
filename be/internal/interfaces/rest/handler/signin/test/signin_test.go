package test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
)

const (
	adaEmail    = "ada@example.com"
	adaPassword = "correct horse battery staple"
)

type signedIn struct {
	Redirect string `json:"redirect"`
}

type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Email     string `json:"email"`
	Reference string `json:"reference"`
}

type account struct {
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	PictureURL *string `json:"pictureUrl"`
}

func signIn(t *testing.T, s *apptest.Server, body map[string]any) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/sign-in", body)
}

func wantError(t *testing.T, response apptest.Response, status int, tag string) apiError {
	t.Helper()

	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d (body %s)", response.StatusCode, status, response.Body)
	}

	var got apiError
	response.JSON(t, &got)

	if got.Tag != tag {
		t.Fatalf("_tag = %q, want %q", got.Tag, tag)
	}

	return got
}

func wantNoSessionCookie(t *testing.T, response apptest.Response) {
	t.Helper()

	if response.Cookie("__Host-sid") != nil {
		t.Fatal("a failed sign-in set the SSO Session cookie")
	}
}

func TestSignInReturnsThePersonToTheClient(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
	id := s.StartSignIn(t)

	response := signIn(t, s, map[string]any{
		"authRequestId": id,
		"email":         adaEmail,
		"password":      adaPassword,
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var got signedIn
	response.JSON(t, &got)

	if want := s.URL + "/authorize/callback?id=" + id; got.Redirect != want {
		t.Fatalf("redirect = %q, want %q", got.Redirect, want)
	}

	code := s.CodeFrom(t, got.Redirect)
	claims := s.Exchange(t, code)

	if claims.Subject != ada.Subject {
		t.Errorf("sub = %q, want %q", claims.Subject, ada.Subject)
	}
	if claims.Email != adaEmail {
		t.Errorf("email = %q, want %q", claims.Email, adaEmail)
	}
}

func TestSignInSetsTheSessionCookie(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)

	response := signIn(t, s, map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	cookie := response.Cookie("__Host-sid")
	if cookie == nil {
		t.Fatal("no __Host-sid cookie")
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie = %+v, want Secure, HttpOnly, SameSite=Lax, Path=/", cookie)
	}
	if cookie.Domain != "" {
		t.Errorf("cookie Domain = %q, want host-only", cookie.Domain)
	}
	if len(cookie.Value) < 32 {
		t.Errorf("cookie value has %d characters, want a long random value", len(cookie.Value))
	}

	stored := s.Count(t, `SELECT count(*) FROM sessions WHERE account_id = ? AND id_hash = sha256(?::bytea)`, ada.ID, cookie.Value)
	if stored != 1 {
		t.Errorf("sessions with the cookie's hash = %d, want 1: only the hash is stored", stored)
	}
	if plain := s.Count(t, `SELECT count(*) FROM sessions WHERE id_hash = ?::bytea`, cookie.Value); plain != 0 {
		t.Error("the cookie value is stored as is")
	}
}

func TestSignInOpenedDirectlyGoesHome(t *testing.T) {
	s := apptest.New(t)
	s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)

	response := signIn(t, s, map[string]any{
		"email":    "  ADA@Example.com ",
		"password": adaPassword,
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var got signedIn
	response.JSON(t, &got)

	if got.Redirect != "/" {
		t.Fatalf("redirect = %q, want /", got.Redirect)
	}

	me := s.GetAPI(t, "/api/me")
	if me.StatusCode != http.StatusOK {
		t.Fatalf("/api/me status = %d after signing in, want 200", me.StatusCode)
	}
}

func TestSignInRefusesWrongCredentialsTheSameWay(t *testing.T) {
	tests := []struct {
		name     string
		email    string
		password string
	}{
		{"a wrong password", adaEmail, "wrong password"},
		{"an email with no Account", "nobody@example.com", adaPassword},
		{"an Account with no password", "grace@example.com", adaPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
			s.SeedGoogleAccount(t, "Grace Hopper", "grace@example.com", "google-grace")

			response := signIn(t, s, map[string]any{
				"email":    tt.email,
				"password": tt.password,
			})

			wantError(t, response, http.StatusUnauthorized, "InvalidCredentials")
			wantNoSessionCookie(t, response)
		})
	}
}

func TestSignInLocksAfterFiveWrongPasswords(t *testing.T) {
	s := apptest.New(t)
	s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)

	for range 5 {
		response := signIn(t, s, map[string]any{
			"email":    adaEmail,
			"password": "wrong password",
		})
		wantError(t, response, http.StatusUnauthorized, "InvalidCredentials")
	}

	locked := signIn(t, s, map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	wantError(t, locked, http.StatusTooManyRequests, "TooManyAttempts")
	wantNoSessionCookie(t, locked)

	s.Clock.Advance(15 * time.Minute)

	unlocked := signIn(t, s, map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	if unlocked.StatusCode != http.StatusOK {
		t.Fatalf("status = %d 15 minutes after the 5th wrong password, want 200 (body %s)", unlocked.StatusCode, unlocked.Body)
	}
}

func TestSignInWithAnUnconfirmedEmail(t *testing.T) {
	s := apptest.New(t)
	s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, false)

	response := signIn(t, s, map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	got := wantError(t, response, http.StatusForbidden, "EmailNotConfirmed")
	wantNoSessionCookie(t, response)

	if got.Email != adaEmail {
		t.Errorf("email = %q, want %q", got.Email, adaEmail)
	}
}

func TestSignInWithAnUnconfirmedEmailAndAWrongPassword(t *testing.T) {
	s := apptest.New(t)
	s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, false)

	response := signIn(t, s, map[string]any{
		"email":    adaEmail,
		"password": "wrong password",
	})

	wantError(t, response, http.StatusUnauthorized, "InvalidCredentials")
}

func TestSignInForAnAuthRequestThatEnded(t *testing.T) {
	tests := []struct {
		name string
		id   func(t *testing.T, s *apptest.Server) string
	}{
		{"expired", func(t *testing.T, s *apptest.Server) string {
			id := s.StartSignIn(t)
			s.Clock.Advance(31 * time.Minute)

			return id
		}},
		{"unknown", func(*testing.T, *apptest.Server) string {
			return "0b8f3c2e-6a51-4d2f-9a7e-2f1c4b5d6e7f"
		}},
		{"not an id", func(*testing.T, *apptest.Server) string {
			return "not-an-id"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)

			response := signIn(t, s, map[string]any{
				"authRequestId": tt.id(t, s),
				"email":         adaEmail,
				"password":      adaPassword,
			})

			wantError(t, response, http.StatusGone, "AuthRequestExpired")
		})
	}
}

func TestSignInRefusesABodyTheContractRefuses(t *testing.T) {
	tests := []struct {
		name string
		body map[string]any
	}{
		{"no email", map[string]any{"password": adaPassword}},
		{"no password", map[string]any{"email": adaEmail}},
		{"an empty password", map[string]any{"email": adaEmail, "password": ""}},
		{"an invalid email", map[string]any{"email": "ada.example.com", "password": adaPassword}},
		{"an email over 254 characters", map[string]any{"email": strings.Repeat("a", 243) + "@example.com", "password": adaPassword}},
		{"a password over 72 bytes", map[string]any{"email": adaEmail, "password": strings.Repeat("é", 37)}},
		{"an empty auth request id", map[string]any{"authRequestId": "", "email": adaEmail, "password": adaPassword}},
		{"a number for the email", map[string]any{"email": 7, "password": adaPassword}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)

			response := signIn(t, s, tt.body)

			if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
				t.Fatalf("status = %d, body %q, want an empty 400", response.StatusCode, response.Body)
			}

			if n := s.Count(t, `SELECT count(*) FROM sign_in_failures`); n != 0 {
				t.Errorf("sign-in failures = %d, want 0: a refused body is not a sign-in", n)
			}
		})
	}
}

func TestSignInRefusesMalformedJSON(t *testing.T) {
	s := apptest.New(t)

	request, err := http.NewRequest(http.MethodPost, s.URL+"/api/sign-in", strings.NewReader(`{"email":`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", s.URL)

	response := s.Do(t, s.Browser, request)

	if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
		t.Fatalf("status = %d, body %q, want an empty 400", response.StatusCode, response.Body)
	}
}

func TestMeShowsTheSignedInAccount(t *testing.T) {
	s := apptest.New(t)
	grace := s.SeedGoogleAccount(t, "Grace Hopper", "grace@example.com", "google-grace")
	if err := s.DB.Exec(`UPDATE accounts SET picture_url = 'https://lh3.googleusercontent.com/grace' WHERE id = ?`, grace.ID).Error; err != nil {
		t.Fatal(err)
	}
	now := s.Clock.Now()
	s.SeedSession(t, grace.ID, now, now)

	response := s.GetAPI(t, "/api/me")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var got account
	response.JSON(t, &got)

	if got.Name != "Grace Hopper" || got.Email != "grace@example.com" {
		t.Errorf("account = %+v, want Grace Hopper, grace@example.com", got)
	}
	if got.PictureURL == nil || *got.PictureURL != "https://lh3.googleusercontent.com/grace" {
		t.Errorf("pictureUrl = %v, want the Google picture", got.PictureURL)
	}
}

func TestMeWithNoPicture(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	response := s.GetAPI(t, "/api/me")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}
	if !strings.Contains(string(response.Body), `"pictureUrl":null`) {
		t.Errorf("body %s, want pictureUrl null", response.Body)
	}
}

func TestMeWithoutALiveSession(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, s *apptest.Server, accountID int64)
	}{
		{"no cookie", func(*testing.T, *apptest.Server, int64) {}},
		{"an unknown cookie", func(t *testing.T, s *apptest.Server, _ int64) {
			s.SetSessionCookie(t, "not-a-session")
		}},
		{"idle for 7 days", func(t *testing.T, s *apptest.Server, accountID int64) {
			now := s.Clock.Now()
			s.SeedSession(t, accountID, now.Add(-8*24*time.Hour), now.Add(-7*24*time.Hour))
		}},
		{"started 30 days ago", func(t *testing.T, s *apptest.Server, accountID int64) {
			now := s.Clock.Now()
			s.SeedSession(t, accountID, now.Add(-30*24*time.Hour), now.Add(-time.Hour))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
			tt.seed(t, s, ada.ID)

			response := s.GetAPI(t, "/api/me")

			wantError(t, response, http.StatusUnauthorized, "NotSignedIn")
		})
	}
}

func TestMeDoesNotExtendTheSession(t *testing.T) {
	s := apptest.New(t)
	ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
	now := s.Clock.Now()
	lastUsed := now.Add(-6 * 24 * time.Hour)
	id := s.SeedSession(t, ada.ID, lastUsed, lastUsed)

	response := s.GetAPI(t, "/api/me")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND last_used_at = ?`, id, lastUsed); n != 1 {
		t.Fatal("/api/me moved the session's last use: only a Client sign-in extends it")
	}
}
