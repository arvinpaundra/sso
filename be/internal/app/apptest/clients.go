package apptest

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// App is a registered Client, as its own server acts.
type App struct {
	ID       int64
	ClientID string
	Secret   string
	Callback string
}

// Voca is the Client every Server starts with.
func (s *Server) Voca() App {
	return App{
		ID:       s.VocaID,
		ClientID: VocaClientID,
		Secret:   VocaSecret,
		Callback: VocaCallback,
	}
}

// SeedApp registers another Client, with an address for each notice: logout and Account deletion.
func (s *Server) SeedApp(t *testing.T, clientID string) App {
	t.Helper()

	app := App{
		ClientID: clientID,
		Secret:   clientID + "-secret-0123456789abcdefghijklmnop",
		Callback: "https://" + clientID + ".example.com/callback",
	}
	app.ID = s.SeedClient(t, app.ClientID, clientID, app.Secret, app.Callback)

	s.RegisterNotices(t, app)

	return app
}

// RegisterNotices gives the Client its address for logout notices and for deletion notices.
func (s *Server) RegisterNotices(t *testing.T, app App) {
	t.Helper()

	s.SetLogoutURIs(t, app.ID, nil, s.Backchannel.URL(app.ClientID))

	err := s.DB.Exec(
		`UPDATE clients SET account_deletion_uri = ? WHERE id = ?`,
		s.Backchannel.DeletionURL(app.ClientID),
		app.ID,
	).Error
	if err != nil {
		t.Fatal(err)
	}
}

// AllowDeletion lets the Client delete Accounts, as the Operator does.
func (s *Server) AllowDeletion(t *testing.T, app App) {
	t.Helper()

	err := s.DB.Exec(`UPDATE clients SET can_delete_accounts = true WHERE id = ?`, app.ID).Error
	if err != nil {
		t.Fatal(err)
	}
}

// Tokens are what a Client gets for a code.
type Tokens struct {
	ID     string `json:"id_token"`
	Access string `json:"access_token"`
}

// AuthorizeApp sends the Browser to /authorize for the Client and returns the answer.
func (s *Server) AuthorizeApp(t *testing.T, app App) Response {
	t.Helper()

	params := AuthorizeParams()
	params.Set("client_id", app.ClientID)
	params.Set("redirect_uri", app.Callback)

	return s.Authorize(t, params)
}

// SilentCode signs the Browser's SSO Session in to the Client, with no page shown, and returns the
// Authorization Code.
func (s *Server) SilentCode(t *testing.T, app App) string {
	t.Helper()

	location := s.AuthorizeApp(t, app).Location(t)
	if location.Path != "/authorize/callback" {
		t.Fatalf("redirect to %s, want a silent sign-in to %s", location, app.ClientID)
	}

	toClient := s.Get(t, location.String()).Location(t)

	code := toClient.Query().Get("code")
	if code == "" || !strings.HasPrefix(toClient.String(), app.Callback+"?") {
		t.Fatalf("redirect to %s, want %s's callback with a code", toClient, app.ClientID)
	}

	return code
}

// ExchangeCode trades a code for tokens as the Client's server does, and returns the answer as it is.
func (s *Server) ExchangeCode(t *testing.T, app App, code string) Response {
	t.Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {app.Callback},
		"code_verifier": {PKCEVerifier},
	}

	return s.fromServer(t, app, http.MethodPost, "/oauth/token", form, nil)
}

// SignInTo signs the Browser's SSO Session in to the Client silently and returns its tokens.
func (s *Server) SignInTo(t *testing.T, app App) Tokens {
	t.Helper()

	response := s.ExchangeCode(t, app, s.SilentCode(t, app))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("token exchange status = %d, body %s", response.StatusCode, response.Body)
	}

	var tokens Tokens
	response.JSON(t, &tokens)

	return tokens
}

// Userinfo asks for the Person's details with an access token.
func (s *Server) Userinfo(t *testing.T, accessToken string) Response {
	t.Helper()

	r, err := http.NewRequest(http.MethodGet, s.URL+"/userinfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+accessToken)

	return s.Do(t, s.NewBrowser(t), r)
}

// Unlink asks, as the Client's server does, to unlink the Client from the Account the ID token names.
// An empty ID token sends none.
func (s *Server) Unlink(t *testing.T, app App, idToken string) Response {
	t.Helper()

	form := url.Values{}
	if idToken != "" {
		form.Set("id_token", idToken)
	}

	return s.fromServer(t, app, http.MethodPost, "/account/unlink", form, nil)
}

// DeleteAccount asks, as the Client's server does, to delete the Account the ID token names. An empty
// ID token sends none.
func (s *Server) DeleteAccount(t *testing.T, app App, idToken string) Response {
	t.Helper()

	header := http.Header{}
	if idToken != "" {
		header.Set("ID-Token", idToken)
	}

	return s.fromServer(t, app, http.MethodDelete, "/account", nil, header)
}

// fromServer sends a request authenticated with the Client's secret and no cookies. A nil form sends
// no body.
func (s *Server) fromServer(
	t *testing.T,
	app App,
	method string,
	path string,
	form url.Values,
	header http.Header,
) Response {
	t.Helper()

	r, err := http.NewRequest(method, s.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}

	for name, values := range header {
		r.Header[http.CanonicalHeaderKey(name)] = values
	}

	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	r.SetBasicAuth(app.ClientID, app.Secret)

	return s.Do(t, s.NewBrowser(t), r)
}
