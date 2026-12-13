package test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	infraidentity "github.com/arvinpaundra/sso/internal/infrastructure/identity"
)

const (
	adaName     = "Ada Lovelace"
	adaEmail    = "ada@example.com"
	adaPassword = "correct horse battery staple"
	vocaLogo    = "https://voca.example.com/icon.svg"
	vocaLogin   = "https://voca.example.com/login"
)

var vocaBrand = identity.Brand{
	Name:    "Voca",
	LogoURL: vocaLogo,
}

type linkSent struct {
	Email string `json:"email"`
}

type signedIn struct {
	Redirect string `json:"redirect"`
}

type apiError struct {
	Tag     string  `json:"_tag"`
	Message string  `json:"message"`
	Email   *string `json:"email"`
	State   string  `json:"state"`
}

func signUp(t *testing.T, s *apptest.Server, body map[string]any) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/sign-up", body)
}

func confirm(t *testing.T, s *apptest.Server, token string) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/confirm-email", map[string]any{"token": token})
}

func sendLink(t *testing.T, s *apptest.Server, body map[string]any) apptest.Response {
	t.Helper()

	return s.PostAPI(t, "/api/confirmation-links", body)
}

func adaSignUp(authRequestID string) map[string]any {
	body := map[string]any{
		"name":     adaName,
		"email":    adaEmail,
		"password": adaPassword,
	}

	if authRequestID != "" {
		body["authRequestId"] = authRequestID
	}

	return body
}

func wantLinkSent(t *testing.T, response apptest.Response, email string) {
	t.Helper()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var got linkSent
	response.JSON(t, &got)

	if got.Email != email {
		t.Fatalf("email = %q, want %q", got.Email, email)
	}
}

func wantSignedIn(t *testing.T, response apptest.Response) string {
	t.Helper()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	if response.Cookie("__Host-sid") == nil {
		t.Fatal("confirming the email set no SSO Session cookie")
	}

	var got signedIn
	response.JSON(t, &got)

	return got.Redirect
}

func wantLinkExpired(t *testing.T, response apptest.Response) apiError {
	t.Helper()

	if response.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410 (body %s)", response.StatusCode, response.Body)
	}

	var got apiError
	response.JSON(t, &got)

	if got.Tag != "LinkExpired" {
		t.Fatalf("_tag = %q, want LinkExpired", got.Tag)
	}

	if response.Cookie("__Host-sid") != nil {
		t.Error("an expired link set the SSO Session cookie")
	}

	return got
}

// wantAccountExists checks the answer to a sign-up with an email that already has an Account.
func wantAccountExists(t *testing.T, s *apptest.Server, response apptest.Response, state string) {
	t.Helper()

	if response.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %s); server errors: %v", response.StatusCode, response.Body, s.Errors())
	}

	var got apiError
	response.JSON(t, &got)

	if got.Tag != "AccountExists" || got.State != state {
		t.Fatalf("_tag = %q, state = %q, want AccountExists and %q", got.Tag, got.State, state)
	}

	wantEmail(t, got, adaEmail)
}

func wantEmail(t *testing.T, got apiError, want string) {
	t.Helper()

	if got.Email == nil || *got.Email != want {
		t.Fatalf("email = %v, want %q", got.Email, want)
	}
}

// signedUp creates Ada's Account from Voca's Auth Request and returns the Auth Request's id and the
// Confirmation Link's token.
func signedUp(t *testing.T, s *apptest.Server) (string, string) {
	t.Helper()

	id := s.StartSignIn(t)

	wantLinkSent(t, signUp(t, s, adaSignUp(id)), adaEmail)

	return id, s.LastToken(t)
}

func setInitiateLoginURI(t *testing.T, s *apptest.Server, uri string) {
	t.Helper()

	if err := s.DB.Exec(`UPDATE clients SET initiate_login_uri = ? WHERE id = ?`, uri, s.VocaID).Error; err != nil {
		t.Fatal(err)
	}
}

func subjectOf(t *testing.T, s *apptest.Server, email string) string {
	t.Helper()

	var subject string
	if err := s.DB.Raw(`SELECT subject FROM accounts WHERE email = ?`, email).Row().Scan(&subject); err != nil {
		t.Fatalf("subject of %s: %v", email, err)
	}

	return subject
}

