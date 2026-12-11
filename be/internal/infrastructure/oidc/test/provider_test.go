package test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

func TestDiscovery(t *testing.T) {
	f := newFixture(t)

	resp := f.getURL(t, f.server.URL+"/.well-known/openid-configuration")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var doc struct {
		Issuer        string   `json:"issuer"`
		Methods       []string `json:"code_challenge_methods_supported"`
		SigningAlgs   []string `json:"id_token_signing_alg_values_supported"`
		Authorization string   `json:"authorization_endpoint"`
		Token         string   `json:"token_endpoint"`
	}
	if err := json.Unmarshal(resp.Body, &doc); err != nil {
		t.Fatal(err)
	}

	if doc.Issuer != f.server.URL {
		t.Errorf("issuer = %q, want %q", doc.Issuer, f.server.URL)
	}
	if !slices.Equal(doc.Methods, []string{"S256"}) {
		t.Errorf("code_challenge_methods_supported = %v, want [S256]", doc.Methods)
	}
	if !slices.Equal(doc.SigningAlgs, []string{"ES256"}) {
		t.Errorf("id_token_signing_alg_values_supported = %v, want [ES256]", doc.SigningAlgs)
	}
	if doc.Authorization != f.server.URL+"/authorize" || doc.Token != f.server.URL+"/oauth/token" {
		t.Errorf("endpoints = %s, %s", doc.Authorization, doc.Token)
	}
}

func TestAuthorizeSendsToLogin(t *testing.T) {
	f := newFixture(t)

	id := f.startSignIn(t, authorizeParams())

	got, err := f.get.Execute(context.Background(), id)
	if err != nil {
		t.Fatalf("GetAuthRequest error = %v", err)
	}

	var vocaID int64
	mustScan(t, f.db, &vocaID, `SELECT id FROM clients WHERE client_id = 'voca'`)

	if got.ID != id || got.ClientID != vocaID || got.LoginHint != "ada@example.com" || got.Done {
		t.Errorf("GetAuthRequest = %+v", got)
	}

	silent := authorizeParams()
	silent.Set("prompt", "none")
	silentID := f.startSignIn(t, silent)

	gotSilent, err := f.get.Execute(context.Background(), silentID)
	if err != nil {
		t.Fatalf("GetAuthRequest error = %v", err)
	}
	if !slices.Equal(gotSilent.Prompt, []string{"none"}) {
		t.Errorf("Prompt = %v, want [none]", gotSilent.Prompt)
	}
}

func TestAuthorizeRequiresS256(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name   string
		change func(p map[string][]string)
	}{
		{"no challenge", func(p map[string][]string) {
			delete(p, "code_challenge")
			delete(p, "code_challenge_method")
		}},
		{"plain method", func(p map[string][]string) {
			p["code_challenge"] = []string{verifier}
			p["code_challenge_method"] = []string{"plain"}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := authorizeParams()
			tt.change(params)

			loc := location(t, f.authorize(t, params))

			if !strings.HasPrefix(loc.String(), vocaCallback+"?") {
				t.Fatalf("redirected to %s, want an error at the Client's redirect URI", loc)
			}
			if loc.Query().Get("error") != "invalid_request" {
				t.Errorf("error = %q, want invalid_request", loc.Query().Get("error"))
			}
			if loc.Query().Get("code") != "" {
				t.Errorf("a code was issued without S256 PKCE")
			}
		})
	}
}

func TestAuthorizeNeverRedirectsToUnregisteredURI(t *testing.T) {
	f := newFixture(t)

	for _, change := range []struct{ key, value string }{
		{"redirect_uri", "https://evil.example.com/callback"},
		{"client_id", "nobody"},
	} {
		params := authorizeParams()
		params.Set(change.key, change.value)

		resp := f.authorize(t, params)

		if strings.Contains(resp.Header.Get("Location"), "evil.example.com") {
			t.Errorf("%s=%s redirected to %s", change.key, change.value, resp.Header.Get("Location"))
		}
		if strings.HasPrefix(resp.Header.Get("Location"), "/login") {
			t.Errorf("%s=%s was sent to sign in", change.key, change.value)
		}
	}
}

func TestCodeFlow(t *testing.T) {
	f := newFixture(t)

	code := f.code(t)

	var stored []byte
	if err := f.db.Raw(`SELECT code_hash FROM authorization_codes`).Row().Scan(&stored); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(code))
	if string(stored) != string(sum[:]) {
		t.Errorf("authorization_codes.code_hash is not the SHA-256 of the code")
	}

	tokens := f.exchange(t, code, verifier, vocaSecret)
	if tokens.status != http.StatusOK {
		t.Fatalf("token status = %d, body %v", tokens.status, tokens.body)
	}

	if tokens.body["token_type"] != "Bearer" {
		t.Errorf("token_type = %v, want Bearer", tokens.body["token_type"])
	}
	if _, ok := tokens.body["refresh_token"]; ok {
		t.Errorf("a refresh token was issued (none yet)")
	}
	if expires, _ := tokens.body["expires_in"].(float64); expires <= 0 || expires > 600 {
		t.Errorf("expires_in = %v, want at most 600", tokens.body["expires_in"])
	}

	idToken, _ := tokens.body["id_token"].(string)
	header, claims := verifyJWT(t, idToken, &f.key.PublicKey)

	if header["kid"] == nil || header["kid"] == "" {
		t.Errorf("id_token has no kid")
	}

	want := map[string]any{
		"iss":     f.server.URL,
		"sub":     adaSubject,
		"nonce":   "nonce-456",
		"email":   "ada@example.com",
		"name":    "Ada Lovelace",
		"picture": "https://lh3.googleusercontent.com/ada",
	}
	for k, v := range want {
		if claims[k] != v {
			t.Errorf("id_token %s = %v, want %v", k, claims[k], v)
		}
	}

	if !audienceHas(claims["aud"], "voca") {
		t.Errorf("id_token aud = %v, want voca", claims["aud"])
	}

	iat, _ := claims["iat"].(float64)
	exp, _ := claims["exp"].(float64)
	if lifetime := time.Duration(exp-iat) * time.Second; lifetime <= 0 || lifetime > 10*time.Minute {
		t.Errorf("id_token lives %v, want at most 10 minutes", lifetime)
	}

	f.checkUserinfo(t, tokens.body["access_token"].(string))
	f.checkKeys(t, header["kid"])
}

