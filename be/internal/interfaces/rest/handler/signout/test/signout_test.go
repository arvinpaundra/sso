package test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	vocaSignedOut = "https://voca.example.com/signed-out"
	notesCallback = "https://notes.example.com/callback"
	plainCallback = "https://plain.example.com/callback"
	password      = "correct horse battery staple"
)

// signedIn signs Ada in at the SSO and silently at Voca, and returns her Account, her SSO Session's
// id and the ID token Voca received.
func signedIn(t *testing.T, s *apptest.Server) (apptest.Account, int64, apptest.IDClaims) {
	t.Helper()

	s.SetLogoutURIs(t, s.VocaID, []string{vocaSignedOut}, "")

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", password, true)
	now := s.Clock.Now()
	sessionID := s.SeedSession(t, ada.ID, now, now)

	claims := signInSilently(t, s)

	return ada, sessionID, claims
}

// signInSilently signs the Browser's SSO Session in to Voca and returns the ID token Voca received.
func signInSilently(t *testing.T, s *apptest.Server) apptest.IDClaims {
	t.Helper()

	location := s.Authorize(t, apptest.AuthorizeParams()).Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want a silent sign-in", location)
	}

	return s.Exchange(t, s.CodeFrom(t, location.String()))
}

// signInSilentlyTo signs the Browser's SSO Session in to another registered Client.
func signInSilentlyTo(t *testing.T, s *apptest.Server, clientID, callback string) {
	t.Helper()

	p := apptest.AuthorizeParams()
	p.Set("client_id", clientID)
	p.Set("redirect_uri", callback)

	location := s.Authorize(t, p).Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want a silent sign-in to %s", location, clientID)
	}

	toClient := s.Get(t, location.String()).Location(t)
	if !strings.HasPrefix(toClient.String(), callback+"?") {
		t.Fatalf("redirect to %s, want %s's callback", toClient, clientID)
	}
}

func logout(t *testing.T, s *apptest.Server, query url.Values) apptest.Response {
	t.Helper()

	return s.Get(t, "/logout?"+query.Encode())
}

// wantRedirect checks a 302 to want (an absolute URL, or a path with its query on this server).
func wantRedirect(t *testing.T, response apptest.Response, want string) {
	t.Helper()

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 to %s (body %s)", response.StatusCode, want, response.Body)
	}

	if got := response.Header.Get("Location"); got != want {
		t.Fatalf("redirect to %s, want %s", got, want)
	}
}

// wantSignedOutAPI checks a 200 from POST /api/sign-out that sends the browser to want.
func wantSignedOutAPI(t *testing.T, response apptest.Response, want string) {
	t.Helper()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	var body struct {
		Redirect string `json:"redirect"`
	}
	response.JSON(t, &body)

	if body.Redirect != want {
		t.Fatalf("redirect = %q, want %q", body.Redirect, want)
	}
}

func wantCookieCleared(t *testing.T, response apptest.Response) {
	t.Helper()

	cookie := response.Cookie("__Host-sid")
	if cookie == nil || cookie.MaxAge >= 0 {
		t.Errorf("Set-Cookie __Host-sid = %v, want it cleared", cookie)
	}
}

