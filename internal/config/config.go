// Package config reads the service's settings from the environment.
package config

import (
	"crypto/ecdsa"
	"errors"
)

// ErrMissing means a required setting is not set; the error names it.
var ErrMissing = errors.New("missing setting")

// ErrInvalid means a setting is set but unusable; the error names it.
var ErrInvalid = errors.New("invalid setting")

// Config holds every setting the service needs.
type Config struct {
	DatabaseURL        string
	Issuer             string
	SigningKey         *ecdsa.PrivateKey
	GoogleClientID     string
	GoogleClientSecret string
	CSRFKey            []byte
}

// Load reads every setting from the SSO_* environment variables.
func Load() (Config, error) {
	return Config{}, errors.New("not implemented: FR1-T0")
}

// LoadDatabaseURL reads only SSO_DATABASE_URL, for commands that need nothing else.
func LoadDatabaseURL() (string, error) {
	return "", errors.New("not implemented: FR1-T0")
}
