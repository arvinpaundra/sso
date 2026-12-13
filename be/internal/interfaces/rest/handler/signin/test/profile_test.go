package test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/app/apptest"
)

// seedSignedInAda creates Ada's Account and gives its SSO Session to the Browser.
func seedSignedInAda(t *testing.T, s *apptest.Server) apptest.Account {
	t.Helper()

	ada := s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
	now := s.Clock.Now()
	s.SeedSession(t, ada.ID, now, now)

	return ada
}

func changeName(t *testing.T, s *apptest.Server, name string) apptest.Response {
	t.Helper()

	return s.PatchAPI(t, "/api/me", map[string]any{"name": name})
}

// wantName fails the test unless the Account is stored with name.
func wantName(t *testing.T, s *apptest.Server, accountID int64, name string) {
	t.Helper()

	if n := s.Count(t, `SELECT count(*) FROM accounts WHERE id = ? AND name = ?`, accountID, name); n != 1 {
		t.Errorf("Account %d is not stored with the name %q", accountID, name)
	}
}

func TestChangeName(t *testing.T) {
	long := strings.Repeat("é", 100)

	tests := []struct {
		name  string
		typed string
		want  string
	}{
		{"a new name", "Ada King", "Ada King"},
		{"spaces around it are removed", "  Ada King  ", "Ada King"},
		{"100 characters", long, long},
		{"the name it already has", "Ada Lovelace", "Ada Lovelace"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada := seedSignedInAda(t, s)

			response := changeName(t, s, tt.typed)

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
			}

			var got account
			response.JSON(t, &got)

			if got.Name != tt.want || got.Email != adaEmail || got.PictureURL != nil {
				t.Errorf("answer = %+v, want %q, %s and no picture", got, tt.want, adaEmail)
			}

			wantName(t, s, ada.ID, tt.want)

			var me account
			s.GetAPI(t, "/api/me").JSON(t, &me)

			if me.Name != tt.want {
				t.Errorf("/api/me name = %q, want %q", me.Name, tt.want)
			}
		})
	}
}

func TestChangeNameRefusesAnInvalidBody(t *testing.T) {
	tests := []struct {
		name string
		body any
	}{
		{"an empty name", map[string]any{"name": ""}},
		{"only spaces", map[string]any{"name": "   "}},
		{"101 characters", map[string]any{"name": strings.Repeat("a", 101)}},
		{"no name", map[string]any{}},
		{"a null name", map[string]any{"name": nil}},
		{"a name that isn't text", map[string]any{"name": 7}},
		{"a body that isn't an object", "Ada King"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			ada := seedSignedInAda(t, s)

			response := s.PatchAPI(t, "/api/me", tt.body)

			if response.StatusCode != http.StatusBadRequest || len(response.Body) != 0 {
				t.Errorf("answer = %d %s, want an empty 400", response.StatusCode, response.Body)
			}

			wantName(t, s, ada.ID, "Ada Lovelace")
		})
	}
}

func TestChangeNameSignedOut(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, s *apptest.Server)
	}{
		{"no cookie", func(*testing.T, *apptest.Server) {}},
		{"an unknown cookie", func(t *testing.T, s *apptest.Server) {
			s.SetSessionCookie(t, "not-a-session")
		}},
		{"a sign-in that was ended", func(t *testing.T, s *apptest.Server) {
			now := s.Clock.Now()
			grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", adaPassword, true)
			id := s.SeedSession(t, grace.ID, now, now)

			if err := s.DB.Exec(`UPDATE sessions SET revoked_at = ? WHERE id = ?`, now, id).Error; err != nil {
				t.Fatal(err)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apptest.New(t)
			s.SeedPasswordAccount(t, "Ada Lovelace", adaEmail, adaPassword, true)
			tt.seed(t, s)

			response := changeName(t, s, "Ada King")

			wantError(t, response, http.StatusUnauthorized, "NotSignedIn")

			if n := s.Count(t, `SELECT count(*) FROM accounts WHERE name = 'Ada King'`); n != 0 {
				t.Errorf("Accounts with the new name = %d, want 0", n)
			}
		})
	}
}

