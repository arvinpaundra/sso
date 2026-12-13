package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

const (
	path          = "/api/accounts/lookup"
	notesID       = "notes"
	notesSecret   = "notes-secret-0123456789abcdefghijklmn"
	notesCallback = "https://notes.example.com/callback"
	adaPicture    = "https://pictures.example.com/ada.png"
)

type account struct {
	Subject    string  `json:"subject"`
	Name       string  `json:"name"`
	PictureURL *string `json:"pictureUrl"`
}

// asVoca proves the request with Voca's credentials.
func asVoca(r *http.Request) {
	r.SetBasicAuth(apptest.VocaClientID, apptest.VocaSecret)
}

// send posts the body as a Client's server does, with no Origin, and checks the answer against the contract.
func send(t *testing.T, s *apptest.Server, target, body string, prove func(*http.Request)) apptest.Response {
	t.Helper()

	r, err := http.NewRequest(http.MethodPost, s.URL+target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	prove(r)

	response := s.Do(t, s.Browser, r)
	if response.StatusCode == http.StatusNotImplemented {
		t.Fatalf("status = 501, body %s", response.Body)
	}

	apptest.CheckContract(t, http.MethodPost, target, response)

	return response
}

func bodyOf(t *testing.T, subjects []string) string {
	t.Helper()

	encoded, err := json.Marshal(map[string]any{"subjects": subjects})
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}

// accountsIn decodes a 200 answer, refusing any field but subject, name and pictureUrl and any Subject
// returned twice, and keys the Accounts by Subject.
func accountsIn(t *testing.T, s *apptest.Server, response apptest.Response) map[string]account {
	t.Helper()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s, logged %v)", response.StatusCode, response.Body, s.Errors())
	}

	var got struct {
		Accounts []account `json:"accounts"`
	}

	decoder := json.NewDecoder(bytes.NewReader(response.Body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&got); err != nil {
		t.Fatalf("body %s: %v", response.Body, err)
	}
	if got.Accounts == nil {
		t.Fatalf("body %s, want accounts to be a list, empty or not", response.Body)
	}

	bySubject := make(map[string]account, len(got.Accounts))
	for _, a := range got.Accounts {
		if _, twice := bySubject[a.Subject]; twice {
			t.Errorf("%s is returned twice", a.Subject)
		}

		bySubject[a.Subject] = a
	}

	return bySubject
}

func lookUp(t *testing.T, s *apptest.Server, subjects ...string) map[string]account {
	t.Helper()

	return accountsIn(t, s, send(t, s, path, bodyOf(t, subjects), asVoca))
}

// wantOnly checks that exactly these Subjects were returned.
func wantOnly(t *testing.T, got map[string]account, subjects ...string) {
	t.Helper()

	if len(got) != len(subjects) {
		t.Errorf("got %d accounts, want %d: %v", len(got), len(subjects), got)
	}

	for _, subject := range subjects {
		if _, ok := got[subject]; !ok {
			t.Errorf("%s is missing from %v", subject, got)
		}
	}
}

