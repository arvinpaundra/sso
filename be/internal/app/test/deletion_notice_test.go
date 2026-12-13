package test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const accountPurgedEvent = "https://schemas.openid.net/secevent/risc/event-type/account-purged"

// deletedAda seeds Ada as an Account deleted just now: no personal data is left, only her subject.
func deletedAda(t *testing.T, s *apptest.Server) apptest.Account {
	t.Helper()

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", "correct horse battery staple", true)

	err := s.DB.Exec(
		`UPDATE accounts SET name = '', email = '', password_hash = NULL, deleted_at = ? WHERE id = ?`,
		s.Clock.Now(),
		ada.ID,
	).Error
	if err != nil {
		t.Fatal(err)
	}

	return ada
}

// oweDeletion writes a Deletion Notice as a deletion does, due now, and returns its id.
func oweDeletion(t *testing.T, s *apptest.Server, clientID, accountID int64) int64 {
	t.Helper()

	var id int64

	err := s.DB.Raw(
		`INSERT INTO logout_deliveries (event, client_id, account_id, created_at, next_attempt_at)
		 VALUES ('account_deleted', ?, ?, ?, ?) RETURNING id`,
		clientID,
		accountID,
		s.Clock.Now(),
		s.Clock.Now(),
	).Row().Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

// toPath returns the notices received at path.
func toPath(notices []apptest.Notice, path string) []apptest.Notice {
	var found []apptest.Notice

	for _, notice := range notices {
		if notice.Path == path {
			found = append(found, notice)
		}
	}

	return found
}

// verifiedEvent checks the security event token's signature and type, and returns its claims as JSON has them.
func verifiedEvent(t *testing.T, s *apptest.Server, token string) map[string]any {
	t.Helper()

	var keys jose.JSONWebKeySet
	s.Get(t, "/keys").JSON(t, &keys)

	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatalf("event token %q: %v", token, err)
	}

	if typ := parsed.Headers[0].ExtraHeaders[jose.HeaderType]; typ != "secevent+jwt" {
		t.Errorf("typ = %v, want secevent+jwt", typ)
	}

	claims := map[string]any{}
	if err := parsed.Claims(&keys, &claims); err != nil {
		t.Fatalf("the event token is not signed by the provider's key: %v", err)
	}

	return claims
}

func TestDeletionNoticeReachesTheClientWithin10Seconds(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	ada := deletedAda(t, s)

	id := oweDeletion(t, s, voca.ID, ada.ID)

	notice := waitForNotices(t, s, 1, 10*time.Second)[0]

	if notice.Path != "/voca/account-deleted" {
		t.Errorf("notice sent to %s, want Voca's address for deleted Accounts", notice.Path)
	}
	if notice.ContentType != "application/secevent+jwt" {
		t.Errorf("Content-Type = %q, want application/secevent+jwt", notice.ContentType)
	}

	claims := verifiedEvent(t, s, notice.Body)

	if claims["iss"] != s.URL {
		t.Errorf("iss = %v, want %s", claims["iss"], s.URL)
	}

	audience := claims["aud"]
	if list, ok := audience.([]any); ok && len(list) == 1 {
		audience = list[0]
	}
	if audience != apptest.VocaClientID {
		t.Errorf("aud = %v, want voca", claims["aud"])
	}

	if jti, _ := claims["jti"].(string); jti == "" {
		t.Error("jti is empty")
	}
	if _, ok := claims["iat"].(float64); !ok {
		t.Errorf("iat = %v, want a time", claims["iat"])
	}

	for _, name := range []string{"sub", "exp", "sid", "nonce"} {
		if value, ok := claims[name]; ok {
			t.Errorf("%s = %v, want a security event without it", name, value)
		}
	}

	wantJSON(t, "sub_id", claims["sub_id"], `{"format":"iss_sub","iss":"`+s.URL+`","sub":"`+ada.Subject+`"}`)
	wantJSON(t, "events", claims["events"], `{"`+accountPurgedEvent+`":{}}`)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND delivered_at IS NOT NULL AND failed_at IS NULL`, id)

	time.Sleep(2 * time.Second)

	if n := len(s.Backchannel.Received()); n != 1 {
		t.Errorf("notices = %d, want a delivered notice sent once", n)
	}
}

// wantJSON compares a decoded value with the JSON text want. Maps are encoded with sorted keys.
func wantJSON(t *testing.T, name string, got any, want string) {
	t.Helper()

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}

	if string(encoded) != want {
		t.Errorf("%s = %s, want %s", name, encoded, want)
	}
}

func TestClientWithoutALogoutAddressStillGetsDeletionNotices(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	s.SetLogoutURIs(t, voca.ID, nil, "")
	ada := deletedAda(t, s)

	oweDeletion(t, s, voca.ID, ada.ID)

	if notice := waitForNotices(t, s, 1, 10*time.Second)[0]; notice.Path != "/voca/account-deleted" {
		t.Errorf("notice sent to %s, want Voca's address for deleted Accounts", notice.Path)
	}
}

func TestLogoutAndDeletionNoticesGoToTheirOwnAddresses(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	ada, _, sid := signedInAda(t, s)

	owe(t, s, voca.ID, ada.ID, sid, s.Clock.Now())
	oweDeletion(t, s, voca.ID, ada.ID)

	notices := waitForNotices(t, s, 2, 10*time.Second)

	logouts := toPath(notices, "/voca/backchannel")
	deletions := toPath(notices, "/voca/account-deleted")

	if len(logouts) != 1 || len(deletions) != 1 {
		t.Fatalf("notices = %+v, want one at each address", notices)
	}

	if claims := verifiedLogoutToken(t, s, logouts[0].LogoutToken); claims.SID != sid {
		t.Errorf("logout sid = %q, want %q", claims.SID, sid)
	}

	if claims := verifiedEvent(t, s, deletions[0].Body); claims["aud"] == nil {
		t.Error("the deletion notice has no aud")
	}
}

func TestClientsThatDoNotAnswerDelayNoOtherNotice(t *testing.T) {
	s := apptest.New(t)
	ada, _, sid := signedInAda(t, s)

	var silent []apptest.App
	for _, name := range []string{"silent-one", "silent-two", "silent-three"} {
		app := s.SeedApp(t, name)
		s.Backchannel.Hang(name)

		silent = append(silent, app)
	}

	notes := s.SeedApp(t, "notes")

	// The silent Clients' notices are older, so they are claimed first.
	for _, app := range silent {
		owe(t, s, app.ID, ada.ID, sid, s.Clock.Now().Add(-time.Minute))
		oweDeletion(t, s, app.ID, ada.ID)
	}

	id := oweDeletion(t, s, notes.ID, ada.ID)

	eventually(t, s, 1, 10*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND delivered_at IS NOT NULL`, id)

	for _, app := range silent {
		if n := s.Count(t, `SELECT count(*) FROM logout_deliveries WHERE client_id = ? AND delivered_at IS NOT NULL`, app.ID); n != 0 {
			t.Errorf("%s has %d delivered notices, want none without an answer", app.ClientID, n)
		}
	}
}

