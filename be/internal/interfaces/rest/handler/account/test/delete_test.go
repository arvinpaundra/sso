package test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app/apptest"
)

// allowedVoca is Voca with both of its notice addresses, and allowed to delete Accounts.
func allowedVoca(t *testing.T, s *apptest.Server) apptest.App {
	t.Helper()

	voca := s.Voca()
	s.RegisterNotices(t, voca)
	s.AllowDeletion(t, voca)

	return voca
}

// deleteAda deletes the Account the ID token names, through the Client.
func deleteAda(t *testing.T, s *apptest.Server, app apptest.App, idToken string) {
	t.Helper()

	response := s.DeleteAccount(t, app, idToken)
	wantStatus(t, s, response, http.StatusNoContent)

	if len(response.Body) != 0 {
		t.Errorf("body = %s, want none", response.Body)
	}
}

// tables lists the tables that can hold personal data.
func tables(t *testing.T, s *apptest.Server) []string {
	t.Helper()

	var names []string

	err := s.DB.Raw(
		`SELECT quote_ident(table_name) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name NOT IN ('schema_migrations', 'clients')`,
	).Scan(&names).Error
	if err != nil {
		t.Fatal(err)
	}

	return names
}

func exec(t *testing.T, s *apptest.Server, query string, args ...any) {
	t.Helper()

	if err := s.DB.Exec(query, args...).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func TestDeleteLeavesNothingThatNamesThePerson(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)

	ada, _ := adaSignedIn(t, s)

	// Ada also has a Google login and a picture, and her email is wherever a sign-in leaves it.
	exec(t, s, `UPDATE accounts SET picture_url = 'https://pictures.example.com/ada.png' WHERE id = ?`, ada.ID)
	exec(t, s,
		`INSERT INTO identities (account_id, provider, provider_subject, email, name)
		 VALUES (?, 'google', 'google-login-of-ada', 'ada@example.com', 'Ada Lovelace')`,
		ada.ID,
	)
	exec(t, s,
		`INSERT INTO sign_in_failures (email, failed_at, cleared_at)
		 VALUES ('ada@example.com', now(), NULL), ('ada@example.com', now(), now())`,
	)

	params := apptest.AuthorizeParams()
	params.Set("login_hint", "ada@example.com")

	s.Browser = s.NewBrowser(t)
	s.Authorize(t, params)
	abandoned := s.StartSignIn(t)
	exec(t, s,
		`UPDATE auth_requests SET google_outcome = 'email_has_password', google_outcome_email = 'ada@example.com' WHERE id = ?`,
		abandoned,
	)

	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)
	tokens := s.SignInTo(t, voca)

	deleteAda(t, s, voca, tokens.ID)

	for _, table := range tables(t, s) {
		for _, personal := range []string{"ada@example.com", "Ada Lovelace", "google-login-of-ada", "pictures.example.com"} {
			query := `SELECT count(*) FROM ` + table + ` r WHERE strpos(lower(r::text), lower(?)) > 0`

			if n := s.Count(t, query, personal); n != 0 {
				t.Errorf("%s still holds %q in %d rows", table, personal, n)
			}
		}
	}

	kept := s.Count(t,
		`SELECT count(*) FROM accounts
		 WHERE id = ? AND subject = ? AND deleted_at IS NOT NULL
		   AND name = '' AND email = '' AND password_hash IS NULL AND picture_url IS NULL`,
		ada.ID,
		ada.Subject,
	)
	if kept != 1 {
		t.Error("want the Account's row kept with its Subject, marked deleted and masked")
	}

	logins := s.Count(t,
		`SELECT count(*) FROM identities
		 WHERE account_id = ? AND deleted_at IS NOT NULL AND provider_subject = '' AND email = '' AND name IS NULL`,
		ada.ID,
	)
	if logins != 1 {
		t.Error("want the Google login's row kept, marked deleted and masked")
	}
}

