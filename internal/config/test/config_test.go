package test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/config"
)

func pkcs8PEM(t *testing.T, key any) string {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func setValid(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("SSO_DATABASE_URL", "postgres://sso:sso@localhost:5432/sso")
	t.Setenv("SSO_ISSUER", "https://auth.example.com")
	t.Setenv("SSO_SIGNING_KEY", pkcs8PEM(t, key))
	t.Setenv("SSO_GOOGLE_CLIENT_ID", "google-client")
	t.Setenv("SSO_GOOGLE_CLIENT_SECRET", "google-secret")
	t.Setenv("SSO_CSRF_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))

	return key
}

func TestLoad(t *testing.T) {
	key := setValid(t)

	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got.DatabaseURL != "postgres://sso:sso@localhost:5432/sso" {
		t.Errorf("DatabaseURL = %q", got.DatabaseURL)
	}
	if got.Issuer != "https://auth.example.com" {
		t.Errorf("Issuer = %q", got.Issuer)
	}
	if got.SigningKey == nil || !got.SigningKey.Equal(key) {
		t.Errorf("SigningKey is not the key from SSO_SIGNING_KEY")
	}
	if got.GoogleClientID != "google-client" || got.GoogleClientSecret != "google-secret" {
		t.Errorf("Google = %q, %q", got.GoogleClientID, got.GoogleClientSecret)
	}
	if len(got.CSRFKey) != 32 {
		t.Errorf("len(CSRFKey) = %d, want 32", len(got.CSRFKey))
	}
}

func TestLoadMissing(t *testing.T) {
	names := []string{
		"SSO_DATABASE_URL",
		"SSO_ISSUER",
		"SSO_SIGNING_KEY",
		"SSO_GOOGLE_CLIENT_ID",
		"SSO_GOOGLE_CLIENT_SECRET",
		"SSO_CSRF_KEY",
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			setValid(t)
			t.Setenv(name, "")

			_, err := config.Load()

			if !errors.Is(err, config.ErrMissing) {
				t.Fatalf("Load() error = %v, want ErrMissing", err)
			}
			if !strings.Contains(err.Error(), name) {
				t.Errorf("error %q does not name %s", err, name)
			}
		})
	}
}

func TestLoadInvalid(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	p384Key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		env   string
		value string
	}{
		{"issuer without scheme", "SSO_ISSUER", "auth.example.com"},
		{"issuer with a path", "SSO_ISSUER", "https://auth.example.com/sso/"},
		{"signing key not PEM", "SSO_SIGNING_KEY", "not a key"},
		{"signing key RSA", "SSO_SIGNING_KEY", pkcs8PEM(t, rsaKey)},
		{"signing key not P-256", "SSO_SIGNING_KEY", pkcs8PEM(t, p384Key)},
		{"CSRF key not base64", "SSO_CSRF_KEY", "%%%"},
		{"CSRF key under 32 bytes", "SSO_CSRF_KEY", base64.StdEncoding.EncodeToString(make([]byte, 31))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValid(t)
			t.Setenv(tt.env, tt.value)

			_, err := config.Load()

			if !errors.Is(err, config.ErrInvalid) {
				t.Fatalf("Load() error = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.env) {
				t.Errorf("error %q does not name %s", err, tt.env)
			}
		})
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	t.Setenv("SSO_DATABASE_URL", "postgres://sso:sso@localhost:5432/sso")
	t.Setenv("SSO_ISSUER", "")

	got, err := config.LoadDatabaseURL()

	if err != nil {
		t.Fatalf("LoadDatabaseURL() error = %v", err)
	}
	if got != "postgres://sso:sso@localhost:5432/sso" {
		t.Errorf("LoadDatabaseURL() = %q", got)
	}

	t.Setenv("SSO_DATABASE_URL", "")

	_, err = config.LoadDatabaseURL()

	if !errors.Is(err, config.ErrMissing) {
		t.Errorf("LoadDatabaseURL() error = %v, want ErrMissing", err)
	}
}
