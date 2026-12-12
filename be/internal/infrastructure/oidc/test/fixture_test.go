package test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	"gorm.io/gorm"
)

const (
	vocaSecret   = "voca-secret-0123456789abcdefghijklmnop"
	vocaCallback = "https://voca.example.com/auth/callback"
	adaSubject   = "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type clock struct {
	now time.Time
}

func (c *clock) Now() time.Time {
	return c.now
}

type fakeClients struct {
	vocaID int64
}

func (f fakeClients) FindClient(_ context.Context, clientID string) (grant.ClientInfo, error) {
	if clientID != "voca" {
		return grant.ClientInfo{}, grant.ErrClientNotFound
	}

	return grant.ClientInfo{
		ID:           f.vocaID,
		ClientID:     "voca",
		RedirectURIs: []string{vocaCallback},
	}, nil
}

func (f fakeClients) AuthenticateClient(_ context.Context, clientID, secret string) error {
	if clientID != "voca" {
		return grant.ErrClientNotFound
	}
	if secret != vocaSecret {
		return grant.ErrBadClientSecret
	}

	return nil
}

type fakeAccounts struct {
	adaID int64
}

func (f fakeAccounts) Profile(_ context.Context, accountID int64) (grant.AccountProfile, error) {
	if accountID != f.adaID {
		return grant.AccountProfile{}, grant.ErrAccountNotFound
	}

	return grant.AccountProfile{
		Subject:    adaSubject,
		Name:       "Ada Lovelace",
		Email:      "ada@example.com",
		PictureURL: "https://lh3.googleusercontent.com/ada",
	}, nil
}

// fakeSignIns records the Client sign-ins the provider reports.
type fakeSignIns struct {
	recorded []signIn
}

type signIn struct {
	sessionID, accountID, clientID int64
}

func (f *fakeSignIns) RecordClientSignIn(_ context.Context, sessionID, accountID, clientID int64) error {
	f.recorded = append(f.recorded, signIn{sessionID, accountID, clientID})

	return nil
}

// fakeSessions gives every SSO Session the same sid.
type fakeSessions struct{}

func (fakeSessions) SID(_ context.Context, _ int64) (string, error) {
	return "00000000-0000-4000-8000-000000000000", nil
}

type fixture struct {
	db        *gorm.DB
	clock     *clock
	key       *ecdsa.PrivateKey
	server    *httptest.Server
	provider  *oidc.Provider
	http      *http.Client
	adaID     int64
	sessionID int64
	get       *appgrant.GetAuthRequest
	complete  *appgrant.CompleteAuthRequest
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := databasetest.New(t)

	// The provider stamps tokens with the real time, so the fake clock starts there.
	c := &clock{now: time.Now().UTC().Truncate(time.Second)}

	var vocaID, adaID, sessionID int64
	mustScan(t, db, &vocaID,
		`INSERT INTO clients (client_id, name, secret_hash, redirect_uris) VALUES ('voca', 'Voca', 'unused', ?) RETURNING id`,
		"{"+vocaCallback+"}",
	)
	mustScan(t, db, &adaID,
		`INSERT INTO accounts (subject, name, email, email_confirmed_at) VALUES (?, 'Ada Lovelace', 'ada@example.com', now()) RETURNING id`,
		adaSubject,
	)
	mustScan(t, db, &sessionID,
		`INSERT INTO sessions (id_hash, account_id, created_at, last_used_at) VALUES ('\x01', ?, ?, ?) RETURNING id`,
		adaID, c.now, c.now,
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.Handler(http.NotFoundHandler())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	repo := infragrant.NewRepository(db)
	provider, err := oidc.NewProvider(
		oidc.ProviderConfig{
			Issuer:        server.URL,
			SigningKey:    key,
			LoginPath:     "/login",
			AllowInsecure: true,
			Clock:         c,
		},
		repo,
		fakeClients{vocaID: vocaID},
		fakeAccounts{adaID: adaID},
		&fakeSignIns{},
		fakeSessions{},
	)
	if err != nil {
		t.Fatalf("NewProvider error = %v", err)
	}
	handler = provider

	return fixture{
		db:        db,
		clock:     c,
		key:       key,
		server:    server,
		provider:  provider,
		http:      &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		adaID:     adaID,
		sessionID: sessionID,
		get:       appgrant.NewGetAuthRequest(repo, c),
		complete:  appgrant.NewCompleteAuthRequest(repo, repo, c),
	}
}

func mustScan(t *testing.T, db *gorm.DB, dest any, sql string, args ...any) {
	t.Helper()

	if err := db.Raw(sql, args...).Scan(dest).Error; err != nil {
		t.Fatal(err)
	}
}

const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-0123456789"

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func authorizeParams() url.Values {
	return url.Values{
		"client_id":             {"voca"},
		"redirect_uri":          {vocaCallback},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {"state-123"},
		"nonce":                 {"nonce-456"},
		"code_challenge":        {challenge(verifier)},
		"code_challenge_method": {"S256"},
		"login_hint":            {"ada@example.com"},
	}
}

// response is a read and closed HTTP response.
type response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func (f fixture) getURL(t *testing.T, raw string) response {
	t.Helper()

	resp, err := f.http.Get(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       body,
	}
}

func (f fixture) authorize(t *testing.T, params url.Values) response {
	t.Helper()

	return f.getURL(t, f.server.URL+"/authorize?"+params.Encode())
}

func location(t *testing.T, resp response) *url.URL {
	t.Helper()

	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("status = %d, want a redirect", resp.StatusCode)
	}

	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}

	return u
}