func audienceHas(aud any, clientID string) bool {
	switch a := aud.(type) {
	case string:
		return a == clientID
	case []any:
		return slices.Contains(a, any(clientID))
	}

	return false
}

func (f fixture) checkUserinfo(t *testing.T, accessToken string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, f.server.URL+"/userinfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := f.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("userinfo status = %d", resp.StatusCode)
	}

	info := map[string]any{}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatal(err)
	}

	if info["sub"] != adaSubject || info["email"] != "ada@example.com" || info["name"] != "Ada Lovelace" {
		t.Errorf("userinfo = %v", info)
	}
}

func (f fixture) checkKeys(t *testing.T, kid any) {
	t.Helper()

	resp := f.getURL(t, f.server.URL+"/keys")

	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			Crv string `json:"crv"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(resp.Body, &set); err != nil {
		t.Fatal(err)
	}

	for _, k := range set.Keys {
		if k.Kid == kid && k.Crv == "P-256" {
			return
		}
	}

	t.Errorf("/keys = %+v, want the id_token's kid %v on P-256", set.Keys, kid)
}

func tokenError(t *testing.T, r tokenResponse) string {
	t.Helper()

	if r.status == http.StatusOK {
		t.Fatalf("token request succeeded, want an error")
	}

	s, _ := r.body["error"].(string)

	return s
}

func TestCodeIsSingleUse(t *testing.T) {
	f := newFixture(t)
	code := f.code(t)

	if first := f.exchange(t, code, verifier, vocaSecret); first.status != http.StatusOK {
		t.Fatalf("first exchange status = %d, body %v", first.status, first.body)
	}

	if got := tokenError(t, f.exchange(t, code, verifier, vocaSecret)); got != "invalid_grant" {
		t.Errorf("second exchange error = %q, want invalid_grant", got)
	}
}

func TestCodeExpiresAfter60Seconds(t *testing.T) {
	f := newFixture(t)
	code := f.code(t)

	f.clock.now = f.clock.now.Add(61 * time.Second)

	if got := tokenError(t, f.exchange(t, code, verifier, vocaSecret)); got != "invalid_grant" {
		t.Errorf("exchange after 61 s error = %q, want invalid_grant", got)
	}
}

func TestExchangeNeedsVerifierAndSecret(t *testing.T) {
	f := newFixture(t)

	code := f.code(t)
	if got := tokenError(t, f.exchange(t, code, strings.Repeat("x", 43), vocaSecret)); got != "invalid_grant" {
		t.Errorf("wrong verifier error = %q, want invalid_grant", got)
	}

	code = f.code(t)
	if got := tokenError(t, f.exchange(t, code, verifier, "wrong")); got != "invalid_client" {
		t.Errorf("wrong secret error = %q, want invalid_client", got)
	}
}

func TestOfflineAccessGetsNoRefreshToken(t *testing.T) {
	f := newFixture(t)

	params := authorizeParams()
	params.Set("scope", "openid email profile offline_access")
	id := f.startSignIn(t, params)

	err := f.complete.Execute(context.Background(), appgrant.CompleteAuthRequestInput{
		AuthRequestID: id,
		AccountID:     f.adaID,
		SessionID:     f.sessionID,
	})
	if err != nil {
		t.Fatalf("CompleteAuthRequest error = %v", err)
	}

	loc := location(t, f.getURL(t, f.provider.CallbackURL(id)))
	tokens := f.exchange(t, loc.Query().Get("code"), verifier, vocaSecret)

	if _, ok := tokens.body["refresh_token"]; ok {
		t.Errorf("offline_access got a refresh token (none yet)")
	}
}

func TestCallbackBeforeSignInIssuesNoCode(t *testing.T) {
	f := newFixture(t)

	id := f.startSignIn(t, authorizeParams())

	resp := f.getURL(t, f.provider.CallbackURL(id))

	if strings.Contains(resp.Header.Get("Location"), "code=") {
		t.Fatalf("a code was issued before the Person signed in")
	}
}

func TestAuthRequestExpires(t *testing.T) {
	f := newFixture(t)

	id := f.startSignIn(t, authorizeParams())

	f.clock.now = f.clock.now.Add(30*time.Minute + time.Second)

	_, err := f.get.Execute(context.Background(), id)
	if !errors.Is(err, grant.ErrAuthRequestNotFound) {
		t.Errorf("GetAuthRequest after 30 minutes error = %v, want ErrAuthRequestNotFound", err)
	}

	err = f.complete.Execute(context.Background(), appgrant.CompleteAuthRequestInput{
		AuthRequestID: id,
		AccountID:     f.adaID,
		SessionID:     f.sessionID,
	})
	if !errors.Is(err, grant.ErrAuthRequestNotFound) {
		t.Errorf("CompleteAuthRequest after 30 minutes error = %v, want ErrAuthRequestNotFound", err)
	}

	_, err = f.get.Execute(context.Background(), "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, grant.ErrAuthRequestNotFound) {
		t.Errorf("GetAuthRequest of an unknown id error = %v, want ErrAuthRequestNotFound", err)
	}
}