func TestDeleteSignsThePersonOutEverywhere(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)
	notes := s.SeedApp(t, "notes")

	ada, _ := adaSignedIn(t, s)
	laptop := s.Browser
	vocaTokens := s.SignInTo(t, voca)
	unusedCode := s.SilentCode(t, voca)

	phone := s.NewBrowser(t)
	s.Browser = phone
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)
	notesTokens := s.SignInTo(t, notes)

	deleteAda(t, s, voca, vocaTokens.ID)

	for name, browser := range map[string]*http.Client{"laptop": laptop, "phone": phone} {
		s.Browser = browser

		for _, app := range []apptest.App{voca, notes} {
			if location := s.AuthorizeApp(t, app).Location(t); location.Path != "/login" {
				t.Errorf("%s: signing in to %s goes to %s, want the sign-in page", name, app.ClientID, location)
			}
		}

		if me := s.GetAPI(t, "/api/me"); me.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: /api/me = %d, want 401", name, me.StatusCode)
		}
	}

	for _, token := range []string{vocaTokens.Access, notesTokens.Access} {
		if got := s.Userinfo(t, token); got.StatusCode == http.StatusOK {
			t.Errorf("an earlier access token still reads %s", got.Body)
		}
	}

	if got := s.ExchangeCode(t, voca, unusedCode); got.StatusCode == http.StatusOK {
		t.Error("an earlier code still gives tokens")
	}

	wantError(t, s, s.DeleteAccount(t, voca, vocaTokens.ID), http.StatusUnauthorized, "login_required")
	wantError(t, s, s.Unlink(t, notes, notesTokens.ID), http.StatusUnauthorized, "login_required")

	for _, app := range []apptest.App{voca, notes} {
		if n := liveConnections(t, s, ada.ID, app.ID); n != 0 {
			t.Errorf("%s is still linked", app.ClientID)
		}
	}
}

func TestDeletedEmailAndPasswordNoLongerWork(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)
	adaSignedIn(t, s)

	deleteAda(t, s, voca, s.SignInTo(t, voca).ID)

	signIn := s.PostAPI(t, "/api/sign-in", map[string]any{
		"email":    "ada@example.com",
		"password": password,
	})
	wantStatus(t, s, signIn, http.StatusUnauthorized)

	if !strings.Contains(string(signIn.Body), `"InvalidCredentials"`) {
		t.Errorf("body = %s, want InvalidCredentials", signIn.Body)
	}

	wantStatus(t, s, s.PostAPI(t, "/api/reset-links", map[string]any{"email": "ada@example.com"}), http.StatusOK)
	s.Settle(t)

	if n := len(s.Mail.PasswordResets()) + len(s.Mail.GoogleAccounts()); n != 0 {
		t.Errorf("a reset request sent %d emails, want none", n)
	}
}

func TestDeletionExpiresLinksSentEarlier(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", "ada@example.com", password, false)

	wantStatus(t, s, s.PostAPI(t, "/api/confirmation-links", map[string]any{"email": ada.Email}), http.StatusOK)
	confirmation := s.LastToken(t)

	wantStatus(t, s, s.PostAPI(t, "/api/reset-links", map[string]any{"email": ada.Email}), http.StatusOK)
	s.Settle(t)
	reset := s.LastResetToken(t)

	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)
	deleteAda(t, s, voca, s.SignInTo(t, voca).ID)

	expired := s.PostAPI(t, "/api/confirm-email", map[string]any{"token": confirmation})
	wantStatus(t, s, expired, http.StatusGone)

	var link struct {
		Email *string `json:"email"`
	}
	expired.JSON(t, &link)

	if link.Email != nil {
		t.Errorf("email = %q, want null for a deleted Account", *link.Email)
	}

	wantStatus(t, s, s.PostAPI(t, "/api/reset-links/check", map[string]any{"token": reset}), http.StatusGone)
	wantStatus(t, s,
		s.PostAPI(t, "/api/reset-password", map[string]any{"token": reset, "password": "another good password"}),
		http.StatusGone,
	)

	for _, table := range []string{"email_confirmations", "password_resets"} {
		query := `SELECT count(*) FROM ` + table + ` WHERE account_id = ? AND used_at IS NULL AND revoked_at IS NULL`

		if n := s.Count(t, query, ada.ID); n != 0 {
			t.Errorf("%s has %d links still open, want none", table, n)
		}
	}
}

