package test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const password = "correct horse battery staple"

type oauthError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

// adaSignedIn seeds Ada, signed in at the SSO in the Browser.
func adaSignedIn(t *testing.T, s *apptest.Server) (apptest.Account, int64) {
	t.Helper()

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", password, true)
	now := s.Clock.Now()

	return ada, s.SeedSession(t, ada.ID, now, now)
}

func wantStatus(t *testing.T, s *apptest.Server, response apptest.Response, want int) {
	t.Helper()

	if response.StatusCode != want {
		t.Fatalf("status = %d, want %d (body %s; server errors %v)", response.StatusCode, want, response.Body, s.Errors())
	}
}

func wantError(t *testing.T, s *apptest.Server, response apptest.Response, status int, code string) {
	t.Helper()

	wantStatus(t, s, response, status)

	var got oauthError
	response.JSON(t, &got)

	if got.Error != code {
		t.Fatalf("error = %q, want %q (body %s)", got.Error, code, response.Body)
	}
}

func subjectOf(t *testing.T, idToken string) string {
	t.Helper()

	parsed, err := jwt.ParseSigned(idToken, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatalf("id_token: %v", err)
	}

	var claims jwt.Claims
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatal(err)
	}

	return claims.Subject
}

// resigned returns the ID token's claims signed with another key, under the same kid.
func resigned(t *testing.T, idToken string) string {
	t.Helper()

	parsed, err := jwt.ParseSigned(idToken, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatal(err)
	}

	claims := map[string]any{}
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatal(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := jose.NewSigner(
		jose.SigningKey{
			Algorithm: jose.ES256,
			Key: jose.JSONWebKey{
				Key:   key,
				KeyID: parsed.Headers[0].KeyID,
			},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	forged, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}

	return forged
}

func liveConnections(t *testing.T, s *apptest.Server, accountID, clientID int64) int64 {
	t.Helper()

	return s.Count(t,
		`SELECT count(*) FROM connections WHERE account_id = ? AND client_id = ? AND revoked_at IS NULL`,
		accountID,
		clientID,
	)
}

// snapshot is every Account and Identity row, as text.
func snapshot(t *testing.T, s *apptest.Server) string {
	t.Helper()

	var rows string

	err := s.DB.Raw(
		`SELECT (SELECT coalesce(string_agg(a::text, E'\n' ORDER BY id), '') FROM accounts a) ||
		        (SELECT coalesce(string_agg(i::text, E'\n' ORDER BY id), '') FROM identities i)`,
	).Row().Scan(&rows)
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func TestUnlinkRefusesEverythingTheClientWasGiven(t *testing.T) {
	s := apptest.New(t)
	ada, _ := adaSignedIn(t, s)
	voca := s.Voca()

	tokens := s.SignInTo(t, voca)
	unusedCode := s.SilentCode(t, voca)

	if before := s.Userinfo(t, tokens.Access); before.StatusCode != http.StatusOK {
		t.Fatalf("userinfo before = %d, want 200 (body %s)", before.StatusCode, before.Body)
	}

	response := s.Unlink(t, voca, tokens.ID)
	wantStatus(t, s, response, http.StatusNoContent)

	if len(response.Body) != 0 {
		t.Errorf("body = %s, want none", response.Body)
	}

	if n := liveConnections(t, s, ada.ID, voca.ID); n != 0 {
		t.Error("the Connection is live, want it revoked")
	}

	// Once unlinked, and still after the Person signs in to the Client again.
	for _, when := range []string{"unlinked", "linked again"} {
		if got := s.Userinfo(t, tokens.Access); got.StatusCode == http.StatusOK {
			t.Errorf("%s: the earlier access token still reads %s", when, got.Body)
		}

		if got := s.ExchangeCode(t, voca, unusedCode); got.StatusCode == http.StatusOK {
			t.Errorf("%s: the earlier code still gives tokens", when)
		}

		wantError(t, s, s.Unlink(t, voca, tokens.ID), http.StatusUnauthorized, "login_required")

		if when == "unlinked" {
			s.SignInTo(t, voca)
		}
	}

	if n := liveConnections(t, s, ada.ID, voca.ID); n != 1 {
		t.Error("the earlier ID token unlinked the Client after it was linked again")
	}
}

func TestUnlinkKeepsTheAccountTheSignInAndOtherClients(t *testing.T) {
	s := apptest.New(t)
	notes := s.SeedApp(t, "notes")
	ada := s.SeedGoogleAccount(t, "Ada Lovelace", "ada@example.com", "google-ada")
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	vocaTokens := s.SignInTo(t, s.Voca())
	notesTokens := s.SignInTo(t, notes)
	before := snapshot(t, s)

	wantStatus(t, s, s.Unlink(t, s.Voca(), vocaTokens.ID), http.StatusNoContent)

	if after := snapshot(t, s); after != before {
		t.Errorf("accounts and identities changed:\n%s\nwant\n%s", after, before)
	}

	if me := s.GetAPI(t, "/api/me"); me.StatusCode != http.StatusOK {
		t.Errorf("/api/me = %d, want the Person still signed in", me.StatusCode)
	}

	if got := s.Userinfo(t, notesTokens.Access); got.StatusCode != http.StatusOK {
		t.Errorf("another Client's access token = %d, want 200 (body %s)", got.StatusCode, got.Body)
	}

	if n := liveConnections(t, s, ada.ID, notes.ID); n != 1 {
		t.Error("another Client was unlinked too")
	}

	s.SignInTo(t, notes)
}

func TestUnlinkLeavesOtherAccountsLinked(t *testing.T) {
	s := apptest.New(t)
	adaSignedIn(t, s)
	adaTokens := s.SignInTo(t, s.Voca())

	s.Browser = s.NewBrowser(t)
	grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", password, true)
	now := s.Clock.Now()
	s.SeedSession(t, grace.ID, now, now)
	graceTokens := s.SignInTo(t, s.Voca())

	wantStatus(t, s, s.Unlink(t, s.Voca(), adaTokens.ID), http.StatusNoContent)

	if got := s.Userinfo(t, graceTokens.Access); got.StatusCode != http.StatusOK {
		t.Errorf("another Person's access token = %d, want 200", got.StatusCode)
	}

	if n := liveConnections(t, s, grace.ID, s.VocaID); n != 1 {
		t.Error("another Person's Connection was revoked")
	}
}

func TestSigningInAgainLinksWithTheSameSubject(t *testing.T) {
	s := apptest.New(t)
	ada, _ := adaSignedIn(t, s)
	voca := s.Voca()

	first := s.SignInTo(t, voca)
	wantStatus(t, s, s.Unlink(t, voca, first.ID), http.StatusNoContent)

	s.Clock.Advance(time.Minute)

	again := s.SignInTo(t, voca)

	if got := subjectOf(t, again.ID); got != ada.Subject || got != subjectOf(t, first.ID) {
		t.Errorf("sub = %q, want %q as before", got, ada.Subject)
	}

	if n := liveConnections(t, s, ada.ID, voca.ID); n != 1 {
		t.Error("the Connection is not live after signing in again")
	}

	if got := s.Userinfo(t, again.Access); got.StatusCode != http.StatusOK {
		t.Errorf("the new access token = %d, want 200 (body %s)", got.StatusCode, got.Body)
	}

	wantStatus(t, s, s.Unlink(t, voca, again.ID), http.StatusNoContent)
}

// signOut signs the Browser's Person out, confirmed as the sign-in app does.
func signOut(t *testing.T, s *apptest.Server) {
	t.Helper()

	if response := s.PostAPI(t, "/api/sign-out", map[string]any{}); response.StatusCode != http.StatusOK {
		t.Fatalf("sign-out = %d, body %s", response.StatusCode, response.Body)
	}
}

func owedTo(t *testing.T, s *apptest.Server, clientID int64) int64 {
	t.Helper()

	return s.Count(t, `SELECT count(*) FROM logout_deliveries WHERE client_id = ?`, clientID)
}

func TestAnUnlinkedClientGetsNoLaterSignOutNotice(t *testing.T) {
	s := apptest.New(t)
	adaSignedIn(t, s)
	voca := s.Voca()
	notes := s.SeedApp(t, "notes")
	s.RegisterNotices(t, voca)

	tokens := s.SignInTo(t, voca)
	s.SignInTo(t, notes)

	wantStatus(t, s, s.Unlink(t, voca, tokens.ID), http.StatusNoContent)
	signOut(t, s)

	if n := owedTo(t, s, voca.ID); n != 0 {
		t.Errorf("notices owed to the unlinked Client = %d, want none", n)
	}

	if n := owedTo(t, s, notes.ID); n != 1 {
		t.Errorf("notices owed to the other Client = %d, want 1", n)
	}
}

func TestAClientLinkedAgainGetsSignOutNotices(t *testing.T) {
	s := apptest.New(t)
	adaSignedIn(t, s)
	voca := s.Voca()
	s.RegisterNotices(t, voca)

	tokens := s.SignInTo(t, voca)
	wantStatus(t, s, s.Unlink(t, voca, tokens.ID), http.StatusNoContent)

	s.SignInTo(t, voca)
	signOut(t, s)

	if n := owedTo(t, s, voca.ID); n != 1 {
		t.Errorf("notices owed = %d, want 1 once it is linked again", n)
	}
}

func TestUnlinkGivesUpNoticesStillOwedToTheClient(t *testing.T) {
	s := apptest.New(t)
	ada, _ := adaSignedIn(t, s)
	voca := s.Voca()
	notes := s.SeedApp(t, "notes")
	s.RegisterNotices(t, voca)

	tokens := s.SignInTo(t, voca)

	for _, client := range []apptest.App{voca, notes} {
		err := s.DB.Exec(
			`INSERT INTO logout_deliveries (client_id, account_id, sid, created_at, next_attempt_at)
			 VALUES (?, ?, gen_random_uuid(), ?, ?)`,
			client.ID,
			ada.ID,
			s.Clock.Now(),
			s.Clock.Now().Add(time.Hour),
		).Error
		if err != nil {
			t.Fatal(err)
		}
	}

	wantStatus(t, s, s.Unlink(t, voca, tokens.ID), http.StatusNoContent)

	const pending = `SELECT count(*) FROM logout_deliveries WHERE client_id = ? AND delivered_at IS NULL AND failed_at IS NULL`

	if n := s.Count(t, pending, voca.ID); n != 0 {
		t.Errorf("pending notices to the unlinked Client = %d, want none", n)
	}

	if n := s.Count(t, pending, notes.ID); n != 1 {
		t.Errorf("pending notices to the other Client = %d, want 1", n)
	}
}

func TestUnlinkAcceptsAnExpiredIDToken(t *testing.T) {
	s := apptest.New(t)
	adaSignedIn(t, s)

	tokens := s.SignInTo(t, s.Voca())

	expired := expiredCopy(t, s, tokens.ID)

	wantStatus(t, s, s.Unlink(t, s.Voca(), expired), http.StatusNoContent)
}

// expiredCopy is the ID token as it reads an hour after it expired, signed with the provider's key.
func expiredCopy(t *testing.T, s *apptest.Server, idToken string) string {
	t.Helper()

	parsed, err := jwt.ParseSigned(idToken, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatal(err)
	}

	claims := map[string]any{}
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatal(err)
	}

	claims["iat"] = time.Now().Add(-2 * time.Hour).Unix()
	claims["exp"] = time.Now().Add(-time.Hour).Unix()

	signer, err := jose.NewSigner(
		jose.SigningKey{
			Algorithm: jose.ES256,
			Key: jose.JSONWebKey{
				Key:   s.SigningKey,
				KeyID: parsed.Headers[0].KeyID,
			},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}

	return token
}

func TestUnlinkRefusals(t *testing.T) {
	tests := []struct {
		name   string
		status int
		code   string
		ask    func(*testing.T, *apptest.Server, string) apptest.Response
	}{
		{
			name:   "no ID token",
			status: http.StatusBadRequest,
			code:   "invalid_request",
			ask: func(t *testing.T, s *apptest.Server, _ string) apptest.Response {
				return s.Unlink(t, s.Voca(), "")
			},
		},
		{
			name:   "not a token",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, _ string) apptest.Response {
				return s.Unlink(t, s.Voca(), "not-a-token")
			},
		},
		{
			name:   "signed with another key",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				return s.Unlink(t, s.Voca(), resigned(t, idToken))
			},
		},
		{
			name:   "issued to another Client",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				return s.Unlink(t, s.SeedApp(t, "notes"), idToken)
			},
		},
		{
			name:   "wrong secret",
			status: http.StatusUnauthorized,
			code:   "invalid_client",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				voca := s.Voca()
				voca.Secret = "wrong"

				return s.Unlink(t, voca, idToken)
			},
		},
		{
			name:   "unknown Client",
			status: http.StatusUnauthorized,
			code:   "invalid_client",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				unknown := s.Voca()
				unknown.ClientID = "unknown"

				return s.Unlink(t, unknown, idToken)
			},
		},
		{
			name:   "no Client authentication",
			status: http.StatusUnauthorized,
			code:   "invalid_client",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				body := strings.NewReader(url.Values{"id_token": {idToken}}.Encode())

				r, err := http.NewRequest(http.MethodPost, s.URL+"/account/unlink", body)
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

				return s.Do(t, s.Browser, r)
			},
		},
		{
			name:   "ID token in the query",
			status: http.StatusBadRequest,
			code:   "invalid_request",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				query := url.Values{"id_token": {idToken}}.Encode()

				r, err := http.NewRequest(http.MethodPost, s.URL+"/account/unlink?"+query, nil)
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.SetBasicAuth(apptest.VocaClientID, apptest.VocaSecret)

				return s.Do(t, s.Browser, r)
			},
		},
		{
			name:   "after the Person signed out",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				signOut(t, s)

				return s.Unlink(t, s.Voca(), idToken)
			},
		},
		{
			name:   "after the SSO Session went idle",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, idToken string) apptest.Response {
				s.Clock.Advance(7*24*time.Hour + time.Minute)

				return s.Unlink(t, s.Voca(), idToken)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada, _ := adaSignedIn(t, s)
			tokens := s.SignInTo(t, s.Voca())

			wantError(t, s, tt.ask(t, s, tokens.ID), tt.status, tt.code)

			if n := liveConnections(t, s, ada.ID, s.VocaID); n != 1 {
				t.Error("a refused request unlinked the Client")
			}

			if got := s.Userinfo(t, tokens.Access); got.StatusCode != http.StatusOK {
				t.Errorf("userinfo after a refused request = %d, want 200", got.StatusCode)
			}
		})
	}
}

