// Package google signs a Person in with Google: the authorization code flow, server to server.
package google

import (
	"context"
	"errors"
	"net/http"
)

// Google's own endpoints.
const (
	AuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	TokenURL = "https://oauth2.googleapis.com/token"
	Issuer   = "https://accounts.google.com"
)

// Endpoints locates Google. Tests point it at a fake.
type Endpoints struct {
	AuthURL  string
	TokenURL string
	Issuer   string // the iss an ID token must carry
}

// Profile is what Google's ID token says about the Person.
type Profile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	PictureURL    string
}

// Client is our app registered at Google.
type Client struct {
	clientID     string
	clientSecret string
	endpoints    Endpoints
	http         *http.Client
}

func NewClient(clientID, clientSecret string, endpoints Endpoints, httpClient *http.Client) *Client {
	return &Client{
		clientID:     clientID,
		clientSecret: clientSecret,
		endpoints:    endpoints,
		http:         httpClient,
	}
}

// AuthCodeURL is where the browser goes to sign in at Google, asking for openid, email and profile.
func (c *Client) AuthCodeURL(state, redirectURI string) string {
	return "/not-implemented-google"
}

// Exchange trades an authorization code for the Person's profile, read from the ID token. The token
// comes straight from Google over TLS, so its claims are checked (iss, aud, exp) but not its signature.
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (Profile, error) {
	return Profile{}, errors.New("not implemented: google")
}