func TestDeletionNoticeIsRetriedFor24Hours(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	s.Backchannel.Answer(http.StatusServiceUnavailable)
	ada := deletedAda(t, s)

	id := oweDeletion(t, s, voca.ID, ada.ID)
	start := s.Clock.Now()

	// The wait after each failed attempt; from the fifth on it stays 15 minutes.
	waits := []time.Duration{
		time.Second,
		5 * time.Second,
		30 * time.Second,
		2 * time.Minute,
		15 * time.Minute,
		15 * time.Minute,
	}

	for i, wait := range waits {
		waitForNotices(t, s, i+1, 10*time.Second)

		next := s.Clock.Now().Add(wait)

		eventually(t, s, 1, 5*time.Second,
			`SELECT count(*) FROM logout_deliveries
			 WHERE id = ? AND attempts = ? AND next_attempt_at = ? AND delivered_at IS NULL AND failed_at IS NULL`,
			id,
			i+1,
			next,
		)

		s.Clock.Advance(wait)
	}

	waitForNotices(t, s, len(waits)+1, 10*time.Second)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND attempts = ?`, id, len(waits)+1)

	// Ten minutes before the end the next wait is cut short, so that the last attempt is at 24 hours.
	s.Clock.Advance(start.Add(24*time.Hour - 10*time.Minute).Sub(s.Clock.Now()))
	waitForNotices(t, s, len(waits)+2, 10*time.Second)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND next_attempt_at = ? AND failed_at IS NULL`,
		id,
		start.Add(24*time.Hour),
	)

	s.Clock.Advance(10 * time.Minute)
	waitForNotices(t, s, len(waits)+3, 10*time.Second)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND failed_at IS NOT NULL AND delivered_at IS NULL`, id)

	s.Clock.Advance(time.Hour)
	time.Sleep(2 * time.Second)

	if n := len(s.Backchannel.Received()); n != len(waits)+3 {
		t.Errorf("notices = %d, want none after the last one at 24 hours", n)
	}
}

func TestDeletionNoticeArrivesOnceTheClientIsBack(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	s.Backchannel.Answer(http.StatusBadGateway)
	ada := deletedAda(t, s)

	id := oweDeletion(t, s, voca.ID, ada.ID)

	waitForNotices(t, s, 1, 10*time.Second)

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND attempts = 1 AND delivered_at IS NULL`, id)

	s.Backchannel.Answer(http.StatusAccepted)
	s.Clock.Advance(23 * time.Hour)

	notices := waitForNotices(t, s, 2, 10*time.Second)

	first := verifiedEvent(t, s, notices[0].Body)
	second := verifiedEvent(t, s, notices[1].Body)

	if first["jti"] != second["jti"] {
		t.Errorf("jti = %v then %v, want one jti per event, so the Client can ignore a repeat", first["jti"], second["jti"])
	}

	eventually(t, s, 1, 5*time.Second,
		`SELECT count(*) FROM logout_deliveries WHERE id = ? AND delivered_at IS NOT NULL AND failed_at IS NULL`, id)
}

func TestDeletionNoticeIsNeverLogged(t *testing.T) {
	s := apptest.New(t)
	voca := s.Voca()
	s.RegisterNotices(t, voca)
	ada := deletedAda(t, s)

	oweDeletion(t, s, voca.ID, ada.ID)
	waitForNotices(t, s, 1, 10*time.Second)

	for _, line := range s.Errors() {
		if strings.Contains(line, ada.Subject) {
			t.Errorf("log line %q names the deleted Account", line)
		}
	}
}