func wantSessionEnded(t *testing.T, s *apptest.Server, sessionID int64) {
	t.Helper()

	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND revoked_at IS NOT NULL`, sessionID); n != 1 {
		t.Error("the SSO Session was not revoked")
	}

	if response := s.GetAPI(t, "/api/me"); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("/api/me status = %d, want 401 after sign-out", response.StatusCode)
	}
}

func wantStillSignedIn(t *testing.T, s *apptest.Server, sessionID int64) {
	t.Helper()

	if n := s.Count(t, `SELECT count(*) FROM sessions WHERE id = ? AND revoked_at IS NULL`, sessionID); n != 1 {
		t.Error("the SSO Session was revoked, want it live")
	}

	if response := s.GetAPI(t, "/api/me"); response.StatusCode != http.StatusOK {
		t.Errorf("/api/me status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}
}

// confirmPage sends a sign-out that needs confirming and returns the Sign-out Request's id.
func confirmPage(t *testing.T, s *apptest.Server, query url.Values) string {
	t.Helper()

	response := logout(t, s, query)
	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 to the confirmation page (body %s)", response.StatusCode, response.Body)
	}

	location := response.Location(t)
	if location.Host != "" || location.Path != "/sign-out" {
		t.Fatalf("redirect to %s, want /sign-out", location)
	}
	if location.Query().Get("client_id") != query.Get("client_id") {
		t.Errorf("redirect to %s, want client_id=%q for the brand", location, query.Get("client_id"))
	}

	id := location.Query().Get("sign_out_request_id")
	if id == "" {
		t.Fatalf("redirect to %s has no sign_out_request_id", location)
	}

	return id
}

func TestLogoutNamingThePersonReturnsToTheClient(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	response := logout(t, s, url.Values{
		"id_token_hint":            {claims.Raw},
		"post_logout_redirect_uri": {vocaSignedOut},
		"state":                    {"bye-1"},
	})

	wantRedirect(t, response, vocaSignedOut+"?state=bye-1")
	wantCookieCleared(t, response)
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutByPostNamingThePerson(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	form := url.Values{
		"id_token_hint":            {claims.Raw},
		"post_logout_redirect_uri": {vocaSignedOut},
	}

	r, err := http.NewRequest(http.MethodPost, s.URL+"/logout", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response := s.Do(t, s.Browser, r)

	wantRedirect(t, response, vocaSignedOut)
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutNamingThePersonWithNoAddressShowsSignedOut(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	response := logout(t, s, url.Values{
		"id_token_hint": {claims.Raw},
	})

	wantRedirect(t, response, "/signed-out?client_id=voca")
	wantCookieCleared(t, response)
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutToAnUnregisteredAddressSignsOutWithNoRedirect(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	response := logout(t, s, url.Values{
		"id_token_hint":            {claims.Raw},
		"post_logout_redirect_uri": {"https://evil.example.com/signed-out"},
		"state":                    {"bye-1"},
	})

	wantRedirect(t, response, "/signed-out?client_id=voca")
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutWithAForgedIDTokenAsksToConfirm(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	header, payload, _ := strings.Cut(claims.Raw, ".")
	payload, _, _ = strings.Cut(payload, ".")
	forged := header + "." + payload + ".AAAA"

	confirmPage(t, s, url.Values{
		"id_token_hint": {forged},
		"client_id":     {apptest.VocaClientID},
	})

	wantStillSignedIn(t, s, sessionID)
}

// expired returns raw as if it had been issued yesterday, signed again with key.
func expired(t *testing.T, raw string, key *ecdsa.PrivateKey) string {
	t.Helper()

	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatal(err)
	}

	var claims map[string]any
	if err := token.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatal(err)
	}

	yesterday := time.Now().Add(-24 * time.Hour)
	claims["iat"] = yesterday.Unix()
	claims["auth_time"] = yesterday.Unix()
	claims["exp"] = yesterday.Add(10 * time.Minute).Unix()

	signer, err := jose.NewSigner(
		jose.SigningKey{
			Algorithm: jose.ES256,
			Key: jose.JSONWebKey{
				Key:   key,
				KeyID: token.Headers[0].KeyID,
			},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	signed, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}

	return signed
}

func TestLogoutWithAnExpiredIDTokenStillNamesThePerson(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	response := logout(t, s, url.Values{
		"id_token_hint":            {expired(t, claims.Raw, s.SigningKey)},
		"post_logout_redirect_uri": {vocaSignedOut},
		"state":                    {"bye-1"},
	})

	wantRedirect(t, response, vocaSignedOut+"?state=bye-1")
	wantCookieCleared(t, response)
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutWithAForgedExpiredIDTokenAsksToConfirm(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, claims := signedIn(t, s)

	otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	confirmPage(t, s, url.Values{
		"id_token_hint": {expired(t, claims.Raw, otherKey)},
		"client_id":     {apptest.VocaClientID},
	})

	wantStillSignedIn(t, s, sessionID)
}

func TestLogoutWithoutNamingThePersonAsksToConfirm(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, _ := signedIn(t, s)

	id := confirmPage(t, s, url.Values{
		"client_id":                {apptest.VocaClientID},
		"post_logout_redirect_uri": {vocaSignedOut},
		"state":                    {"bye-2"},
	})

	wantStillSignedIn(t, s, sessionID)

	response := s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id})

	wantSignedOutAPI(t, response, vocaSignedOut+"?state=bye-2")
	wantCookieCleared(t, response)
	wantSessionEnded(t, s, sessionID)
}

func TestLogoutNamingAnotherPersonAsksToConfirm(t *testing.T) {
	s := apptest.New(t)
	s.SetLogoutURIs(t, s.VocaID, []string{vocaSignedOut}, "")

	grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", password, true)
	now := s.Clock.Now()
	s.SeedSession(t, grace.ID, now, now)
	graceToken := signInSilently(t, s)

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", password, true)
	adaSession := s.SeedSession(t, ada.ID, now, now)

	confirmPage(t, s, url.Values{
		"id_token_hint":            {graceToken.Raw},
		"client_id":                {apptest.VocaClientID},
		"post_logout_redirect_uri": {vocaSignedOut},
	})

	wantStillSignedIn(t, s, adaSession)
}

func TestConfirmingWithAnUnregisteredAddressShowsSignedOut(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, _ := signedIn(t, s)

	id := confirmPage(t, s, url.Values{
		"client_id":                {apptest.VocaClientID},
		"post_logout_redirect_uri": {"https://evil.example.com/signed-out"},
	})

	response := s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id})

	wantSignedOutAPI(t, response, "/signed-out?client_id=voca")
	wantSessionEnded(t, s, sessionID)
}

func TestSignOutFromTheSignedInPageNeedsNoConfirmation(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, _ := signedIn(t, s)

	response := s.PostAPI(t, "/api/sign-out", map[string]string{})

	wantSignedOutAPI(t, response, "/signed-out")
	wantCookieCleared(t, response)
	wantSessionEnded(t, s, sessionID)
}

func TestExpiredConfirmationKeepsThePersonSignedIn(t *testing.T) {
	s := apptest.New(t)
	_, sessionID, _ := signedIn(t, s)

	id := confirmPage(t, s, url.Values{
		"client_id": {apptest.VocaClientID},
	})

	s.Clock.Advance(session.SignOutRequestLifetime + time.Second)

	response := s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id})

	if response.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410 (body %s)", response.StatusCode, response.Body)
	}

	var body struct {
		Tag string `json:"_tag"`
	}
	response.JSON(t, &body)

	if body.Tag != "SignOutRequestExpired" {
		t.Errorf("_tag = %q, want SignOutRequestExpired", body.Tag)
	}

	wantStillSignedIn(t, s, sessionID)
}

func TestConfirmationWorksOnlyOnce(t *testing.T) {
	s := apptest.New(t)
	ada, _, _ := signedIn(t, s)

	id := confirmPage(t, s, url.Values{
		"client_id": {apptest.VocaClientID},
	})

	wantSignedOutAPI(t, s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id}), "/signed-out?client_id=voca")

	now := s.Clock.Now()
	again := s.SeedSession(t, ada.ID, now, now)

	response := s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id})

	if response.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410 for a used confirmation (body %s)", response.StatusCode, response.Body)
	}

	wantStillSignedIn(t, s, again)
}

func TestConfirmationFromAnotherBrowserIsRefused(t *testing.T) {
	s := apptest.New(t)
	ada, _, _ := signedIn(t, s)

	id := confirmPage(t, s, url.Values{
		"client_id": {apptest.VocaClientID},
	})

	now := s.Clock.Now()
	other := s.SeedSession(t, ada.ID, now, now)

	response := s.PostAPI(t, "/api/sign-out", map[string]string{"signOutRequestId": id})

	if response.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410 for another browser's confirmation (body %s)", response.StatusCode, response.Body)
	}

	wantStillSignedIn(t, s, other)
}

func TestAfterSignOutClientSignInShowsTheSignInPage(t *testing.T) {
	s := apptest.New(t)
	_, _, claims := signedIn(t, s)

	wantRedirect(t, logout(t, s, url.Values{"id_token_hint": {claims.Raw}}), "/signed-out?client_id=voca")

	location := s.Authorize(t, apptest.AuthorizeParams()).Location(t)
	if location.Path != "/login" {
		t.Fatalf("redirect to %s after sign-out, want the sign-in page", location)
	}
}

func TestSignOutLeavesOtherBrowsersSignedIn(t *testing.T) {
	s := apptest.New(t)
	ada, _, claims := signedIn(t, s)

	otherToken := rand.Text()
	now := s.Clock.Now()

	err := s.DB.Exec(
		`INSERT INTO sessions (id_hash, account_id, created_at, last_used_at) VALUES (decode(?, 'hex'), ?, ?, ?)`,
		hex.EncodeToString(session.HashToken(otherToken)),
		ada.ID,
		now,
		now,
	).Error
	if err != nil {
		t.Fatal(err)
	}

	wantRedirect(t, logout(t, s, url.Values{"id_token_hint": {claims.Raw}}), "/signed-out?client_id=voca")

	s.SetSessionCookie(t, otherToken)

	if response := s.GetAPI(t, "/api/me"); response.StatusCode != http.StatusOK {
		t.Fatalf("/api/me in the other browser status = %d, want 200", response.StatusCode)
	}

	if got := signInSilently(t, s).Subject; got != ada.Subject {
		t.Errorf("silent sign-in in the other browser sub = %q, want %q", got, ada.Subject)
	}
}

func TestSignOutLinkWhileSignedOut(t *testing.T) {
	s := apptest.New(t)
	_, _, claims := signedIn(t, s)

	wantRedirect(t, logout(t, s, url.Values{"id_token_hint": {claims.Raw}}), "/signed-out?client_id=voca")

	t.Run("naming the Person, with a registered address", func(t *testing.T) {
		response := logout(t, s, url.Values{
			"id_token_hint":            {claims.Raw},
			"post_logout_redirect_uri": {vocaSignedOut},
			"state":                    {"bye-3"},
		})

		wantRedirect(t, response, vocaSignedOut+"?state=bye-3")
	})

	t.Run("not naming the Person", func(t *testing.T) {
		response := logout(t, s, url.Values{
			"client_id":                {apptest.VocaClientID},
			"post_logout_redirect_uri": {vocaSignedOut},
		})

		wantRedirect(t, response, "/signed-out?client_id=voca")
	})

	t.Run("no Client", func(t *testing.T) {
		wantRedirect(t, logout(t, s, url.Values{}), "/signed-out")
	})

	t.Run("the sign-out app", func(t *testing.T) {
		wantSignedOutAPI(t, s.PostAPI(t, "/api/sign-out", map[string]string{}), "/signed-out")
	})
}

func TestSignOutOwesANoticeToEachClientUsedInThisSession(t *testing.T) {
	s := apptest.New(t)

	notesID := s.SeedClient(t, "notes", "Notes", "notes-secret-0123456789abcdefghijklmn", notesCallback)
	plainID := s.SeedClient(t, "plain", "Plain", "plain-secret-0123456789abcdefghijklmn", plainCallback)
	lumenID := s.SeedClient(t, "lumen", "Lumen", "lumen-secret-0123456789abcdefghijklmn", "https://lumen.example.com/callback")

	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	s.SetLogoutURIs(t, notesID, nil, s.Backchannel.URL("notes"))
	s.SetLogoutURIs(t, lumenID, nil, s.Backchannel.URL("lumen"))

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", password, true)
	now := s.Clock.Now()

	// Lumen was used only during another SSO Session of Ada's, in another browser.
	otherSession := s.SeedSession(t, ada.ID, now, now)

	err := s.DB.Exec(
		`INSERT INTO session_clients (session_id, client_id, first_signed_in_at) VALUES (?, ?, ?)`,
		otherSession,
		lumenID,
		now,
	).Error
	if err != nil {
		t.Fatal(err)
	}

	sessionID := s.SeedSession(t, ada.ID, now, now)

	signInSilently(t, s)
	signInSilently(t, s)
	signInSilentlyTo(t, s, "notes", notesCallback)
	signInSilentlyTo(t, s, "plain", plainCallback)

	if n := s.Count(t, `SELECT count(*) FROM session_clients WHERE session_id = ?`, sessionID); n != 3 {
		t.Fatalf("session_clients = %d, want one row per Client signed in during the session", n)
	}
	if n := s.Count(t, `SELECT count(*) FROM session_clients WHERE session_id = ? AND client_id = ?`, sessionID, plainID); n != 1 {
		t.Error("the Client sign-in to Plain was not recorded")
	}

	wantSignedOutAPI(t, s.PostAPI(t, "/api/sign-out", map[string]string{}), "/signed-out")

	var sid string
	if err := s.DB.Raw(`SELECT sid::text FROM sessions WHERE id = ?`, sessionID).Row().Scan(&sid); err != nil {
		t.Fatal(err)
	}

	owed := s.Count(t,
		`SELECT count(*) FROM logout_deliveries
		 WHERE account_id = ? AND sid = ?::uuid AND client_id IN (?, ?)
		   AND attempts = 0 AND next_attempt_at <= ? AND delivered_at IS NULL AND failed_at IS NULL`,
		ada.ID,
		sid,
		s.VocaID,
		notesID,
		s.Clock.Now(),
	)
	if owed != 2 {
		t.Errorf("notices owed to Voca and Notes = %d, want 2, due now", owed)
	}

	if n := s.Count(t, `SELECT count(*) FROM logout_deliveries`); n != 2 {
		t.Errorf("notices = %d, want 2: none to Plain (no back-channel address) or Lumen (not used here)", n)
	}

	wantSignedOutAPI(t, s.PostAPI(t, "/api/sign-out", map[string]string{}), "/signed-out")

	if n := s.Count(t, `SELECT count(*) FROM logout_deliveries`); n != 2 {
		t.Errorf("notices after signing out again = %d, want still 2", n)
	}
}