func TestSignUpCreatesAnUnconfirmedAccountAndSendsALink(t *testing.T) {
	s := apptest.New(t)
	id := s.StartSignIn(t)

	body := adaSignUp(id)
	body["email"] = "Ada@Example.com"

	wantLinkSent(t, signUp(t, s, body), adaEmail)

	unconfirmed := s.Count(t,
		`SELECT count(*) FROM accounts
		 WHERE email = ? AND name = ? AND email_confirmed_at IS NULL AND password_hash IS NOT NULL AND subject LIKE 'acc\_%'`,
		adaEmail,
		adaName,
	)
	if unconfirmed != 1 {
		t.Fatalf("unconfirmed password Accounts for %s = %d, want 1", adaEmail, unconfirmed)
	}

	var hash string
	if err := s.DB.Raw(`SELECT password_hash FROM accounts WHERE email = ?`, adaEmail).Row().Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if ok, err := infraidentity.NewBcryptHasher().Verify(hash, adaPassword); err != nil || !ok {
		t.Errorf("stored password hash does not verify the password (ok %v, err %v)", ok, err)
	}

	sent := s.Mail.Confirmations()
	if len(sent) != 1 {
		t.Fatalf("confirmation emails = %d, want 1", len(sent))
	}
	if sent[0].To != adaEmail || sent[0].Name != adaName || sent[0].Brand != vocaBrand {
		t.Errorf("confirmation email = %+v, want to %s, for %s, with Voca's brand", sent[0], adaEmail, adaName)
	}

	token := s.LastToken(t)
	if len(token) < 43 {
		t.Errorf("token has %d characters, want at least 32 random bytes", len(token))
	}

	stored := s.Count(t,
		`SELECT count(*) FROM email_confirmations
		 WHERE token_hash = sha256(?::bytea) AND client_id = ? AND auth_request_id = ?
		   AND expires_at = created_at + interval '24 hours' AND used_at IS NULL AND revoked_at IS NULL`,
		token,
		s.VocaID,
		id,
	)
	if stored != 1 {
		t.Errorf("Confirmation Links with the token's hash, Voca and the Auth Request = %d, want 1", stored)
	}
	if plain := s.Count(t, `SELECT count(*) FROM email_confirmations WHERE token_hash = ?::bytea`, token); plain != 0 {
		t.Error("the token is stored as is")
	}
}

func TestSignUpWithoutAClientHasNoBrand(t *testing.T) {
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

			wantLinkSent(t, signUp(t, s, adaSignUp(tt.authRequestID(t, s))), adaEmail)

			if n := s.Count(t, `SELECT count(*) FROM accounts WHERE email = ?`, adaEmail); n != 1 {
				t.Fatalf("Accounts = %d, want 1", n)
			}

			sent := s.Mail.Confirmations()
			if len(sent) != 1 {
				t.Fatalf("confirmation emails = %d, want 1", len(sent))
			}
			if sent[0].Brand != (identity.Brand{}) {
				t.Errorf("brand = %+v, want none", sent[0].Brand)
			}
		})
	}
}

func TestSignUpRefusesInvalidDetails(t *testing.T) {
	tests := []struct {
		name   string
		change func(map[string]any)
	}{
		{"empty name", func(b map[string]any) { b["name"] = "" }},
		{"blank name", func(b map[string]any) { b["name"] = "   " }},
		{"name over 100 characters", func(b map[string]any) { b["name"] = strings.Repeat("a", 101) }},
		{"no name", func(b map[string]any) { delete(b, "name") }},
		{"invalid email", func(b map[string]any) { b["email"] = "ada@example" }},
		{"empty email", func(b map[string]any) { b["email"] = "" }},
		{"password under 8 characters", func(b map[string]any) { b["password"] = "1234567" }},
		{"password of 7 characters in 14 bytes", func(b map[string]any) { b["password"] = strings.Repeat("é", 7) }},
		{"password over 72 bytes", func(b map[string]any) { b["password"] = strings.Repeat("a", 73) }},
		{"no password", func(b map[string]any) { delete(b, "password") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)

			body := adaSignUp("")
			tt.change(body)

			response := signUp(t, s, body)

			if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
				t.Fatalf("status = %d, body %q, want an empty 400", response.StatusCode, response.Body)
			}
			if n := s.Count(t, `SELECT count(*) FROM accounts`); n != 0 {
				t.Errorf("Accounts = %d, want 0", n)
			}
			if n := len(s.Mail.Confirmations()); n != 0 {
				t.Errorf("emails sent = %d, want 0", n)
			}
		})
	}
}

