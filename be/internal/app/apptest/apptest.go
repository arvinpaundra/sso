// Package apptest runs the whole server for end-to-end tests: real PostgreSQL, real TLS, a fake
// Google, and a browser-like client that keeps cookies and does not follow redirects.
package apptest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/app"
	"github.com/arvinpaundra/sso/internal/config"
	"github.com/arvinpaundra/sso/internal/database"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	"github.com/arvinpaundra/sso/internal/domain/session"
	infraidentity "github.com/arvinpaundra/sso/internal/infrastructure/identity"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

// The registered Client every Server starts with, and the proxy's secret.
const (
	VocaClientID  = "voca"
	VocaSecret    = "voca-secret-0123456789abcdefghijklmnop"
	VocaCallback  = "https://voca.example.com/auth/callback"
	OriginSecret  = "origin-secret-0123456789abcdefghijkl"
	GoogleID      = "google-client.apps.googleusercontent.com"
	GoogleSecret  = "google-secret"
	PKCEVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-0123456789"
	AuthorizeHint = "ada@example.com"
)

// Clock is a fake clock the test moves forward. It starts at the real time, since the provider
// and the fake Google stamp tokens with it.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

// Advance moves the clock forward by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// shared is one migrated database for the test binary: a fresh database per test would mean dozens
// of CREATE DATABASE and migrations per package. Tests in a package run one after another, so each
// New empties it instead.
var shared struct {
	once sync.Once
	db   *gorm.DB
	err  error
}

func sharedDB(t *testing.T) *gorm.DB {
	t.Helper()

	shared.once.Do(func() {
		shared.db, shared.err = database.Open(databasetest.NewURL(t), zap.NewNop())
	})
	if shared.err != nil {
		t.Fatalf("open test database: %v", shared.err)
	}

	var tables []string
	err := shared.db.
		Raw(`SELECT quote_ident(table_name) FROM information_schema.tables
		     WHERE table_schema = 'public' AND table_name <> 'schema_migrations'`).
		Scan(&tables).
		Error
	if err != nil {
		t.Fatal(err)
	}

	if err := shared.db.Exec("TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE").Error; err != nil {
		t.Fatal(err)
	}

	return shared.db
}

// Server is the whole server, started for one test.
type Server struct {
	URL    string // the issuer
	DB     *gorm.DB
	Clock  *Clock
	Google *Google
	Mail   *Mailbox
	VocaID int64

	// SigningKey signs the provider's tokens.
	SigningKey *ecdsa.PrivateKey

	// Backchannel receives the back-channel logout notices sent to the Clients.
	Backchannel *Backchannel

	// Browser keeps cookies, sends the proxy's secret and never follows redirects.
	Browser *http.Client
	// Bare is Browser without the proxy's secret, as if the origin were called directly.
	Bare *http.Client

	background *sync.WaitGroup
	server     *httptest.Server
	logs       *observer.ObservedLogs
}

// New starts a Server with Voca registered.
func New(t *testing.T) *Server {
	t.Helper()

	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := sharedDB(t)
	clock := &Clock{now: time.Now().UTC().Truncate(time.Second)}
	google := newGoogle(t)
	mailbox := &Mailbox{}
	backchannel := newBackchannel(t)
	logCore, logs := observer.New(zap.ErrorLevel)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.NotFoundHandler()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	background := &sync.WaitGroup{}

	handler, err = app.New(app.Deps{
		Context: t.Context(),
		Config: config.Config{
			Issuer:             server.URL,
			SigningKey:         key,
			GoogleClientID:     GoogleID,
			GoogleClientSecret: GoogleSecret,
			OriginSecret:       OriginSecret,
		},
		DB:              db,
		Logger:          zap.New(logCore),
		Clock:           clock,
		Mailer:          mailbox,
		GoogleEndpoints: google.Endpoints(),
		GoogleHTTP:      google.server.Client(),
		LogoutHTTP:      backchannel.client(),
		Background:      background.Go,
	})
	if err != nil {
		t.Fatalf("app.New error = %v", err)
	}

	s := &Server{
		URL:         server.URL,
		DB:          db,
		Clock:       clock,
		Google:      google,
		Mail:        mailbox,
		SigningKey:  key,
		Backchannel: backchannel,
		background:  background,
		server:      server,
		logs:        logs,
	}
	t.Cleanup(func() { s.Settle(t) })

	s.Browser = s.newBrowser(t, true)
	s.Bare = s.newBrowser(t, false)
	s.VocaID = s.SeedClient(t, VocaClientID, "Voca", VocaSecret, VocaCallback)

	return s
}

