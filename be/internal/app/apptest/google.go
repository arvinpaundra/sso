package apptest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	infragoogle "github.com/arvinpaundra/sso/internal/infrastructure/google"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// GoogleIssuer is the iss the fake Google stamps on its ID tokens.
const GoogleIssuer = "https://accounts.google.example"

// GoogleUser is a Google login.
type GoogleUser struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Picture       string
}

// Claims are the ID token claims Google would send for the user.
func (u GoogleUser) Claims() map[string]any {
	now := time.Now()

	return map[string]any{
		"iss":            GoogleIssuer,
		"aud":            GoogleID,
		"sub":            u.Subject,
		"email":          u.Email,
		"email_verified": u.EmailVerified,
		"name":           u.Name,
		"picture":        u.Picture,
		"iat":            now.Unix(),
		"exp":            now.Add(time.Hour).Unix(),
	}
}

// Google is a fake Google: its token endpoint trades the codes the test issued for ID tokens.
type Google struct {
	server *httptest.Server
	signer jose.Signer

	mu       sync.Mutex
	codes    map[string]map[string]any
	Requests []TokenRequest // every token request received
}

// TokenRequest is what our server sent to the token endpoint.
type TokenRequest struct {
	Code         string
	RedirectURI  string
	ClientID     string
	ClientSecret string
}

func newGoogle(t *testing.T) *Google {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}

	g := &Google{
		signer: signer,
		codes:  map[string]map[string]any{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", g.token)
	g.server = httptest.NewTLSServer(mux)
	t.Cleanup(g.server.Close)

	return g
}

// Endpoints points our server at the fake.
func (g *Google) Endpoints() infragoogle.Endpoints {
	return infragoogle.Endpoints{
		AuthURL:  g.server.URL + "/auth",
		TokenURL: g.server.URL + "/token",
		Issuer:   GoogleIssuer,
	}
}

// AuthURL is the fake's sign-in page, where our server sends the browser.
func (g *Google) AuthURL() string {
	return g.server.URL + "/auth"
}

// Code issues a code that the token endpoint trades for an ID token with claims.
func (g *Google) Code(claims map[string]any) string {
	g.mu.Lock()
	defer g.mu.Unlock()

	code := rand.Text()
	g.codes[code] = claims

	return code
}

// token answers a code issued by Code, once, when our client authenticates with its secret.
func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}

	request := TokenRequest{
		Code:         r.PostForm.Get("code"),
		RedirectURI:  r.PostForm.Get("redirect_uri"),
		ClientID:     r.PostForm.Get("client_id"),
		ClientSecret: r.PostForm.Get("client_secret"),
	}
	if id, secret, ok := r.BasicAuth(); ok {
		request.ClientID = id
		request.ClientSecret = secret
	}

	g.mu.Lock()
	g.Requests = append(g.Requests, request)
	claims, found := g.codes[request.Code]
	delete(g.codes, request.Code)
	g.mu.Unlock()

	if !found || request.ClientID != GoogleID || request.ClientSecret != GoogleSecret {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))

		return
	}

	idToken, err := jwt.Signed(g.signer).Claims(claims).Serialize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "google-access-token",
		"token_type":   "Bearer",
		"expires_in":   3599,
		"id_token":     idToken,
	})
}
