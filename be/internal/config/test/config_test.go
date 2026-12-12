package test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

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
	t.Setenv("SSO_ORIGIN_SECRET", strings.Repeat("s", 32))
	t.Setenv("SSO_RESEND_API_KEY", "re_test_key")
	t.Setenv("SSO_MAIL_FROM", "no-reply@example.com")

	cert, certKey := selfSigned(t)
	t.Setenv("SSO_TLS_CERT", cert)
	t.Setenv("SSO_TLS_KEY", certKey)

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
	if got.OriginSecret != strings.Repeat("s", 32) {
		t.Errorf("OriginSecret = %q", got.OriginSecret)
	}
	if got.ResendAPIKey != "re_test_key" {
		t.Errorf("ResendAPIKey = %q", got.ResendAPIKey)
	}
	if got.MailFrom != "no-reply@example.com" {
		t.Errorf("MailFrom = %q", got.MailFrom)
	}
	if got.TLS == nil || len(got.TLS.Certificates) != 1 {
		t.Fatalf("TLS = %v, want the certificate from SSO_TLS_CERT and SSO_TLS_KEY", got.TLS)
	}
	if got.TLS.MinVersion < tls.VersionTLS12 {
		t.Errorf("TLS MinVersion = %#x, want at least TLS 1.2", got.TLS.MinVersion)
	}
}

func TestLoadMissing(t *testing.T) {
	names := []string{
		"SSO_DATABASE_URL",
		"SSO_ISSUER",
		"SSO_SIGNING_KEY",
		"SSO_GOOGLE_CLIENT_ID",
		"SSO_GOOGLE_CLIENT_SECRET",
		"SSO_ORIGIN_SECRET",
		"SSO_TLS_CERT",
		"SSO_TLS_KEY",
		"SSO_RESEND_API_KEY",
		"SSO_MAIL_FROM",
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
		{"origin secret under 32 bytes", "SSO_ORIGIN_SECRET", strings.Repeat("s", 31)},
		{"TLS certificate not PEM", "SSO_TLS_CERT", "not a certificate"},
		{"TLS key not PEM", "SSO_TLS_KEY", "not a key"},
		{"TLS key of another certificate", "SSO_TLS_KEY", otherKey(t)},
		{"mail from not an address", "SSO_MAIL_FROM", "no-reply"},
		{"mail from with a name", "SSO_MAIL_FROM", "Accounts <no-reply@example.com>"},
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

func TestLoadServesPlainHTTPForALocalIssuer(t *testing.T) {
	setValid(t)
	t.Setenv("SSO_ISSUER", "http://localhost:8000")
	t.Setenv("SSO_TLS_CERT", "")
	t.Setenv("SSO_TLS_KEY", "")

	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got.TLS != nil {
		t.Errorf("TLS = %v, want nil for an http:// issuer", got.TLS)
	}
}

// selfSigned returns a PEM certificate and its PKCS#8 PEM key, like a Cloudflare Origin CA pair.
func selfSigned(t *testing.T) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "origin.example.com"},
		DNSNames:     []string{"origin.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))

	return cert, pkcs8PEM(t, key)
}

func otherKey(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return pkcs8PEM(t, key)
}