func exec(t *testing.T, s *apptest.Server, query string, args ...any) {
	t.Helper()

	if err := s.DB.Exec(query, args...).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// connect records that the Account signed in to the Client a day ago.
func connect(t *testing.T, s *apptest.Server, accountID, clientID int64) {
	t.Helper()

	at := s.Clock.Now().Add(-24 * time.Hour)

	exec(t, s,
		`INSERT INTO connections (account_id, client_id, first_used_at, last_used_at) VALUES (?, ?, ?, ?)`,
		accountID,
		clientID,
		at,
		at,
	)
}

// seedVocaAccount creates an Account that has signed in to Voca.
func seedVocaAccount(t *testing.T, s *apptest.Server, name, email string) apptest.Account {
	t.Helper()

	seeded := s.SeedGoogleAccount(t, name, email, "google-"+email)
	connect(t, s, seeded.ID, s.VocaID)

	return seeded
}

func unknownSubject(t *testing.T) string {
	t.Helper()

	subject, err := identity.NewSubject()
	if err != nil {
		t.Fatal(err)
	}

	return string(subject)
}

func TestLookUpReturnsConnectedAccounts(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	grace := seedVocaAccount(t, s, "Grace Hopper", "grace@example.com")
	alan := seedVocaAccount(t, s, "Alan Turing", "alan@example.com")
	exec(t, s, `UPDATE accounts SET picture_url = ? WHERE id = ?`, adaPicture, ada.ID)

	// Grace has signed out everywhere; the others never had an SSO Session.
	s.SeedSession(t, grace.ID, s.Clock.Now(), s.Clock.Now())
	exec(t, s, `UPDATE sessions SET revoked_at = ?`, s.Clock.Now())

	got := lookUp(t, s, ada.Subject, grace.Subject, alan.Subject)

	wantOnly(t, got, ada.Subject, grace.Subject, alan.Subject)

	if a := got[ada.Subject]; a.Name != "Ada Lovelace" || a.PictureURL == nil || *a.PictureURL != adaPicture {
		t.Errorf("Ada = %+v, want her name and picture", a)
	}
	if a := got[grace.Subject]; a.Name != "Grace Hopper" || a.PictureURL != nil {
		t.Errorf("Grace = %+v, want her name and pictureUrl null", a)
	}
	if a := got[alan.Subject]; a.Name != "Alan Turing" || a.PictureURL != nil {
		t.Errorf("Alan = %+v, want his name and pictureUrl null", a)
	}
}

func TestLookUpNeverReturnsEmail(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")

	response := send(t, s,
		path+"?fields=email&scope=openid+email",
		`{"subjects": ["`+ada.Subject+`"], "fields": ["email"], "scope": "email", "email": true}`,
		asVoca,
	)

	wantOnly(t, accountsIn(t, s, response), ada.Subject)

	if body := string(response.Body); strings.Contains(body, "email") || strings.Contains(body, "@") {
		t.Errorf("body %s holds an email address", body)
	}
}

func TestLookUpReturnsCurrentDetails(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Byron", "ada@example.com")

	if got := lookUp(t, s, ada.Subject)[ada.Subject]; got.Name != "Ada Byron" || got.PictureURL != nil {
		t.Fatalf("before the change: %+v", got)
	}

	exec(t, s, `UPDATE accounts SET name = 'Ada Lovelace', picture_url = ? WHERE id = ?`, adaPicture, ada.ID)

	got := lookUp(t, s, ada.Subject)[ada.Subject]
	if got.Name != "Ada Lovelace" || got.PictureURL == nil || *got.PictureURL != adaPicture {
		t.Errorf("after the change: %+v, want the new name and picture", got)
	}
}

func TestLookUpLeavesOutOthers(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	notes := s.SeedClient(t, notesID, "Notes", notesSecret, notesCallback)

	elsewhere := s.SeedGoogleAccount(t, "Grace Hopper", "grace@example.com", "google-grace")
	connect(t, s, elsewhere.ID, notes)

	unlinked := seedVocaAccount(t, s, "Alan Turing", "alan@example.com")
	exec(t, s, `UPDATE connections SET revoked_at = ? WHERE account_id = ?`, s.Clock.Now(), unlinked.ID)

	// Unlinked from Voca while still linked to another Client.
	connect(t, s, unlinked.ID, notes)

	deleted := seedVocaAccount(t, s, "Edsger Dijkstra", "edsger@example.com")
	exec(t, s, `UPDATE accounts SET deleted_at = ?, name = '', email = '' WHERE id = ?`, s.Clock.Now(), deleted.ID)

	others := map[string]string{
		"signed in to another Client": elsewhere.Subject,
		"unlinked":                    unlinked.Subject,
		"deleted":                     deleted.Subject,
		"never existed":               unknownSubject(t),
		"empty":                       "",
		"malformed":                   "acc_1",
		"an email":                    ada.Email,
		"NUL byte":                    "acc_\x00",
		"very long":                   strings.Repeat("a", 1000),
	}

	asked := []string{ada.Subject}

	for name, subject := range others {
		t.Run(name, func(t *testing.T) {
			response := send(t, s, path, bodyOf(t, []string{subject}), asVoca)

			wantOnly(t, accountsIn(t, s, response))
		})

		asked = append(asked, subject)
	}

	wantOnly(t, lookUp(t, s, asked...), ada.Subject)
}

func TestLookUpAfterSigningInAgain(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	exec(t, s, `UPDATE connections SET revoked_at = ?`, s.Clock.Now())

	wantOnly(t, lookUp(t, s, ada.Subject))

	s.SeedSession(t, ada.ID, s.Clock.Now(), s.Clock.Now())
	s.CodeFrom(t, s.Authorize(t, apptest.AuthorizeParams()).Location(t).String())

	wantOnly(t, lookUp(t, s, ada.Subject), ada.Subject)
}

func TestLookUpWithNoMatch(t *testing.T) {
	s := apptest.New(t)

	wantOnly(t, lookUp(t, s, unknownSubject(t), unknownSubject(t)))
}

func TestLookUpReturnsDuplicateOnce(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	grace := seedVocaAccount(t, s, "Grace Hopper", "grace@example.com")

	got := lookUp(t, s, ada.Subject, grace.Subject, ada.Subject)

	wantOnly(t, got, ada.Subject, grace.Subject)
}

func TestLookUpLimits(t *testing.T) {
	s := apptest.New(t)

	subjects := make([]string, 0, 201)
	for range 201 {
		subjects = append(subjects, unknownSubject(t))
	}

	at := s.Clock.Now()
	for _, subject := range subjects {
		exec(t, s,
			`WITH created AS (INSERT INTO accounts (subject, name, email) VALUES (?, 'Ada', 'ada@example.com') RETURNING id)
			 INSERT INTO connections (account_id, client_id, first_used_at, last_used_at) SELECT id, ?, ?, ? FROM created`,
			subject,
			s.VocaID,
			at,
			at,
		)
	}

	wantOnly(t, lookUp(t, s, subjects[:200]...), subjects[:200]...)

	duplicates := make([]string, 201)
	for i := range duplicates {
		duplicates[i] = subjects[0]
	}

	refused := map[string]string{
		"201":              bodyOf(t, subjects),
		"201, all one":     bodyOf(t, duplicates),
		"none":             `{"subjects": []}`,
		"null":             `{"subjects": null}`,
		"no subjects":      `{}`,
		"not a list":       `{"subjects": "` + subjects[0] + `"}`,
		"not text":         `{"subjects": [1]}`,
		"not JSON":         `subjects=` + subjects[0],
		"an endless field": `{"subjects": ["` + subjects[0] + `"], "x": "` + strings.Repeat("x", 100<<10) + `"}`,
		"nothing":          ``,
	}

	for name, body := range refused {
		t.Run(name, func(t *testing.T) {
			response := send(t, s, path, body, asVoca)

			if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
				t.Errorf("status = %d, body %s, want an empty 400", response.StatusCode, response.Body)
			}
		})
	}
}