// signInWithGoogle signs the Browser in with the Google login, as a Person who opened the sign-in page.
func signInWithGoogle(t *testing.T, s *apptest.Server, user apptest.GoogleUser) {
	t.Helper()

	toGoogle := s.Get(t, "/login/google").Location(t)

	query := url.Values{
		"state": {toGoogle.Query().Get("state")},
		"code":  {s.Google.Code(user.Claims())},
	}

	response := s.Get(t, "/callback/google?"+query.Encode())
	if location := response.Location(t); location.Path != "/" {
		t.Fatalf("Google sign-in goes to %s, want / (server errors %v)", location, s.Errors())
	}
}

func TestTheSameGoogleLoginStartsANewAccount(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)

	user := apptest.GoogleUser{
		Subject:       "google-ada",
		Email:         "ada@example.com",
		EmailVerified: true,
		Name:          "Ada Lovelace",
	}

	signInWithGoogle(t, s, user)
	first := s.SignInTo(t, voca)
	deleteAda(t, s, voca, first.ID)

	signInWithGoogle(t, s, user)
	second := s.SignInTo(t, voca)

	if subjectOf(t, first.ID) == subjectOf(t, second.ID) {
		t.Error("the same Google login got the deleted Account's Subject")
	}

	// A third Account shows that masked logins never clash with each other.
	deleteAda(t, s, voca, second.ID)
	signInWithGoogle(t, s, user)
}

func TestSigningUpWithTheSameEmailStartsANewAccount(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)
	ada, _ := adaSignedIn(t, s)

	deleteAda(t, s, voca, s.SignInTo(t, voca).ID)

	signUp := s.PostAPI(t, "/api/sign-up", map[string]any{
		"name":     "Ada Lovelace",
		"email":    "ada@example.com",
		"password": password,
	})
	wantStatus(t, s, signUp, http.StatusOK)
	wantStatus(t, s, s.PostAPI(t, "/api/confirm-email", map[string]any{"token": s.LastToken(t)}), http.StatusOK)

	if got := subjectOf(t, s.SignInTo(t, voca).ID); got == ada.Subject {
		t.Error("the new Account got the deleted Account's Subject")
	}
}

func TestDeletionTellsEveryLinkedClientAndNoOther(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)
	notes := s.SeedApp(t, "notes")
	unlinked := s.SeedApp(t, "unlinked")
	logoutOnly := s.SeedApp(t, "logout-only")
	neverUsed := s.SeedApp(t, "never-used")
	silent := s.SeedApp(t, "silent")

	exec(t, s, `UPDATE clients SET account_deletion_uri = NULL WHERE id = ?`, logoutOnly.ID)
	exec(t, s, `UPDATE clients SET account_deletion_uri = NULL, backchannel_logout_uri = NULL WHERE id = ?`, silent.ID)

	ada, _ := adaSignedIn(t, s)

	// Notes was linked from a browser the Person signed out of since.
	s.SignInTo(t, notes)
	signOut(t, s)
	exec(t, s, `UPDATE logout_deliveries SET delivered_at = now() WHERE delivered_at IS NULL`)

	before := s.Count(t, `SELECT count(*) FROM logout_deliveries`)

	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	tokens := s.SignInTo(t, voca)
	s.SignInTo(t, logoutOnly)
	s.SignInTo(t, silent)
	wantStatus(t, s, s.Unlink(t, unlinked, s.SignInTo(t, unlinked).ID), http.StatusNoContent)

	deleteAda(t, s, voca, tokens.ID)

	want := map[string]struct{ deletions, logouts int64 }{
		"voca":        {deletions: 1, logouts: 1},
		"notes":       {deletions: 1, logouts: 0},
		"logout-only": {deletions: 0, logouts: 1},
	}

	var total int64

	for _, app := range []apptest.App{voca, notes, unlinked, logoutOnly, neverUsed, silent} {
		deletions := s.Count(t,
			`SELECT count(*) FROM logout_deliveries WHERE client_id = ? AND account_id = ? AND event = 'account_deleted'`,
			app.ID,
			ada.ID,
		)
		logouts := s.Count(t,
			`SELECT count(*) FROM logout_deliveries WHERE client_id = ? AND event = 'logout'`,
			app.ID,
		)

		if app.ClientID == "notes" {
			logouts -= before
		}

		if deletions != want[app.ClientID].deletions || logouts != want[app.ClientID].logouts {
			t.Errorf("%s is owed %d deletion and %d logout notices, want %+v", app.ClientID, deletions, logouts, want[app.ClientID])
		}

		total += deletions + logouts
	}

	if total != 4 {
		t.Errorf("notices owed = %d, want 4", total)
	}

	waitForDeletionNotice(t, s, voca)
	waitForDeletionNotice(t, s, notes)
}