// startSignIn runs /authorize and returns the Auth Request id the login page receives.
func (f fixture) startSignIn(t *testing.T, params url.Values) string {
	t.Helper()

	loc := location(t, f.authorize(t, params))
	if loc.Path != "/login" {
		t.Fatalf("/authorize redirected to %s, want /login", loc)
	}

	id := loc.Query().Get("auth_request_id")
	if id == "" {
		t.Fatalf("login redirect %s has no auth_request_id", loc)
	}

	if got := loc.Query().Get("client_id"); got != params.Get("client_id") {
		t.Fatalf("login redirect %s has client_id %q, want %q", loc, got, params.Get("client_id"))
	}

	return id
}

// code runs the whole browser flow and returns the code the Client receives.
func (f fixture) code(t *testing.T) string {
	t.Helper()

	id := f.startSignIn(t, authorizeParams())

	err := f.complete.Execute(context.Background(), appgrant.CompleteAuthRequestInput{
		AuthRequestID: id,
		AccountID:     f.adaID,
		SessionID:     f.sessionID,
	})
	if err != nil {
		t.Fatalf("CompleteAuthRequest error = %v", err)
	}

	loc := location(t, f.getURL(t, f.provider.CallbackURL(id)))
	if !strings.HasPrefix(loc.String(), vocaCallback+"?") {
		t.Fatalf("callback redirected to %s, want %s", loc, vocaCallback)
	}
	if loc.Query().Get("state") != "state-123" {
		t.Errorf("state = %q, want state-123", loc.Query().Get("state"))
	}

	code := loc.Query().Get("code")
	if code == "" {
		t.Fatalf("callback redirect %s has no code (error %q)", loc, loc.Query().Get("error"))
	}

	return code
}

type tokenResponse struct {
	status int
	body   map[string]any
}

func (f fixture) exchange(t *testing.T, code, codeVerifier, secret string) tokenResponse {
	t.Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {vocaCallback},
		"code_verifier": {codeVerifier},
	}

	req, err := http.NewRequest(http.MethodPost, f.server.URL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("voca", secret)

	resp, err := f.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	body := map[string]any{}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("token response is not JSON: %v", err)
	}

	return tokenResponse{status: resp.StatusCode, body: body}
}

// verifyJWT checks an ES256 compact JWS against key and returns its header and claims.
func verifyJWT(t *testing.T, token string, key *ecdsa.PublicKey) (map[string]any, map[string]any) {
	t.Helper()

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts, want 3", len(parts))
	}

	decode := func(s string) []byte {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("token part is not base64url: %v", err)
		}

		return b
	}

	header := map[string]any{}
	claims := map[string]any{}
	if err := json.Unmarshal(decode(parts[0]), &header); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(decode(parts[1]), &claims); err != nil {
		t.Fatal(err)
	}

	if header["alg"] != "ES256" {
		t.Fatalf("alg = %v, want ES256", header["alg"])
	}

	sig := decode(parts[2])
	if len(sig) != 64 {
		t.Fatalf("ES256 signature is %d bytes, want 64", len(sig))
	}

	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(key, digest[:], r, s) {
		t.Fatalf("signature does not verify with the configured key")
	}

	return header, claims
}