// Settle waits until the work the server started in the background is done.
func (s *Server) Settle(t *testing.T) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		s.background.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("background work did not finish within 10 seconds")
	}
}

// Errors returns the errors the server logged so far, each with its error field, for failure messages.
func (s *Server) Errors() []string {
	var errors []string

	for _, entry := range s.logs.All() {
		line := entry.Message

		for key, value := range entry.ContextMap() {
			line += fmt.Sprintf(" %s=%v", key, value)
		}

		errors = append(errors, line)
	}

	return errors
}

// NewBrowser returns another browser, with no cookies of its own. Set Browser to it to act as a Person on
// a second device.
func (s *Server) NewBrowser(t *testing.T) *http.Client {
	t.Helper()

	return s.newBrowser(t, true)
}

func (s *Server) newBrowser(t *testing.T, withSecret bool) *http.Client {
	t.Helper()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	transport := s.server.Client().Transport
	if withSecret {
		transport = secretTransport{next: transport}
	}

	return &http.Client{
		Transport: transport,
		Jar:       jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// secretTransport adds the proxy's secret, as the origin proxy does.
type secretTransport struct {
	next http.RoundTripper
}

func (s secretTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Origin-Secret", OriginSecret)

	return s.next.RoundTrip(r)
}

// Response is a read and closed HTTP response.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Location parses the Location header.
func (r Response) Location(t *testing.T) *url.URL {
	t.Helper()

	location, err := url.Parse(r.Header.Get("Location"))
	if err != nil || r.Header.Get("Location") == "" {
		t.Fatalf("Location = %q, want a URL (status %d, body %s)", r.Header.Get("Location"), r.StatusCode, r.Body)
	}

	return location
}

// JSON decodes the body into v.
func (r Response) JSON(t *testing.T, v any) {
	t.Helper()

	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("body %s is not JSON: %v", r.Body, err)
	}
}

// Cookie returns the Set-Cookie named name, or nil.
func (r Response) Cookie(name string) *http.Cookie {
	for _, c := range (&http.Response{Header: r.Header}).Cookies() {
		if c.Name == name {
			return c
		}
	}

	return nil
}

// Do sends r with client and reads the response.
func (s *Server) Do(t *testing.T, client *http.Client, r *http.Request) Response {
	t.Helper()

	response, err := client.Do(r)
	if err != nil {
		t.Fatalf("%s %s: %v", r.Method, r.URL, err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return Response{
		StatusCode: response.StatusCode,
		Header:     response.Header,
		Body:       body,
	}
}

// Get sends GET path (or an absolute URL on this server) from the Browser.
func (s *Server) Get(t *testing.T, path string) Response {
	t.Helper()

	r, err := http.NewRequest(http.MethodGet, s.absolute(path), nil)
	if err != nil {
		t.Fatal(err)
	}

	return s.Do(t, s.Browser, r)
}

// GetAPI sends GET path as the sign-in app does, and checks the answer against the contract.
func (s *Server) GetAPI(t *testing.T, path string) Response {
	t.Helper()

	response := s.Get(t, path)
	CheckContract(t, http.MethodGet, path, response)

	return response
}

// PostAPI sends body as JSON to path as the sign-in app does, and checks the answer against the contract.
func (s *Server) PostAPI(t *testing.T, path string, body any) Response {
	t.Helper()

	return s.sendAPI(t, http.MethodPost, path, body)
}

// PatchAPI is PostAPI with the PATCH method.
func (s *Server) PatchAPI(t *testing.T, path string, body any) Response {
	t.Helper()

	return s.sendAPI(t, http.MethodPatch, path, body)
}

func (s *Server) sendAPI(t *testing.T, method, path string, body any) Response {
	t.Helper()

	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}

	r, err := http.NewRequest(method, s.absolute(path), bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", s.URL)

	response := s.Do(t, s.Browser, r)
	CheckContract(t, method, path, response)

	return response
}

func (s *Server) absolute(path string) string {
	if strings.HasPrefix(path, "https://") {
		return path
	}

	return s.URL + path
}

// SeedClient registers a Client and returns its id.
func (s *Server) SeedClient(t *testing.T, clientID, name, secret, redirectURI string) int64 {
	t.Helper()

	sum := sha256.Sum256([]byte(secret))

	var id int64
	s.scan(t, &id,
		`INSERT INTO clients (client_id, name, logo_url, secret_hash, redirect_uris)
		 VALUES (?, ?, ?, ?, ?) RETURNING id`,
		clientID,
		name,
		"https://"+clientID+".example.com/icon.svg",
		hex.EncodeToString(sum[:]),
		"{"+redirectURI+"}",
	)

	return id
}

// SetLogoutURIs registers the Client's addresses for after sign-out and, unless backchannel is "", its
// back-channel logout address.
func (s *Server) SetLogoutURIs(t *testing.T, clientID int64, postLogout []string, backchannel string) {
	t.Helper()

	var backchannelURI *string
	if backchannel != "" {
		backchannelURI = &backchannel
	}

	err := s.DB.Exec(
		`UPDATE clients SET post_logout_redirect_uris = ?, backchannel_logout_uri = ? WHERE id = ?`,
		"{"+strings.Join(postLogout, ",")+"}",
		backchannelURI,
		clientID,
	).Error
	if err != nil {
		t.Fatal(err)
	}
}

// Account is a seeded Account.
type Account struct {
	ID      int64
	Subject string
	Email   string
}

// SeedPasswordAccount creates an Account that signs in with email and password; confirmed says
// whether its email is confirmed.
func (s *Server) SeedPasswordAccount(t *testing.T, name, email, password string, confirmed bool) Account {
	t.Helper()

	hash, err := infraidentity.NewBcryptHasher().Hash(password)
	if err != nil {
		t.Fatal(err)
	}

	var confirmedAt *time.Time
	if confirmed {
		at := s.Clock.Now()
		confirmedAt = &at
	}

	account := Account{
		Subject: newSubject(t),
		Email:   email,
	}
	s.scan(t, &account.ID,
		`INSERT INTO accounts (subject, name, email, email_confirmed_at, password_hash)
		 VALUES (?, ?, ?, ?, ?) RETURNING id`,
		account.Subject,
		name,
		email,
		confirmedAt,
		hash,
	)

	return account
}

// SeedGoogleAccount creates an Account that signs in with the Google login googleSubject.
func (s *Server) SeedGoogleAccount(t *testing.T, name, email, googleSubject string) Account {
	t.Helper()

	account := Account{
		Subject: newSubject(t),
		Email:   email,
	}
	s.scan(t, &account.ID,
		`INSERT INTO accounts (subject, name, email, email_confirmed_at)
		 VALUES (?, ?, ?, ?) RETURNING id`,
		account.Subject,
		name,
		email,
		s.Clock.Now(),
	)

	err := s.DB.Exec(
		`INSERT INTO identities (account_id, provider, provider_subject, email) VALUES (?, 'google', ?, ?)`,
		account.ID,
		googleSubject,
		email,
	).Error
	if err != nil {
		t.Fatal(err)
	}

	return account
}

// SeedSession creates an SSO Session for the Account, started at startedAt and last used by a
// Client at lastUsedAt, and gives its cookie to the Browser. It returns the session's id.
func (s *Server) SeedSession(t *testing.T, accountID int64, startedAt, lastUsedAt time.Time) int64 {
	t.Helper()

	token := rand.Text()

	var id int64
	s.scan(t, &id,
		`INSERT INTO sessions (id_hash, account_id, created_at, last_used_at) VALUES (decode(?, 'hex'), ?, ?, ?) RETURNING id`,
		hex.EncodeToString(session.HashToken(token)),
		accountID,
		startedAt,
		lastUsedAt,
	)

	s.SetSessionCookie(t, token)

	return id
}

// SetSessionCookie gives the Browser an SSO Session cookie with value token.
func (s *Server) SetSessionCookie(t *testing.T, token string) {
	t.Helper()

	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}

	s.Browser.Jar.SetCookies(u, []*http.Cookie{{
		Name:     "__Host-sid",
		Value:    token,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
	}})
}

// HasCookie reports whether the Browser holds a cookie named name for this server.
func (s *Server) HasCookie(t *testing.T, name string) bool {
	t.Helper()

	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range s.Browser.Jar.Cookies(u) {
		if c.Name == name {
			return true
		}
	}

	return false
}

// Count runs a SELECT count(*) query.
func (s *Server) Count(t *testing.T, query string, args ...any) int64 {
	t.Helper()

	var n int64
	s.scan(t, &n, query, args...)

	return n
}

func (s *Server) scan(t *testing.T, dest any, query string, args ...any) {
	t.Helper()

	if err := s.DB.Raw(query, args...).Row().Scan(dest); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// AuthorizeParams is Voca's sign-in request: code flow with PKCE S256.
func AuthorizeParams() url.Values {
	sum := sha256.Sum256([]byte(PKCEVerifier))

	return url.Values{
		"client_id":             {VocaClientID},
		"redirect_uri":          {VocaCallback},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {"state-123"},
		"nonce":                 {"nonce-456"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
}

// Authorize sends the Browser to /authorize with params.
func (s *Server) Authorize(t *testing.T, params url.Values) Response {
	t.Helper()

	return s.Get(t, "/authorize?"+params.Encode())
}

// StartSignIn sends Voca's sign-in request with no SSO Session and returns the Auth Request's id
// from the sign-in page's address.
func (s *Server) StartSignIn(t *testing.T) string {
	t.Helper()

	response := s.Authorize(t, AuthorizeParams())

	location := response.Location(t)
	if location.Path != "/login" {
		t.Fatalf("/authorize sent the Person to %s, want /login", location)
	}

	id := location.Query().Get("auth_request_id")
	if id == "" {
		t.Fatalf("/authorize sent the Person to %s, with no auth_request_id", location)
	}

	return id
}

// CodeFrom follows the provider's callback URL to Voca and returns the Authorization Code.
func (s *Server) CodeFrom(t *testing.T, callbackURL string) string {
	t.Helper()

	response := s.Get(t, callbackURL)

	return CodeIn(t, response)
}

// CodeIn reads the Authorization Code from a redirect to Voca, checking the state came back.
func CodeIn(t *testing.T, response Response) string {
	t.Helper()

	location := response.Location(t)
	if !strings.HasPrefix(location.String(), VocaCallback+"?") {
		t.Fatalf("redirect to %s, want Voca's callback", location)
	}
	if location.Query().Get("state") != "state-123" {
		t.Errorf("state = %q, want state-123", location.Query().Get("state"))
	}

	code := location.Query().Get("code")
	if code == "" {
		t.Fatalf("redirect to %s has no code", location)
	}

	return code
}

// IDClaims are the ID token claims the tests read. Raw is the ID token itself.
type IDClaims struct {
	Raw     string `json:"-"`
	SID     string `json:"sid"`
	Subject string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// Exchange trades a code for tokens as Voca's backend does, and returns the ID token's claims.
func (s *Server) Exchange(t *testing.T, code string) IDClaims {
	t.Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {VocaCallback},
		"code_verifier": {PKCEVerifier},
	}

	r, err := http.NewRequest(http.MethodPost, s.URL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetBasicAuth(VocaClientID, VocaSecret)

	response := s.Do(t, s.Browser, r)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("token exchange status = %d, body %s", response.StatusCode, response.Body)
	}

	var tokens struct {
		IDToken string `json:"id_token"`
	}
	response.JSON(t, &tokens)

	parsed, err := jwt.ParseSigned(tokens.IDToken, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatalf("id_token: %v", err)
	}

	claims := IDClaims{Raw: tokens.IDToken}
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatal(err)
	}

	return claims
}

func newSubject(t *testing.T) string {
	t.Helper()

	return "acc_" + strings.ToLower(rand.Text()[:26])
}
