// Package client holds the registered Clients and their Connections.
package client

import (
	"context"
	"errors"
	"time"
)

var (
	ErrClientNotFound        = errors.New("client not found")
	ErrRedirectNotRegistered = errors.New("redirect uri not registered for the client")
	ErrBadClientSecret       = errors.New("client secret does not match")
)

// Client is a registered app. SecretHash is the hex SHA-256 of its secret (ADR 17).
type Client struct {
	ID           int64
	ClientID     string
	Name         string
	LogoURL      string
	SecretHash   string
	RedirectURIs []string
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