// waitForDeletionNotice waits until the Client was told of the deletion, for at most 10 seconds.
func waitForDeletionNotice(t *testing.T, s *apptest.Server, app apptest.App) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		for _, notice := range s.Backchannel.Received() {
			if notice.Path == "/"+app.ClientID+"/account-deleted" {
				return
			}
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Errorf("%s was not told of the deletion within 10 seconds; server errors %v", app.ClientID, s.Errors())
}

func TestDeletionThatFailsPartWayChangesNothing(t *testing.T) {
	// The database refuses one of the writes.
	refusals := map[string]string{
		"accounts":          "deleted_at IS NULL",
		"identities":        "deleted_at IS NULL",
		"sessions":          "revoked_at IS NULL",
		"connections":       "revoked_at IS NULL",
		"auth_requests":     "revoked_at IS NULL",
		"logout_deliveries": "event <> 'account_deleted'",
	}

	for table, allowed := range refusals {
		t.Run(table, func(t *testing.T) {
			s := apptest.New(t)
			voca := allowedVoca(t, s)

			ada := s.SeedGoogleAccount(t, "Ada Lovelace", "ada@example.com", "google-ada")
			now := s.Clock.Now()
			s.SeedSession(t, ada.ID, now, now)
			tokens := s.SignInTo(t, voca)
			before := snapshot(t, s)

			exec(t, s, `ALTER TABLE `+table+` ADD CONSTRAINT test_refuse CHECK (`+allowed+`)`)

			response := s.DeleteAccount(t, voca, tokens.ID)

			exec(t, s, `ALTER TABLE `+table+` DROP CONSTRAINT test_refuse`)

			wantError(t, s, response, http.StatusInternalServerError, "server_error")

			for _, hidden := range []string{"not implemented", "test_refuse"} {
				if strings.Contains(string(response.Body), hidden) {
					t.Fatalf("body = %s, want no %q", response.Body, hidden)
				}
			}

			if after := snapshot(t, s); after != before {
				t.Errorf("accounts and identities changed:\n%s\nwant\n%s", after, before)
			}

			if me := s.GetAPI(t, "/api/me"); me.StatusCode != http.StatusOK {
				t.Errorf("/api/me = %d, want the Person still signed in", me.StatusCode)
			}

			if n := s.Count(t, `SELECT count(*) FROM logout_deliveries`); n != 0 {
				t.Errorf("notices owed = %d, want none", n)
			}

			if n := liveConnections(t, s, ada.ID, voca.ID); n != 1 {
				t.Error("the Client was unlinked although the deletion failed")
			}

			deleteAda(t, s, voca, tokens.ID)
		})
	}
}

