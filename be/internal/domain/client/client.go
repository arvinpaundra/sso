// Package client holds the registered Clients and their Connections.
package client

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"slices"
	"time"
)

var (
	ErrClientNotFound        = errors.New("client not found")
	ErrRedirectNotRegistered = errors.New("redirect uri not registered for the client")
	ErrBadClientSecret       = errors.New("client secret does not match")
)

// Client is a registered app. SecretHash is the hex SHA-256 of its secret. BackchannelLogoutURI is ""
// when the Client takes no back-channel logout notices. InitiateLoginURI is where the Client starts
// its own sign-in; it is empty when the Client has none. CanDeleteAccounts is set by the Operator for
// a Client allowed to delete the Accounts it is linked to.
type Client struct {
	ID                     int64
	ClientID               string
	Name                   string
	LogoURL                string
	SecretHash             string
	RedirectURIs           []string
	PostLogoutRedirectURIs []string
	BackchannelLogoutURI   string
	InitiateLoginURI       string
	CanDeleteAccounts      bool
}

// HasRedirectURI reports whether uri is one of the registered redirect URIs.
// The comparison is exact: a different scheme, case, path, slash or query is a different URI.
func (c *Client) HasRedirectURI(uri string) bool {
	return slices.Contains(c.RedirectURIs, uri)
}

// SecretMatches reports whether secret is the Client's secret.
// It hashes the secret and compares the hashes in constant time, so the stored hash never authenticates by itself.
func (c *Client) SecretMatches(secret string) bool {
	sum := sha256.Sum256([]byte(secret))
	given := hex.EncodeToString(sum[:])

	return subtle.ConstantTimeCompare([]byte(given), []byte(c.SecretHash)) == 1
}

// ClientReader finds live Clients; each method returns ErrClientNotFound when there is none.
type ClientReader interface {
	FindByClientID(ctx context.Context, clientID string) (*Client, error)
	FindByID(ctx context.Context, id int64) (*Client, error)
}

// ConnectionWriter records that an Account used a Client.
type ConnectionWriter interface {
	Record(ctx context.Context, accountID, clientID int64, at time.Time) error
}