func TestSignUpAcceptsTheShortestPassword(t *testing.T) {
	s := apptest.New(t)

	body := adaSignUp("")
	body["password"] = strings.Repeat("é", 8)

	wantLinkSent(t, signUp(t, s, body), adaEmail)
}

func TestSignInBeforeConfirmingAsksToConfirm(t *testing.T) {
	s := apptest.New(t)
	signedUp(t, s)

	response := s.PostAPI(t, "/api/sign-in", map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %s)", response.StatusCode, response.Body)
	}

	var got apiError
	response.JSON(t, &got)

	if got.Tag != "EmailNotConfirmed" {
		t.Fatalf("_tag = %q, want EmailNotConfirmed", got.Tag)
	}
}

func TestConfirmationLinkSignsInAndReturnsToTheClient(t *testing.T) {
	s := apptest.New(t)
	id, token := signedUp(t, s)

	redirect := wantSignedIn(t, confirm(t, s, token))

	if want := s.URL + "/authorize/callback?id=" + id; redirect != want {
		t.Fatalf("redirect = %q, want %q", redirect, want)
	}

	confirmed := s.Count(t, `SELECT count(*) FROM accounts WHERE email = ? AND email_confirmed_at IS NOT NULL`, adaEmail)
	if confirmed != 1 {
		t.Errorf("confirmed Accounts = %d, want 1", confirmed)
	}

	claims := s.Exchange(t, s.CodeFrom(t, redirect))

	if want := subjectOf(t, s, adaEmail); claims.Subject != want {
		t.Errorf("sub = %q, want %q", claims.Subject, want)
	}
	if claims.Email != adaEmail || claims.Name != adaName {
		t.Errorf("claims = %+v, want %s and %s", claims, adaEmail, adaName)
	}
}

func TestConfirmationLinkLetsThePasswordSignIn(t *testing.T) {
	s := apptest.New(t)
	_, token := signedUp(t, s)

	wantSignedIn(t, confirm(t, s, token))

	response := s.PostAPI(t, "/api/sign-in", map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("sign-in after confirming: status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}
}

func TestConfirmationLinkAfterTheAuthRequestExpired(t *testing.T) {
	t.Run("goes to the Client's initiate login URI, which signs in silently", func(t *testing.T) {
		s := apptest.New(t)
		setInitiateLoginURI(t, s, vocaLogin)
		_, token := signedUp(t, s)

		s.Clock.Advance(24*time.Hour - time.Minute)

		redirect := wantSignedIn(t, confirm(t, s, token))

		if want := vocaLogin + "?iss=" + url.QueryEscape(s.URL); redirect != want {
			t.Fatalf("redirect = %q, want %q", redirect, want)
		}

		response := s.Authorize(t, apptest.AuthorizeParams())

		location := response.Location(t)
		if location.Path != "/authorize/callback" {
			t.Fatalf("/authorize after confirming sent the Person to %s, want straight to the callback", location)
		}

		claims := s.Exchange(t, s.CodeFrom(t, location.String()))

		if want := subjectOf(t, s, adaEmail); claims.Subject != want {
			t.Errorf("sub = %q, want %q", claims.Subject, want)
		}
	})

	t.Run("keeps the Client's query", func(t *testing.T) {
		s := apptest.New(t)
		setInitiateLoginURI(t, s, vocaLogin+"?from=sso")
		_, token := signedUp(t, s)

		s.Clock.Advance(31 * time.Minute)

		redirect := wantSignedIn(t, confirm(t, s, token))

		got, err := url.Parse(redirect)
		if err != nil {
			t.Fatal(err)
		}
		if got.Scheme+"://"+got.Host+got.Path != vocaLogin || got.Query().Get("from") != "sso" || got.Query().Get("iss") != s.URL {
			t.Fatalf("redirect = %q, want %s with from=sso and iss=%s", redirect, vocaLogin, s.URL)
		}
	})

	t.Run("goes home when the Client registered none", func(t *testing.T) {
		s := apptest.New(t)
		_, token := signedUp(t, s)

		s.Clock.Advance(31 * time.Minute)

		if redirect := wantSignedIn(t, confirm(t, s, token)); redirect != "/" {
			t.Fatalf("redirect = %q, want /", redirect)
		}
	})
}

func TestConfirmationLinkOpenedDirectlyGoesHome(t *testing.T) {
	s := apptest.New(t)

	wantLinkSent(t, signUp(t, s, adaSignUp("")), adaEmail)

	if redirect := wantSignedIn(t, confirm(t, s, s.LastToken(t))); redirect != "/" {
		t.Fatalf("redirect = %q, want /", redirect)
	}
}

func TestConfirmationLinkWorksOnce(t *testing.T) {
	s := apptest.New(t)
	_, token := signedUp(t, s)

	wantSignedIn(t, confirm(t, s, token))

	got := wantLinkExpired(t, confirm(t, s, token))
	wantEmail(t, got, adaEmail)
}

func TestConfirmationLinkExpiresAfter24Hours(t *testing.T) {
	s := apptest.New(t)
	_, token := signedUp(t, s)

	s.Clock.Advance(24*time.Hour + time.Second)

	got := wantLinkExpired(t, confirm(t, s, token))
	wantEmail(t, got, adaEmail)

	unconfirmed := s.Count(t, `SELECT count(*) FROM accounts WHERE email = ? AND email_confirmed_at IS NULL`, adaEmail)
	if unconfirmed != 1 {
		t.Errorf("unconfirmed Accounts = %d, want 1: an expired link confirms nothing", unconfirmed)
	}
}

func TestUnknownLinkIsExpired(t *testing.T) {
	s := apptest.New(t)

	got := wantLinkExpired(t, confirm(t, s, "this-token-was-never-sent"))

	if got.Email != nil {
		t.Errorf("email = %q, want null for a token that was never sent", *got.Email)
	}
}

func TestNewLinkReplacesTheEarlierOnes(t *testing.T) {
	s := apptest.New(t)
	_, first := signedUp(t, s)

	s.Clock.Advance(time.Minute)

	wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)

	sent := s.Mail.Confirmations()
	if len(sent) != 2 {
		t.Fatalf("confirmation emails = %d, want 2", len(sent))
	}

	second := s.LastToken(t)
	if second == first {
		t.Fatal("the new link has the same token as the first")
	}

	wantLinkExpired(t, confirm(t, s, first))
	wantSignedIn(t, confirm(t, s, second))
}

func TestNewLinkKeepsTheClient(t *testing.T) {
	s := apptest.New(t)
	id, _ := signedUp(t, s)

	s.Clock.Advance(time.Minute)

	wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)

	sent := s.Mail.Confirmations()
	if len(sent) != 2 {
		t.Fatalf("confirmation emails = %d, want 2", len(sent))
	}
	if sent[1].Brand != vocaBrand || sent[1].Name != adaName {
		t.Errorf("new link email = %+v, want for %s with Voca's brand", sent[1], adaName)
	}

	redirect := wantSignedIn(t, confirm(t, s, s.LastToken(t)))

	if want := s.URL + "/authorize/callback?id=" + id; redirect != want {
		t.Fatalf("redirect = %q, want %q", redirect, want)
	}
}

