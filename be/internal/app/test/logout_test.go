package test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const backchannelEvent = "http://schemas.openid.net/event/backchannel-logout"

type logoutClaims struct {
	Issuer   string           `json:"iss"`
	Audience jwt.Audience     `json:"aud"`
	Subject  string           `json:"sub"`
	SID      string           `json:"sid"`
	ID       string           `json:"jti"`
	IssuedAt *jwt.NumericDate `json:"iat"`
	Expiry   *jwt.NumericDate `json:"exp"`
	Events   map[string]any   `json:"events"`
	Nonce    *string          `json:"nonce"`
}

// signedInAda seeds Ada with an SSO Session and returns her Account and the session's sid.
func signedInAda(t *testing.T, s *apptest.Server) (apptest.Account, int64, string) {
	t.Helper()

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)
	now := s.Clock.Now()
	sessionID := s.SeedSession(t, ada.ID, now, now)

	var sid string
	if err := s.DB.Raw(`SELECT sid::text FROM sessions WHERE id = ?`, sessionID).Row().Scan(&sid); err != nil {
		t.Fatal(err)
	}

	return ada, sessionID, sid
}

// owe writes a Logout Delivery as a Sign-out does, due at due, and returns its id.
func owe(t *testing.T, s *apptest.Server, clientID, accountID int64, sid string, due time.Time) int64 {
	t.Helper()

	var id int64

	err := s.DB.Raw(
		`INSERT INTO logout_deliveries (client_id, account_id, sid, created_at, next_attempt_at)
		 VALUES (?, ?, ?::uuid, ?, ?) RETURNING id`,
		clientID,
		accountID,
		sid,
		s.Clock.Now(),
		due,
	).Row().Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

// waitForNotices waits until at least n notices arrived, and fails with what the server logged if they don't.
func waitForNotices(t *testing.T, s *apptest.Server, n int, within time.Duration) []apptest.Notice {
	t.Helper()

	deadline := time.Now().Add(within)

	for {
		received := s.Backchannel.Received()
		if len(received) >= n {
			return received
		}

		if time.Now().After(deadline) {
			t.Fatalf("got %d back-channel notices within %s, want %d; server errors: %v", len(received), within, n, s.Errors())
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// eventually waits until the count query returns want.
func eventually(t *testing.T, s *apptest.Server, want int64, within time.Duration, query string, args ...any) {
	t.Helper()

	deadline := time.Now().Add(within)

	for {
		got := s.Count(t, query, args...)
		if got == want {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("%s = %d within %s, want %d; server errors: %v", query, got, within, want, s.Errors())
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// verifiedLogoutToken checks the logout token's signature against the provider's /keys and returns its claims.
func verifiedLogoutToken(t *testing.T, s *apptest.Server, token string) logoutClaims {
	t.Helper()

	var keys jose.JSONWebKeySet
	s.Get(t, "/keys").JSON(t, &keys)

	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatalf("logout_token %q: %v", token, err)
	}

	var claims logoutClaims
	if err := parsed.Claims(&keys, &claims); err != nil {
		t.Fatalf("logout_token is not signed by the provider's key: %v", err)
	}

	return claims
}

func TestDueNoticeReachesTheClientWithin10Seconds(t *testing.T) {
	s := apptest.New(t)
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	ada, _, sid := signedInAda(t, s)

	id := owe(t, s, s.VocaID, ada.ID, sid, s.Clock.Now())

	notices := waitForNotices(t, s, 1, 10*time.Second)
	notice := notices[0]

	if notice.Path != "/voca/backchannel" {
		t.Errorf("notice sent to %s, want Voca's back-channel address", notice.Path)
	}
	if notice.ContentType != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q, want a form", notice.ContentType)
	}

	claims := verifiedLogoutToken(t, s, notice.LogoutToken)

	if claims.Issuer != s.URL {
		t.Errorf("iss = %q, want %q", claims.Issuer, s.URL)
	}
	if !slices.Equal([]string(claims.Audience), []string{apptest.VocaClientID}) {
		t.Errorf("aud = %v, want [voca]", claims.Audience)
	}
	if claims.Subject != ada.Subject {
		t.Errorf("sub = %q, want %q", claims.Subject, ada.Subject)
	}
	if claims.SID != sid {
		t.Errorf("sid = %q, want the SSO Session's %q", claims.SID, sid)
	}
	if claims.ID == "" {
		t.Error("jti is empty")
	}
	if _, ok := claims.Events[backchannelEvent]; !ok || len(claims.Events) != 1 {
		t.Errorf("events = %v, want only the back-channel logout event", claims.Events)
	}
	if claims.Nonce != nil {
		t.Error("a logout token must not carry a nonce")
	}
	if claims.IssuedAt == nil || claims.Expiry == nil {
		t.Fatalf("iat = %v, exp = %v, want both", claims.IssuedAt, claims.Expiry)
	}

	lifetime := claims.Expiry.Time().Sub(claims.IssuedAt.Time())
	if lifetime <= 0 || lifetime > 2*time.Minute {
		t.Errorf("exp - iat = %s, want at most 2 minutes", lifetime)
	}

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND delivered_at IS NOT NULL AND failed_at IS NULL`, id)

	time.Sleep(2 * time.Second)

	if n := len(s.Backchannel.Received()); n != 1 {
		t.Errorf("notices = %d, want a delivered notice sent once", n)
	}
}

func TestEachNoticeGoesToItsOwnClient(t *testing.T) {
	s := apptest.New(t)
	notesID := s.SeedClient(t, "notes", "Notes", "notes-secret-0123456789abcdefghijklmn", "https://notes.example.com/callback")
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	s.SetLogoutURIs(t, notesID, nil, s.Backchannel.URL("notes"))
	ada, _, sid := signedInAda(t, s)

	owe(t, s, s.VocaID, ada.ID, sid, s.Clock.Now())
	owe(t, s, notesID, ada.ID, sid, s.Clock.Now())

	notices := waitForNotices(t, s, 2, 10*time.Second)

	audiences := map[string]string{}
	for _, notice := range notices {
		claims := verifiedLogoutToken(t, s, notice.LogoutToken)
		audiences[notice.Path] = claims.Audience[0]
	}

	if audiences["/voca/backchannel"] != "voca" || audiences["/notes/backchannel"] != "notes" {
		t.Errorf("audiences by address = %v, want each Client's own client_id", audiences)
	}
}

func TestNoticeNotYetDueIsNotSent(t *testing.T) {
	s := apptest.New(t)
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	ada, _, sid := signedInAda(t, s)

	owe(t, s, s.VocaID, ada.ID, sid, s.Clock.Now().Add(time.Hour))

	time.Sleep(3 * time.Second)

	if n := len(s.Backchannel.Received()); n != 0 {
		t.Fatalf("notices = %d, want none before it is due", n)
	}

	if errors := s.Errors(); len(errors) != 0 {
		t.Fatalf("server errors = %v, want none", errors)
	}
}

func TestRefusedNoticeIsRetriedThenGivenUp(t *testing.T) {
	s := apptest.New(t)
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	s.Backchannel.Answer(http.StatusInternalServerError)
	ada, _, sid := signedInAda(t, s)

	id := owe(t, s, s.VocaID, ada.ID, sid, s.Clock.Now())

	waitForNotices(t, s, 1, 10*time.Second)

	for attempt := 2; attempt <= 5; attempt++ {
		eventually(t, s, 1, 5*time.Second,
			`SELECT count(*) FROM logout_deliveries WHERE id = ? AND attempts = ? AND delivered_at IS NULL AND failed_at IS NULL`,
			id, attempt-1)

		s.Clock.Advance(3 * time.Minute)

		waitForNotices(t, s, attempt, 10*time.Second)
	}

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND attempts = 5 AND failed_at IS NOT NULL AND delivered_at IS NULL`, id)

	s.Clock.Advance(time.Hour)
	time.Sleep(2 * time.Second)

	if n := len(s.Backchannel.Received()); n != 5 {
		t.Errorf("notices = %d, want 5 attempts and no more", n)
	}
}

func TestRetriedNoticeIsDeliveredOnceTheClientAnswers(t *testing.T) {
	s := apptest.New(t)
	s.SetLogoutURIs(t, s.VocaID, nil, s.Backchannel.URL("voca"))
	s.Backchannel.Answer(http.StatusServiceUnavailable)
	ada, _, sid := signedInAda(t, s)

	id := owe(t, s, s.VocaID, ada.ID, sid, s.Clock.Now())

	waitForNotices(t, s, 1, 10*time.Second)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND attempts = 1 AND delivered_at IS NULL`, id)

	s.Backchannel.Answer(http.StatusNoContent)

	time.Sleep(2 * time.Second)

	if n := len(s.Backchannel.Received()); n != 1 {
		t.Fatalf("notices = %d, want the retry to wait for its backoff", n)
	}

	s.Clock.Advance(time.Minute)

	notices := waitForNotices(t, s, 2, 10*time.Second)

	first := verifiedLogoutToken(t, s, notices[0].LogoutToken)
	second := verifiedLogoutToken(t, s, notices[1].LogoutToken)

	if first.ID == second.ID {
		t.Error("the retry reused the first logout token's jti, want a fresh token")
	}

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND delivered_at IS NOT NULL AND failed_at IS NULL`, id)
}

func TestDiscoveryAdvertisesSignOut(t *testing.T) {
	s := apptest.New(t)

	var discovery map[string]any
	s.Get(t, "/.well-known/openid-configuration").JSON(t, &discovery)

	if got := discovery["end_session_endpoint"]; got != s.URL+"/logout" {
		t.Errorf("end_session_endpoint = %v, want %s/logout", got, s.URL)
	}
	if got := discovery["backchannel_logout_supported"]; got != true {
		t.Errorf("backchannel_logout_supported = %v, want true", got)
	}
	if got := discovery["backchannel_logout_session_supported"]; got != true {
		t.Errorf("backchannel_logout_session_supported = %v, want true", got)
	}
}

func TestIDTokenCarriesTheSessionsSid(t *testing.T) {
	s := apptest.New(t)
	ada, _, sid := signedInAda(t, s)

	location := s.Authorize(t, apptest.AuthorizeParams()).Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want a silent sign-in", location)
	}

	claims := s.Exchange(t, s.CodeFrom(t, location.String()))

	if claims.Subject != ada.Subject {
		t.Fatalf("sub = %q, want %q", claims.Subject, ada.Subject)
	}
	if claims.SID != sid {
		t.Errorf("sid = %q, want the SSO Session's %q", claims.SID, sid)
	}
}