// An Account named in the body is ignored: only the SSO Session says whose name changes.
func TestChangeNameChangesOnlyTheSignedInAccount(t *testing.T) {
	s := apptest.New(t)
	grace := s.SeedPasswordAccount(t, "Grace Hopper", "grace@example.com", adaPassword, true)
	ada := seedSignedInAda(t, s)

	response := s.PatchAPI(t, "/api/me", map[string]any{
		"name":    "Ada King",
		"id":      grace.ID,
		"subject": grace.Subject,
		"email":   "grace@example.com",
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	wantName(t, s, ada.ID, "Ada King")
	wantName(t, s, grace.ID, "Grace Hopper")

	if n := s.Count(t, `SELECT count(*) FROM accounts WHERE id = ? AND email = ?`, ada.ID, adaEmail); n != 1 {
		t.Error("changing the name changed the email too")
	}
}

func TestChangeNameFailure(t *testing.T) {
	s := apptest.New(t)
	ada := seedSignedInAda(t, s)

	refuse := []string{
		`CREATE FUNCTION refuse_rename() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`,
		`CREATE TRIGGER refuse_rename BEFORE UPDATE ON accounts FOR EACH ROW EXECUTE FUNCTION refuse_rename()`,
	}
	t.Cleanup(func() {
		if err := s.DB.Exec(`DROP FUNCTION IF EXISTS refuse_rename() CASCADE`).Error; err != nil {
			t.Error(err)
		}
	})

	for _, statement := range refuse {
		if err := s.DB.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	response := changeName(t, s, "Ada King")

	got := wantError(t, response, http.StatusInternalServerError, "Unexpected")

	if strings.Contains(string(response.Body), "refused") {
		t.Errorf("body %s carries the error's text", response.Body)
	}
	if got.Reference == "" || !strings.Contains(strings.Join(s.Errors(), "\n"), got.Reference) {
		t.Errorf("Reference code %q is not in the log (body %s)", got.Reference, response.Body)
	}

	wantName(t, s, ada.ID, "Ada Lovelace")
}

// Clients read the new name with the access token they already have, and at the next sign-in.
func TestClientsGetTheNewName(t *testing.T) {
	s := apptest.New(t)
	ada := seedSignedInAda(t, s)

	accessToken := accessTokenFor(t, s)

	if response := changeName(t, s, "Ada King"); response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", response.StatusCode, response.Body)
	}

	r, err := http.NewRequest(http.MethodGet, s.URL+"/userinfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+accessToken)

	var info map[string]any
	s.Do(t, s.Browser, r).JSON(t, &info)

	if info["sub"] != ada.Subject || info["name"] != "Ada King" {
		t.Errorf("userinfo = %v, want sub %s and the name Ada King", info, ada.Subject)
	}

	claims := s.Exchange(t, silentCode(t, s))

	if claims.Subject != ada.Subject || claims.Name != "Ada King" {
		t.Errorf("ID token = %+v, want sub %s and the name Ada King", claims, ada.Subject)
	}
}

// silentCode signs the Browser's Person in to Voca with no page, and returns the Authorization Code.
func silentCode(t *testing.T, s *apptest.Server) string {
	t.Helper()

	response := s.Authorize(t, apptest.AuthorizeParams())

	return s.CodeFrom(t, response.Location(t).String())
}

func accessTokenFor(t *testing.T, s *apptest.Server) string {
	t.Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {silentCode(t, s)},
		"redirect_uri":  {apptest.VocaCallback},
		"code_verifier": {apptest.PKCEVerifier},
	}

	r, err := http.NewRequest(http.MethodPost, s.URL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetBasicAuth(apptest.VocaClientID, apptest.VocaSecret)

	response := s.Do(t, s.Browser, r)

	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(response.Body, &tokens); err != nil || tokens.AccessToken == "" {
		t.Fatalf("token answer = %d %s, want an access token", response.StatusCode, response.Body)
	}

	return tokens.AccessToken
}