func TestNewLinkAtMostOnceAMinute(t *testing.T) {
	s := apptest.New(t)
	_, first := signedUp(t, s)

	s.Clock.Advance(59 * time.Second)

	wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)

	if n := len(s.Mail.Confirmations()); n != 1 {
		t.Fatalf("confirmation emails = %d, want 1: a new link within a minute sends nothing", n)
	}

	s.Clock.Advance(time.Second)

	wantLinkSent(t, sendLink(t, s, map[string]any{"email": "ADA@example.com"}), adaEmail)

	if n := len(s.Mail.Confirmations()); n != 2 {
		t.Fatalf("confirmation emails = %d, want 2: a minute after the last link a new one is sent", n)
	}

	wantLinkExpired(t, confirm(t, s, first))
}

func TestNewLinkRevealsNothing(t *testing.T) {
	tests := []struct {
		name string
		seed func(*testing.T, *apptest.Server)
	}{
		{
			name: "no account",
			seed: func(*testing.T, *apptest.Server) {},
		},
		{
			name: "confirmed account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedPasswordAccount(t, adaName, adaEmail, adaPassword, true)
			},
		},
		{
			name: "google account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedGoogleAccount(t, adaName, adaEmail, "google-ada")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			tt.seed(t, s)

			for range 2 {
				wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)
			}

			if n := len(s.Mail.Confirmations()); n != 0 {
				t.Errorf("emails sent = %d, want 0", n)
			}
			if n := s.Count(t, `SELECT count(*) FROM email_confirmations`); n != 0 {
				t.Errorf("Confirmation Links = %d, want 0", n)
			}
		})
	}
}