func TestLookUpRefusesCredentials(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	gone := s.SeedClient(t, "gone", "Gone", notesSecret, "https://gone.example.com/callback")
	connect(t, s, ada.ID, gone)
	exec(t, s, `UPDATE clients SET deleted_at = ? WHERE id = ?`, s.Clock.Now(), gone)

	// The Browser is signed in from here on, so every refusal below also carries the Person's cookie.
	s.SeedSession(t, ada.ID, s.Clock.Now(), s.Clock.Now())
	accessToken, idToken := signInToVoca(t, s)

	basic := func(id, secret string) func(*http.Request) {
		return func(r *http.Request) { r.SetBasicAuth(id, secret) }
	}
	header := func(value string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", value) }
	}

	tests := []struct {
		name  string
		prove func(*http.Request)
	}{
		{"the Person's cookie only", func(*http.Request) {}},
		{"the Person's access token", header("Bearer " + accessToken)},
		{"the Person's ID token", header("Bearer " + idToken)},
		{"the access token as the secret", basic(apptest.VocaClientID, accessToken)},
		{"wrong secret", basic(apptest.VocaClientID, "wrong")},
		{"empty secret", basic(apptest.VocaClientID, "")},
		{"another Client's secret", basic(apptest.VocaClientID, notesSecret)},
		{"unregistered Client", basic("nobody", apptest.VocaSecret)},
		{"deleted Client", basic("gone", notesSecret)},
		{"nothing in the header", basic("", "")},
		{"bad encoding", basic(apptest.VocaClientID, "%zz")},
		{"NUL byte in the Client", basic("voca%00", apptest.VocaSecret)},
		{"not base64", header("Basic !!!")},
	}

	var first []byte

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(t, s, path, bodyOf(t, []string{ada.Subject}), tt.prove)

			if response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body %s)", response.StatusCode, response.Body)
			}
			if !strings.HasPrefix(response.Header.Get("WWW-Authenticate"), "Basic") {
				t.Errorf("WWW-Authenticate = %q, want Basic", response.Header.Get("WWW-Authenticate"))
			}

			var got struct {
				Tag string `json:"_tag"`
			}
			response.JSON(t, &got)
			if got.Tag != "InvalidClient" {
				t.Errorf("_tag = %q, want InvalidClient", got.Tag)
			}

			if first == nil {
				first = response.Body
			}
			if !bytes.Equal(response.Body, first) {
				t.Errorf("body %s, want the same for every refusal: %s", response.Body, first)
			}
		})
	}

	t.Run("checked before the body", func(t *testing.T) {
		response := send(t, s, path, `{`, func(*http.Request) {})

		if response.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401 (body %s)", response.StatusCode, response.Body)
		}
	})
}