func TestDeletionRefusals(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		code      string
		signedOut bool
		ask       func(*testing.T, *apptest.Server, apptest.App, string) apptest.Response
	}{
		{
			name:   "Client not allowed",
			status: http.StatusForbidden,
			code:   "unauthorized_client",
			ask: func(t *testing.T, s *apptest.Server, _ apptest.App, _ string) apptest.Response {
				notes := s.SeedApp(t, "notes")

				return s.DeleteAccount(t, notes, s.SignInTo(t, notes).ID)
			},
		},
		{
			name:   "no ID token",
			status: http.StatusBadRequest,
			code:   "invalid_request",
			ask: func(t *testing.T, s *apptest.Server, voca apptest.App, _ string) apptest.Response {
				return s.DeleteAccount(t, voca, "")
			},
		},
		{
			name:   "ID token in the query",
			status: http.StatusBadRequest,
			code:   "invalid_request",
			ask: func(t *testing.T, s *apptest.Server, voca apptest.App, idToken string) apptest.Response {
				query := url.Values{"id_token": {idToken}}.Encode()

				r, err := http.NewRequest(http.MethodDelete, s.URL+"/account?"+query, nil)
				if err != nil {
					t.Fatal(err)
				}
				r.SetBasicAuth(voca.ClientID, voca.Secret)

				return s.Do(t, s.Browser, r)
			},
		},
		{
			name:   "signed with another key",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, voca apptest.App, idToken string) apptest.Response {
				return s.DeleteAccount(t, voca, resigned(t, idToken))
			},
		},
		{
			name:   "issued to another Client",
			status: http.StatusUnauthorized,
			code:   "login_required",
			ask: func(t *testing.T, s *apptest.Server, _ apptest.App, idToken string) apptest.Response {
				notes := s.SeedApp(t, "notes")
				s.AllowDeletion(t, notes)

				return s.DeleteAccount(t, notes, idToken)
			},
		},
		{
			name:   "wrong secret",
			status: http.StatusUnauthorized,
			code:   "invalid_client",
			ask: func(t *testing.T, s *apptest.Server, voca apptest.App, idToken string) apptest.Response {
				voca.Secret = "wrong"

				return s.DeleteAccount(t, voca, idToken)
			},
		},
		{
			name:      "after the Person signed out",
			status:    http.StatusUnauthorized,
			code:      "login_required",
			signedOut: true,
			ask: func(t *testing.T, s *apptest.Server, voca apptest.App, idToken string) apptest.Response {
				signOut(t, s)

				return s.DeleteAccount(t, voca, idToken)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			voca := allowedVoca(t, s)
			ada, _ := adaSignedIn(t, s)
			tokens := s.SignInTo(t, voca)
			before := snapshot(t, s)

			wantError(t, s, tt.ask(t, s, voca, tokens.ID), tt.status, tt.code)

			if after := snapshot(t, s); after != before {
				t.Error("a refused request changed the Account")
			}

			if n := liveConnections(t, s, ada.ID, voca.ID); n != 1 {
				t.Error("a refused request unlinked the Client")
			}

			if n := s.Count(t, `SELECT count(*) FROM logout_deliveries WHERE event = 'account_deleted'`); n != 0 {
				t.Errorf("a refused request owes %d deletion notices, want none", n)
			}

			if tt.signedOut {
				return
			}

			if me := s.GetAPI(t, "/api/me"); me.StatusCode != http.StatusOK {
				t.Errorf("/api/me = %d, want the Person still signed in", me.StatusCode)
			}

			if got := s.Userinfo(t, tokens.Access); got.StatusCode != http.StatusOK {
				t.Errorf("userinfo = %d, want 200", got.StatusCode)
			}
		})
	}
}

func TestDeletionLeavesOtherAccountsAlone(t *testing.T) {
	s := apptest.New(t)
	voca := allowedVoca(t, s)
	adaSignedIn(t, s)
	adaTokens := s.SignInTo(t, voca)

	s.Browser = s.NewBrowser(t)
	grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", password, true)
	now := s.Clock.Now()
	s.SeedSession(t, grace.ID, now, now)
	graceTokens := s.SignInTo(t, voca)
	exec(t, s, `INSERT INTO sign_in_failures (email, failed_at) VALUES ('grace@example.com', now())`)

	deleteAda(t, s, voca, adaTokens.ID)

	if me := s.GetAPI(t, "/api/me"); me.StatusCode != http.StatusOK || !strings.Contains(string(me.Body), "Grace Hopper") {
		t.Errorf("/api/me = %d %s, want Grace still signed in", me.StatusCode, me.Body)
	}

	if got := s.Userinfo(t, graceTokens.Access); got.StatusCode != http.StatusOK {
		t.Errorf("another Person's access token = %d, want 200", got.StatusCode)
	}

	if n := liveConnections(t, s, grace.ID, voca.ID); n != 1 {
		t.Error("another Person's Connection was revoked")
	}

	if n := s.Count(t, `SELECT count(*) FROM sign_in_failures WHERE email = 'grace@example.com' AND cleared_at IS NULL`); n != 1 {
		t.Error("another Person's sign-in failures changed")
	}
}
