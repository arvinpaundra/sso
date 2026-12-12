// Package client holds the Client use cases.
package client

import "github.com/arvinpaundra/sso/internal/domain/client"

// ClientView is what other layers see of a Client: its brand included.
type ClientView struct {
	ID               int64
	ClientID         string
	Name             string
	LogoURL          string
	RedirectURIs     []string
	InitiateLoginURI string
}

// viewOf copies the Client's brand, redirect URIs and initiate login URI. The secret hash never leaves the domain.
func viewOf(c *client.Client) ClientView {
	return ClientView{
		ID:               c.ID,
		ClientID:         c.ClientID,
		Name:             c.Name,
		LogoURL:          c.LogoURL,
		RedirectURIs:     c.RedirectURIs,
		InitiateLoginURI: c.InitiateLoginURI,
	}
}
