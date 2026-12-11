// Package client holds the Client use cases.
package client

// ClientView is what other layers see of a Client: its brand included.
type ClientView struct {
	ID           int64
	ClientID     string
	Name         string
	LogoURL      string
	RedirectURIs []string
}
