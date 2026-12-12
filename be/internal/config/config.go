// Package config reads the service's settings from the environment.
package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/viper"
)

// ErrMissing means a required setting is not set; the error names it.
var ErrMissing = errors.New("missing setting")

// ErrInvalid means a setting is set but unusable; the error names it.
var ErrInvalid = errors.New("invalid setting")

const (
	envDatabaseURL        = "SSO_DATABASE_URL"
	envIssuer             = "SSO_ISSUER"
	envSigningKey         = "SSO_SIGNING_KEY"
	envGoogleClientID     = "SSO_GOOGLE_CLIENT_ID"
	envGoogleClientSecret = "SSO_GOOGLE_CLIENT_SECRET"
	envOriginSecret       = "SSO_ORIGIN_SECRET"
	envTLSCert            = "SSO_TLS_CERT"
	envTLSKey             = "SSO_TLS_KEY"

	minOriginSecretBytes = 32
)

// Config holds every setting the service needs.
type Config struct {
	DatabaseURL        string
	Issuer             string
	SigningKey         *ecdsa.PrivateKey
	GoogleClientID     string
	GoogleClientSecret string
	OriginSecret       string      // the proxy proves itself with it; only requests carrying it reach the handlers
	TLS                *tls.Config // the origin's certificate; nil only for a local http:// issuer
}

// Load reads every setting from the SSO_* environment variables.
func Load() (Config, error) {
	v := newViper()

	databaseURL, err := required(v, envDatabaseURL)
	if err != nil {
		return Config{}, err
	}

	issuer, err := required(v, envIssuer)
	if err != nil {
		return Config{}, err
	}
	if err := checkIssuer(issuer); err != nil {
		return Config{}, err
	}

	signingKeyPEM, err := required(v, envSigningKey)
	if err != nil {
		return Config{}, err
	}
	signingKey, err := parseSigningKey(signingKeyPEM)
	if err != nil {
		return Config{}, err
	}

	googleClientID, err := required(v, envGoogleClientID)
	if err != nil {
		return Config{}, err
	}

	googleClientSecret, err := required(v, envGoogleClientSecret)
	if err != nil {
		return Config{}, err
	}

	originSecret, err := required(v, envOriginSecret)
	if err != nil {
		return Config{}, err
	}
	if len(originSecret) < minOriginSecretBytes {
		return Config{}, fmt.Errorf("%w: %s must be at least %d bytes", ErrInvalid, envOriginSecret, minOriginSecretBytes)
	}

	tlsConfig, err := loadTLS(v, issuer)
	if err != nil {
		return Config{}, err
	}

	return Config{
		DatabaseURL:        databaseURL,
		Issuer:             issuer,
		SigningKey:         signingKey,
		GoogleClientID:     googleClientID,
		GoogleClientSecret: googleClientSecret,
		OriginSecret:       originSecret,
		TLS:                tlsConfig,
	}, nil
}

// loadTLS reads the origin's certificate and key. An https:// issuer is a deployment behind the
// proxy, so the hop from the proxy must be encrypted and both are required; an http:// issuer is a
// local run and serves plain HTTP.
func loadTLS(v *viper.Viper, issuer string) (*tls.Config, error) {
	if !strings.HasPrefix(issuer, "https://") {
		return nil, nil
	}

	certPEM, err := required(v, envTLSCert)
	if err != nil {
		return nil, err
	}

	keyPEM, err := required(v, envTLSKey)
	if err != nil {
		return nil, err
	}

	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return nil, fmt.Errorf("%w: %s and %s must be a PEM certificate and its matching key", ErrInvalid, envTLSCert, envTLSKey)
	}

	return &tls.Config{
		Certificates: []tls.Certificate{pair},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// LoadDatabaseURL reads only SSO_DATABASE_URL, for commands that need nothing else.
func LoadDatabaseURL() (string, error) {
	return required(newViper(), envDatabaseURL)
}

func newViper() *viper.Viper {
	v := viper.New()
	v.AutomaticEnv()

	return v
}

// required returns the value of the environment variable name; an empty value counts as missing.
func required(v *viper.Viper, name string) (string, error) {
	value := v.GetString(name)
	if value == "" {
		return "", fmt.Errorf("%w: %s is not set", ErrMissing, name)
	}

	return value, nil
}

// checkIssuer accepts only an absolute http(s) URL with no path, so that it can be used as a token issuer as is.
func checkIssuer(issuer string) error {
	u, err := url.Parse(issuer)
	if err != nil {
		return fmt.Errorf("%w: %s is not a URL", ErrInvalid, envIssuer)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: %s must start with http:// or https://", ErrInvalid, envIssuer)
	}
	if u.Host == "" {
		return fmt.Errorf("%w: %s must name a host", ErrInvalid, envIssuer)
	}
	if u.Path != "" {
		return fmt.Errorf("%w: %s must have no path", ErrInvalid, envIssuer)
	}

	return nil
}

// parseSigningKey accepts only a PKCS#8 PEM encoded ECDSA P-256 private key.
func parseSigningKey(raw string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("%w: %s must be a PKCS#8 PEM private key", ErrInvalid, envSigningKey)
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be a PKCS#8 PEM private key", ErrInvalid, envSigningKey)
	}

	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be an ECDSA key", ErrInvalid, envSigningKey)
	}
	if key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: %s must be an ECDSA P-256 key", ErrInvalid, envSigningKey)
	}

	return key, nil
}