// accountRows returns every column of every Account, to show that none of them changed.
func accountRows(t *testing.T, s *apptest.Server) string {
	t.Helper()

	var rows string
	if err := s.DB.Raw(`SELECT jsonb_agg(to_jsonb(accounts) ORDER BY id)::text FROM accounts`).Row().Scan(&rows); err != nil {
		t.Fatal(err)
	}

	return rows
}

func TestSignUpWithAnEmailThatHasAnAccount(t *testing.T) {
	accounts := []struct {
		name  string
		seed  func(*testing.T, *apptest.Server)
		state string
	}{
		{
			name: "confirmed password account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedPasswordAccount(t, "Ada King", adaEmail, "the original password", true)
			},
			state: "password",
		},
		{
			name: "google account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedGoogleAccount(t, "Ada King", adaEmail, "google-ada")
			},
			state: "google",
		},
		{
			name: "unconfirmed password account",
			seed: func(t *testing.T, s *apptest.Server) {
				s.SeedPasswordAccount(t, "Ada King", adaEmail, "the original password", false)
			},
			state: "unconfirmed",
		},
	}

	origins := []struct {
		name          string
		authRequestID func(*testing.T, *apptest.Server) string
	}{
		{
			name:          "from a Client",
			authRequestID: func(t *testing.T, s *apptest.Server) string { return s.StartSignIn(t) },
		},
		{
			name:          "opened directly",
			authRequestID: func(*testing.T, *apptest.Server) string { return "" },
		},
	}

	for _, account := range accounts {
		for _, origin := range origins {
			t.Run(account.name+", "+origin.name, func(t *testing.T) {
				s := apptest.New(t)
				account.seed(t, s)
				before := accountRows(t, s)

				body := adaSignUp(origin.authRequestID(t, s))
				body["email"] = "ADA@example.com"

				response := signUp(t, s, body)

				wantAccountExists(t, s, response, account.state)

				if response.Cookie("__Host-sid") != nil {
					t.Error("a refused sign-up set the SSO Session cookie")
				}
				if after := accountRows(t, s); after != before {
					t.Errorf("Accounts = %s, want them unchanged: %s", after, before)
				}
				if n := s.Count(t, `SELECT count(*) FROM email_confirmations`); n != 0 {
					t.Errorf("Confirmation Links = %d, want 0", n)
				}
				if n := len(s.Mail.Confirmations()) + len(s.Mail.PasswordResets()) + len(s.Mail.GoogleAccounts()); n != 0 {
					t.Errorf("emails sent = %d, want 0", n)
				}
			})
		}
	}
}

func TestSignUpAgainThenANewLinkSignsInToTheFirstAccount(t *testing.T) {
	s := apptest.New(t)
	_, first := signedUp(t, s)
	subject := subjectOf(t, s, adaEmail)

	again := adaSignUp(s.StartSignIn(t))
	again["name"] = "Someone Else"
	again["password"] = "another password"

	wantAccountExists(t, s, signUp(t, s, again), "unconfirmed")

	// The refused sign-up sent nothing and left the first link working, so a new one waits its minute.
	wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)

	if n := len(s.Mail.Confirmations()); n != 1 {
		t.Fatalf("confirmation emails = %d, want 1: a new link within a minute sends nothing", n)
	}

	s.Clock.Advance(time.Minute)

	wantLinkSent(t, sendLink(t, s, map[string]any{"email": adaEmail}), adaEmail)

	redirect := wantSignedIn(t, confirm(t, s, s.LastToken(t)))
	claims := s.Exchange(t, s.CodeFrom(t, redirect))

	if claims.Subject != subject || claims.Name != adaName {
		t.Errorf("claims = %+v, want the first Account: %s, %s", claims, subject, adaName)
	}

	wantLinkExpired(t, confirm(t, s, first))

	signIn := s.PostAPI(t, "/api/sign-in", map[string]any{
		"email":    adaEmail,
		"password": adaPassword,
	})
	if signIn.StatusCode != http.StatusOK {
		t.Errorf("sign-in with the first password: status = %d, want 200 (body %s)", signIn.StatusCode, signIn.Body)
	}
}

func TestSignUpFailsWhenTheEmailCannotBeSent(t *testing.T) {
	s := apptest.New(t)
	s.Mail.Fail = errors.New("resend is down")

	response := signUp(t, s, adaSignUp(""))

	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body %s)", response.StatusCode, response.Body)
	}

	var got apiError
	response.JSON(t, &got)

	if got.Tag != "Unexpected" || strings.Contains(got.Message, "resend is down") {
		t.Errorf("body = %s, want Unexpected without the error's text", response.Body)
	}
}
