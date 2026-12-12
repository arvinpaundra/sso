package test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/middleware"
)

const secret = "origin-secret-0123456789abcdefghijkl"

// reached records whether the request got past the middleware, and what it looked like there.
type reached struct {
	called     bool
	remoteAddr string
}

func (r *reached) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.called = true
		r.remoteAddr = req.RemoteAddr
		w.WriteHeader(http.StatusOK)
	})
}

func TestOriginSecret(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		secret     string
		wantStatus int
	}{
		{"with the secret", "/api/me", secret, http.StatusOK},
		{"without the secret", "/api/me", "", http.StatusForbidden},
		{"with a wrong secret", "/api/me", "origin-secret-0123456789abcdefghijkX", http.StatusForbidden},
		{"with a prefix of the secret", "/authorize", secret[:10], http.StatusForbidden},
		{"an OpenID endpoint without the secret", "/oauth/token", "", http.StatusForbidden},
		{"the readiness probe without the secret", "/healthz", "", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var next reached
			handler := middleware.OriginSecret(secret)(next.handler())

			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.secret != "" {
				request.Header.Set(middleware.OriginSecretHeader, tt.secret)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if next.called != (tt.wantStatus == http.StatusOK) {
				t.Fatalf("handler called = %v, want %v", next.called, tt.wantStatus == http.StatusOK)
			}
		})
	}
}

func TestOriginSecretTrustsRealIPOnlyWithTheSecret(t *testing.T) {
	var next reached
	handler := middleware.OriginSecret(secret)(next.handler())

	request := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	request.RemoteAddr = "10.0.0.7:41000"
	request.Header.Set(middleware.OriginSecretHeader, secret)
	request.Header.Set("X-Real-IP", "203.0.113.9")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if next.remoteAddr != "203.0.113.9" {
		t.Fatalf("RemoteAddr = %q, want the proxy's X-Real-IP 203.0.113.9", next.remoteAddr)
	}

	// The readiness probe passes without the secret, so its X-Real-IP is anyone's claim.
	next = reached{}
	probe := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	probe.RemoteAddr = "10.0.0.7:41000"
	probe.Header.Set("X-Real-IP", "203.0.113.9")

	handler.ServeHTTP(httptest.NewRecorder(), probe)

	if next.remoteAddr != "10.0.0.7:41000" {
		t.Fatalf("RemoteAddr = %q without the secret, want it untouched", next.remoteAddr)
	}
}

func TestNoStore(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/api/me", "no-store"},
		{"/api/sign-in", "no-store"},
		{"/authorize", "no-store"},
		{"/authorize/callback", "no-store"},
		{"/oauth/token", "no-store"},
		{"/userinfo", "no-store"},
		{"/callback/google", "no-store"},
		{"/keys", ""},
		{"/.well-known/openid-configuration", ""},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			var next reached
			handler := middleware.NoStore(next.handler())

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if got := response.Header().Get("Cache-Control"); got != tt.want {
				t.Fatalf("Cache-Control = %q, want %q", got, tt.want)
			}
			if !next.called {
				t.Fatal("handler not called")
			}
		})
	}
}

func TestSameOrigin(t *testing.T) {
	const issuer = "https://sso.example.com"

	tests := []struct {
		name        string
		contentType string
		origin      string
		wantStatus  int
	}{
		{"JSON from the issuer", "application/json", issuer, http.StatusOK},
		{"JSON with a charset", "application/json; charset=utf-8", issuer, http.StatusOK},
		{"a form from the issuer", "application/x-www-form-urlencoded", issuer, http.StatusForbidden},
		{"plain text from the issuer", "text/plain", issuer, http.StatusForbidden},
		{"no Content-Type", "", issuer, http.StatusForbidden},
		{"JSON from another site", "application/json", "https://evil.example.com", http.StatusForbidden},
		{"JSON from a sibling subdomain", "application/json", "https://voca.example.com", http.StatusForbidden},
		{"JSON from the issuer over http", "application/json", "http://sso.example.com", http.StatusForbidden},
		{"JSON with no Origin", "application/json", "", http.StatusForbidden},
		{"JSON with Origin null", "application/json", "null", http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var next reached
			handler := middleware.SameOrigin(issuer)(next.handler())

			request := httptest.NewRequest(http.MethodPost, "/api/sign-in", nil)
			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}
			if tt.origin != "" {
				request.Header.Set("Origin", tt.origin)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if next.called != (tt.wantStatus == http.StatusOK) {
				t.Fatalf("handler called = %v, want %v", next.called, tt.wantStatus == http.StatusOK)
			}
		})
	}
}
