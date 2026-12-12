package test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

const (
	adaName     = "Ada Lovelace"
	adaEmail    = "ada@example.com"
	oldPassword = "the old password"
	newPassword = "the new password"
	vocaLogin   = "https://voca.example.com/login"
)

var vocaBrand = identity.Brand{
	Name:    "Voca",
	LogoURL: "https://voca.example.com/icon.svg",
}

type emailBody struct {
	Email string `json:"email"`
}

type signedIn struct {
	Redirect string `json:"redirect"`
}

type apiError struct {
	Tag string `json:"_tag"`
}

func seedAda(t *testing.T, s *apptest.Server) apptest.Account {
	t.Helper()

	return s.SeedPasswordAccount(t, adaName, adaEmail, oldPassword, true)
}

func sendLink(t *testing.T, s *apptest.Server, email, authRequestID string) apptest.Response {
	t.Helper()

	body := map[string]any{"email": email}
	if authRequestID != "" {
		body["authRequestId"] = authRequestID
	}

	return s.PostAPI(t, "/api/reset-links", body)
}

func check(t *testing.T, s *apptest.Server, token string) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/reset-links/check", map[string]any{"token": token})
}

func reset(t *testing.T, s *apptest.Server, token, password string) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/reset-password", map[string]any{
		"token":    token,
		"password": password,
	})
}

func signIn(t *testing.T, s *apptest.Server, password string) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/sign-in", map[string]any{
		"email":    adaEmail,
		"password": password,
	})
}

func wantStatus(t *testing.T, response apptest.Response, want int) {
	t.Helper()

	if response.StatusCode != want {
		t.Fatalf("status = %d, want %d (body %s)", response.StatusCode, want, response.Body)
	}
}

func wantEmail(t *testing.T, response apptest.Response, want string) {
	t.Helper()

	wantStatus(t, response, http.StatusOK)

	var got emailBody
	response.JSON(t, &got)

	if got.Email != want {
		t.Fatalf("email = %q, want %q", got.Email, want)
	}
}

func wantSignedIn(t *testing.T, response apptest.Response) string {
	t.Helper()

	wantStatus(t, response, http.StatusOK)

	if response.Cookie("__Host-sid") == nil {
		t.Fatal("the reset set no SSO Session cookie")
	}

	var got signedIn
	response.JSON(t, &got)

	return got.Redirect
}

func wantLinkExpired(t *testing.T, response apptest.Response) {
	t.Helper()

	wantStatus(t, response, http.StatusGone)

	var got apiError
	response.JSON(t, &got)

	if got.Tag != "ResetLinkExpired" {
		t.Fatalf("_tag = %q, want ResetLinkExpired", got.Tag)
	}

	if response.Cookie("__Host-sid") != nil {
		t.Error("an expired link set the SSO Session cookie")
	}
}

// askForLink asks for a Reset Link for Ada, waits for its email and returns the token.
func askForLink(t *testing.T, s *apptest.Server, authRequestID string) string {
	t.Helper()

	wantEmail(t, sendLink(t, s, adaEmail, authRequestID), adaEmail)
	s.Settle(t)

	return s.LastResetToken(t)
}

func TestResetLinkIsSentToAPasswordAccount(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	id := s.StartSignIn(t)

	wantEmail(t, sendLink(t, s, "Ada@Example.com", id), adaEmail)
	s.Settle(t)

	token := s.LastResetToken(t)
	if len(token) < 43 {
		t.Errorf("token has %d characters, want at least 32 random bytes", len(token))
	}

	sent := s.Mail.PasswordResets()
	if len(sent) != 1 {
		t.Fatalf("password reset emails = %d, want 1", len(sent))
	}
	if sent[0].To != adaEmail || sent[0].Name != adaName || sent[0].Brand != vocaBrand {
		t.Errorf("password reset email = %+v, want to %s, for %s, with Voca's brand", sent[0], adaEmail, adaName)
	}

	want := s.URL + "/new-password?auth_request_id=" + id + "&client_id=" + apptest.VocaClientID + "#" + token
	if sent[0].Link != want {
		t.Errorf("link = %q, want %q", sent[0].Link, want)
	}

	stored := s.Count(t,
		`SELECT count(*) FROM password_resets
		 WHERE token_hash = sha256(?::bytea) AND client_id = ? AND auth_request_id = ?
		   AND expires_at = created_at + interval '1 hour' AND used_at IS NULL AND revoked_at IS NULL`,
		token,
		s.VocaID,
		id,
	)
	if stored != 1 {
		t.Errorf("Reset Links with the token's hash, Voca and the Auth Request = %d, want 1", stored)
	}
}