// signInToVoca signs the Browser's Person in to Voca and returns the tokens Voca gets.
func signInToVoca(t *testing.T, s *apptest.Server) (accessToken, idToken string) {
	t.Helper()

	code := s.CodeFrom(t, s.Authorize(t, apptest.AuthorizeParams()).Location(t).String())
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {apptest.VocaCallback},
		"code_verifier": {apptest.PKCEVerifier},
	}

	r, err := http.NewRequest(http.MethodPost, s.URL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	asVoca(r)

	var tokens struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	s.Do(t, s.Browser, r).JSON(t, &tokens)

	if tokens.AccessToken == "" || tokens.IDToken == "" {
		t.Fatal("the token exchange returned no tokens")
	}

	return tokens.AccessToken, tokens.IDToken
}

// TestLookUpIsPerClient also proves the credentials are decoded as the token endpoint decodes them.
func TestLookUpIsPerClient(t *testing.T) {
	const secret = "notes+secret%2F:with/odd characters-0123456789"

	s := apptest.New(t)
	notes := s.SeedClient(t, notesID, "Notes", secret, notesCallback)

	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	grace := s.SeedGoogleAccount(t, "Grace Hopper", "grace@example.com", "google-grace")
	connect(t, s, grace.ID, notes)
	both := seedVocaAccount(t, s, "Alan Turing", "alan@example.com")
	connect(t, s, both.ID, notes)

	body := bodyOf(t, []string{ada.Subject, grace.Subject, both.Subject})

	toVoca := send(t, s, path, body, asVoca)
	wantOnly(t, accountsIn(t, s, toVoca), ada.Subject, both.Subject)

	toNotes := send(t, s, path, body, func(r *http.Request) {
		r.SetBasicAuth(notesID, url.QueryEscape(secret))
	})
	wantOnly(t, accountsIn(t, s, toNotes), grace.Subject, both.Subject)
}

func TestLookUpChangesNothing(t *testing.T) {
	s := apptest.New(t)
	ada := seedVocaAccount(t, s, "Ada Lovelace", "ada@example.com")
	s.SeedSession(t, ada.ID, s.Clock.Now(), s.Clock.Now())

	snapshot := func() string {
		var rows string
		err := s.DB.
			Raw(`SELECT concat(
			         (SELECT string_agg(c::text, ' ') FROM connections c), ' | ',
			         (SELECT string_agg(x::text, ' ') FROM sessions x), ' | ',
			         (SELECT string_agg(a::text, ' ') FROM accounts a), ' | ',
			         (SELECT count(*) FROM session_clients))`).
			Row().
			Scan(&rows)
		if err != nil {
			t.Fatal(err)
		}

		return rows
	}

	before := snapshot()
	s.Clock.Advance(time.Hour)

	response := send(t, s, path, bodyOf(t, []string{ada.Subject}), asVoca)
	wantOnly(t, accountsIn(t, s, response), ada.Subject)

	if after := snapshot(); after != before {
		t.Errorf("rows changed from %s to %s", before, after)
	}
	if cookies := response.Header.Values("Set-Cookie"); len(cookies) != 0 {
		t.Errorf("Set-Cookie = %v, want none", cookies)
	}
}