func TestUnlinkThatFailsPartWayChangesNothing(t *testing.T) {
	s := apptest.New(t)
	ada, _ := adaSignedIn(t, s)
	tokens := s.SignInTo(t, s.Voca())

	// The database refuses the write to the Auth Requests.
	err := s.DB.Exec(`ALTER TABLE auth_requests ADD CONSTRAINT test_refuse_revoke CHECK (revoked_at IS NULL)`).Error
	if err != nil {
		t.Fatal(err)
	}

	response := s.Unlink(t, s.Voca(), tokens.ID)

	if err := s.DB.Exec(`ALTER TABLE auth_requests DROP CONSTRAINT test_refuse_revoke`).Error; err != nil {
		t.Fatal(err)
	}

	wantError(t, s, response, http.StatusInternalServerError, "server_error")

	if strings.Contains(string(response.Body), "test_refuse_revoke") {
		t.Errorf("body = %s, want no internal error text", response.Body)
	}

	if strings.Contains(string(response.Body), "not implemented") {
		t.Fatalf("body = %s", response.Body)
	}

	if n := liveConnections(t, s, ada.ID, s.VocaID); n != 1 {
		t.Error("the Connection was revoked although the request failed")
	}

	if got := s.Userinfo(t, tokens.Access); got.StatusCode != http.StatusOK {
		t.Errorf("userinfo = %d, want the earlier proof still good", got.StatusCode)
	}

	wantStatus(t, s, s.Unlink(t, s.Voca(), tokens.ID), http.StatusNoContent)
}