func TestResetLinkWithoutALiveAuthRequestHasNoClient(t *testing.T) {
	tests := []struct {
		name          string
		authRequestID func(*testing.T, *apptest.Server) string
	}{
		{
			name:          "opened directly",
			authRequestID: func(*testing.T, *apptest.Server) string { return "" },
		},
		{
			name: "auth request expired",
			authRequestID: func(t *testing.T, s *apptest.Server) string {
				id := s.StartSignIn(t)
				s.Clock.Advance(31 * time.Minute)

				return id
			},
		},
		{
			name:          "unknown auth request",
			authRequestID: func(*testing.T, *apptest.Server) string { return "00000000-0000-4000-8000-000000000000" },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			seedAda(t, s)

			token := askForLink(t, s, tt.authRequestID(t, s))

			sent := s.Mail.PasswordResets()
			if sent[0].Brand != (identity.Brand{}) {
				t.Errorf("brand = %+v, want none", sent[0].Brand)
			}
			if want := s.URL + "/new-password#" + token; sent[0].Link != want {
				t.Errorf("link = %q, want %q", sent[0].Link, want)
			}
		})
	}
}

func TestSendingAnswersTheSameForEveryEmail(t *testing.T) {
	tests := []struct {
		name   string
		seed   func(*testing.T, *apptest.Server)
		links  int
		google int
	}{
		{
			name:  "password account",
			seed:  func(t *testing.T, s *apptest.Server) { seedAda(t, s) },
			links: 1,
		},
		{
			name: "unconfirmed password account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedPasswordAccount(t, adaName, adaEmail, oldPassword, false)
			},
			links: 1,
		},
		{
			name: "google account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedGoogleAccount(t, adaName, adaEmail, "google-ada")
			},
			google: 1,
		},
		{
			name: "a password account and a google account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedGoogleAccount(t, adaName, adaEmail, "google-ada")
				seedAda(t, s)
			},
			links: 1,
		},
		{
			name: "no account",
			seed: func(*testing.T, *apptest.Server) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			tt.seed(t, s)

			response := sendLink(t, s, adaEmail, "")
			wantEmail(t, response, adaEmail)

			if got, want := strings.TrimSpace(string(response.Body)), `{"email":"`+adaEmail+`"}`; got != want {
				t.Errorf("body = %s, want %s", got, want)
			}

			s.Settle(t)

			if n := len(s.Mail.PasswordResets()); n != tt.links {
				t.Errorf("password reset emails = %d, want %d", n, tt.links)
			}
			if n := len(s.Mail.GoogleAccounts()); n != tt.google {
				t.Errorf("google account emails = %d, want %d", n, tt.google)
			}
		})
	}
}

// A provider that takes long must not make the answer late: its time would tell which emails have an Account.
func TestSendingAnswersBeforeTheEmailIsSent(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)

	s.Mail.Hold = make(chan struct{})

	// The email is let go after a while, so that a server that waits for it fails the test, not hangs it.
	var released atomic.Bool
	release := time.AfterFunc(3*time.Second, func() {
		released.Store(true)
		close(s.Mail.Hold)
	})

	wantEmail(t, sendLink(t, s, adaEmail, ""), adaEmail)

	if released.Load() {
		t.Error("the answer waited for the email")
	}

	if release.Stop() {
		close(s.Mail.Hold)
	}
	s.Settle(t)

	if n := len(s.Mail.PasswordResets()); n != 1 {
		t.Fatalf("password reset emails = %d, want 1", n)
	}
}

func TestAFailedSendIsLoggedAndNotShown(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	s.Mail.Fail = errors.New("resend is down")

	wantEmail(t, sendLink(t, s, adaEmail, ""), adaEmail)
	s.Settle(t)

	if logged := strings.Join(s.Errors(), "\n"); !strings.Contains(logged, "resend is down") {
		t.Errorf("logged errors = %q, want the failed send", logged)
	}
}

func TestGoogleAccountStaysWithoutAPassword(t *testing.T) {
	s := apptest.New(t)
	s.SeedGoogleAccount(t, adaName, adaEmail, "google-ada")
	id := s.StartSignIn(t)

	wantEmail(t, sendLink(t, s, adaEmail, id), adaEmail)
	s.Settle(t)

	sent := s.Mail.GoogleAccounts()
	if len(sent) != 1 {
		t.Fatalf("google account emails = %d, want 1; server errors: %v", len(sent), s.Errors())
	}
	if sent[0].To != adaEmail || sent[0].Name != adaName || sent[0].Brand != vocaBrand {
		t.Errorf("google account email = %+v, want to %s, for %s, with Voca's brand", sent[0], adaEmail, adaName)
	}
	if want := s.URL + "/login?auth_request_id=" + id + "&client_id=" + apptest.VocaClientID; sent[0].SignInLink != want {
		t.Errorf("sign-in link = %q, want %q", sent[0].SignInLink, want)
	}

	if n := s.Count(t, `SELECT count(*) FROM password_resets WHERE token_hash IS NOT NULL`); n != 0 {
		t.Errorf("Reset Links with a token = %d, want 0", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM accounts WHERE password_hash IS NOT NULL`); n != 0 {
		t.Errorf("Accounts with a password = %d, want 0", n)
	}

	wantStatus(t, signIn(t, s, newPassword), http.StatusUnauthorized)
}

func TestSendingAtMostOnceAMinute(t *testing.T) {
	tests := []struct {
		name string
		seed func(*testing.T, *apptest.Server)
		sent func(*apptest.Server) int
	}{
		{
			name: "password account",
			seed: func(t *testing.T, s *apptest.Server) { seedAda(t, s) },
			sent: func(s *apptest.Server) int { return len(s.Mail.PasswordResets()) },
		},
		{
			name: "google account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedGoogleAccount(t, adaName, adaEmail, "google-ada")
			},
			sent: func(s *apptest.Server) int { return len(s.Mail.GoogleAccounts()) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			tt.seed(t, s)

			steps := []struct {
				wait time.Duration
				want int
			}{
				{0, 1},
				{59 * time.Second, 1},
				{time.Second, 2},
			}

			for _, step := range steps {
				s.Clock.Advance(step.wait)

				wantEmail(t, sendLink(t, s, adaEmail, ""), adaEmail)
				s.Settle(t)

				if got := tt.sent(s); got != step.want {
					t.Fatalf("emails sent = %d, want %d after waiting %s more", got, step.want, step.wait)
				}
			}
		})
	}
}

func TestNewLinkReplacesTheEarlierOne(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	first := askForLink(t, s, "")

	s.Clock.Advance(time.Minute)

	second := askForLink(t, s, "")
	if second == first {
		t.Fatal("the new link has the same token as the first")
	}

	wantLinkExpired(t, check(t, s, first))
	wantLinkExpired(t, reset(t, s, first, newPassword))
	wantSignedIn(t, reset(t, s, second, newPassword))
}

func TestCheckDoesNotUseTheLink(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	token := askForLink(t, s, "")

	for range 2 {
		response := check(t, s, token)
		wantEmail(t, response, adaEmail)

		if response.Cookie("__Host-sid") != nil {
			t.Error("checking a link set the SSO Session cookie")
		}
	}

	wantSignedIn(t, reset(t, s, token, newPassword))
}

func TestResetChangesThePassword(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)

	if redirect := wantSignedIn(t, reset(t, s, askForLink(t, s, ""), newPassword)); redirect != "/" {
		t.Errorf("redirect = %q, want / with no Client", redirect)
	}

	wantStatus(t, s.GetAPI(t, "/api/me"), http.StatusOK)
	wantStatus(t, signIn(t, s, oldPassword), http.StatusUnauthorized)
	wantStatus(t, signIn(t, s, newPassword), http.StatusOK)
}

func TestResetConfirmsTheEmail(t *testing.T) {
	s := apptest.New(t)

	signUp := s.PostAPI(t, "/api/sign-up", map[string]any{
		"name":     adaName,
		"email":    adaEmail,
		"password": oldPassword,
	})
	wantStatus(t, signUp, http.StatusOK)
	confirmation := s.LastToken(t)

	wantSignedIn(t, reset(t, s, askForLink(t, s, ""), newPassword))

	confirmed := s.Count(t, `SELECT count(*) FROM accounts WHERE email = ? AND email_confirmed_at IS NOT NULL`, adaEmail)
	if confirmed != 1 {
		t.Errorf("confirmed Accounts = %d, want 1", confirmed)
	}

	// The unused Confirmation Link would still sign someone in, so the reset ends it too.
	stale := s.PostAPI(t, "/api/confirm-email", map[string]any{"token": confirmation})
	wantStatus(t, stale, http.StatusGone)
}

func TestResetEndsEverySession(t *testing.T) {
	s := apptest.New(t)
	ada := seedAda(t, s)
	grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", oldPassword, true)
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL(apptest.VocaClientID))

	now := s.Clock.Now()
	graceSession := s.SeedSession(t, grace.ID, now, now)
	laptop := s.SeedSession(t, ada.ID, now, now)
	phone := s.SeedSession(t, ada.ID, now, now)

	for _, id := range []int64{graceSession, laptop, phone} {
		err := s.DB.Exec(
			`INSERT INTO session_clients (session_id, client_id, first_signed_in_at) VALUES (?, ?, ?)`,
			id,
			s.VocaID,
			now,
		).Error
		if err != nil {
			t.Fatal(err)
		}
	}

	wantSignedIn(t, reset(t, s, askForLink(t, s, ""), newPassword))

	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id IN (?, ?) AND revoked_at IS NULL`, laptop, phone); n != 0 {
		t.Errorf("Ada's earlier SSO Sessions still live = %d, want 0", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE account_id = ? AND revoked_at IS NULL`, ada.ID); n != 1 {
		t.Errorf("Ada's live SSO Sessions = %d, want only the one the reset started", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND revoked_at IS NULL`, graceSession); n != 1 {
		t.Error("the reset ended another Account's SSO Session")
	}

	owed := s.Count(t,
		`SELECT count(*) FROM logout_deliveries d JOIN sessions s ON s.sid = d.sid
		 WHERE s.id IN (?, ?) AND d.client_id = ? AND d.account_id = ?`,
		laptop,
		phone,
		s.VocaID,
		ada.ID,
	)
	if owed != 2 {
		t.Errorf("Logout Deliveries for Ada's ended sessions = %d, want 2", owed)
	}
	if n := s.Count(t, `SELECT count(*) FROM logout_deliveries`); n != 2 {
		t.Errorf("Logout Deliveries = %d, want 2", n)
	}
}

// The sessions end in the transaction that saves the password, so neither can happen alone.
func TestResetIsAllOrNothing(t *testing.T) {
	s := apptest.New(t)
	ada := seedAda(t, s)
	s.SeedSession(t, ada.ID, s.Clock.Now(), s.Clock.Now())
	token := askForLink(t, s, "")

	refuse := []string{
		`CREATE FUNCTION refuse_revoke() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`,
		`CREATE TRIGGER refuse_revoke BEFORE UPDATE ON sessions FOR EACH ROW EXECUTE FUNCTION refuse_revoke()`,
	}
	allow := func() {
		if err := s.DB.Exec(`DROP FUNCTION IF EXISTS refuse_revoke() CASCADE`).Error; err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(allow)

	for _, statement := range refuse {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	response := reset(t, s, token, newPassword)
	wantStatus(t, response, http.StatusInternalServerError)

	if response.Cookie("__Host-sid") != nil {
		t.Error("a failed reset set the SSO Session cookie")
	}

	allow()

	wantStatus(t, signIn(t, s, newPassword), http.StatusUnauthorized)
	wantStatus(t, signIn(t, s, oldPassword), http.StatusOK)
	wantSignedIn(t, reset(t, s, token, newPassword))
}

func TestResetLiftsTheLock(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)

	for range identity.MaxSignInFailures {
		wantStatus(t, signIn(t, s, "a wrong password"), http.StatusUnauthorized)
	}
	wantStatus(t, signIn(t, s, oldPassword), http.StatusTooManyRequests)

	wantSignedIn(t, reset(t, s, askForLink(t, s, ""), newPassword))

	wantStatus(t, signIn(t, s, newPassword), http.StatusOK)

	if n := s.Count(t, `SELECT count(*) FROM sign_in_failures WHERE cleared_at IS NOT NULL`); n != identity.MaxSignInFailures {
		t.Errorf("cleared Sign-in Failures = %d, want %d: they are kept, not deleted", n, identity.MaxSignInFailures)
	}
}

func TestResetReturnsToTheClient(t *testing.T) {
	t.Run("through the Auth Request while it is live", func(t *testing.T) {
		s := apptest.New(t)
		ada := seedAda(t, s)
		id := s.StartSignIn(t)

		redirect := wantSignedIn(t, reset(t, s, askForLink(t, s, id), newPassword))

		if want := s.URL + "/authorize/callback?id=" + id; redirect != want {
			t.Fatalf("redirect = %q, want %q", redirect, want)
		}

		if claims := s.Exchange(t, s.CodeFrom(t, redirect)); claims.Subject != ada.Subject {
			t.Errorf("sub = %q, want %q", claims.Subject, ada.Subject)
		}
	})

	t.Run("through its initiate login URI once the Auth Request expired", func(t *testing.T) {
		s := apptest.New(t)
		seedAda(t, s)

		if err := s.DB.Exec(`UPDATE clients SET initiate_login_uri = ? WHERE id = ?`, vocaLogin, s.VocaID).Error; err != nil {
			t.Fatal(err)
		}

		token := askForLink(t, s, s.StartSignIn(t))
		s.Clock.Advance(31 * time.Minute)

		redirect := wantSignedIn(t, reset(t, s, token, newPassword))

		if want := vocaLogin + "?iss=" + url.QueryEscape(s.URL); redirect != want {
			t.Fatalf("redirect = %q, want %q", redirect, want)
		}
	})

	t.Run("home when the Client registered none", func(t *testing.T) {
		s := apptest.New(t)
		seedAda(t, s)

		token := askForLink(t, s, s.StartSignIn(t))
		s.Clock.Advance(31 * time.Minute)

		if redirect := wantSignedIn(t, reset(t, s, token, newPassword)); redirect != "/" {
			t.Fatalf("redirect = %q, want /", redirect)
		}
	})
}

func TestLinkWorksOnce(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	token := askForLink(t, s, "")

	wantSignedIn(t, reset(t, s, token, newPassword))

	wantLinkExpired(t, check(t, s, token))
	wantLinkExpired(t, reset(t, s, token, "another new password"))
	wantStatus(t, signIn(t, s, newPassword), http.StatusOK)
}

func TestLinkExpiresAfterAnHour(t *testing.T) {
	s := apptest.New(t)
	seedAda(t, s)
	token := askForLink(t, s, "")

	s.Clock.Advance(time.Hour - time.Second)
	wantEmail(t, check(t, s, token), adaEmail)

	s.Clock.Advance(time.Second)
	wantLinkExpired(t, check(t, s, token))
	wantLinkExpired(t, reset(t, s, token, newPassword))
	wantStatus(t, signIn(t, s, oldPassword), http.StatusOK)
}

func TestUnknownLinkIsExpired(t *testing.T) {
	s := apptest.New(t)

	wantLinkExpired(t, check(t, s, "this-token-was-never-sent"))
	wantLinkExpired(t, reset(t, s, "this-token-was-never-sent", newPassword))
}

func TestInvalidDetailsAreRefused(t *testing.T) {
	long := strings.Repeat("a", 129)

	tests := []struct {
		name string
		path string
		body func(token string) map[string]any
	}{
		{"send: empty email", "/api/reset-links", func(string) map[string]any { return map[string]any{"email": ""} }},
		{"send: invalid email", "/api/reset-links", func(string) map[string]any { return map[string]any{"email": "ada@example"} }},
		{"send: no email", "/api/reset-links", func(string) map[string]any { return map[string]any{} }},
		{"send: null auth request", "/api/reset-links", func(string) map[string]any {
			return map[string]any{"email": adaEmail, "authRequestId": nil}
		}},
		{"check: no token", "/api/reset-links/check", func(string) map[string]any { return map[string]any{} }},
		{"check: token over 128 characters", "/api/reset-links/check", func(string) map[string]any {
			return map[string]any{"token": long}
		}},
		{"reset: no token", "/api/reset-password", func(string) map[string]any { return map[string]any{"password": newPassword} }},
		{"reset: no password", "/api/reset-password", func(token string) map[string]any { return map[string]any{"token": token} }},
		{"reset: 7 characters in 14 bytes", "/api/reset-password", func(token string) map[string]any {
			return map[string]any{"token": token, "password": strings.Repeat("é", 7)}
		}},
		{"reset: over 72 bytes", "/api/reset-password", func(token string) map[string]any {
			return map[string]any{"token": token, "password": strings.Repeat("a", 73)}
		}},
	}

	s := apptest.New(t)
	seedAda(t, s)
	token := askForLink(t, s, "")
	s.Clock.Advance(time.Minute)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := s.PostAPI(t, tt.path, tt.body(token))

			if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
				t.Fatalf("status = %d, body %q, want an empty 400", response.StatusCode, response.Body)
			}
		})
	}

	s.Settle(t)

	if n := len(s.Mail.PasswordResets()); n != 1 {
		t.Errorf("password reset emails = %d, want only the first", n)
	}

	wantEmail(t, check(t, s, token), adaEmail)
	wantStatus(t, signIn(t, s, oldPassword), http.StatusOK)
}
