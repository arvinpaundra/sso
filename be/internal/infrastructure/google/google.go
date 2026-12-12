// Package google signs a Person in with Google: the authorization code flow, server to server.
package google

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Google's own endpoints.
const (
	AuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	TokenURL = "https://oauth2.googleapis.com/token"
	Issuer   = "https://accounts.google.com"
)

// maxTokenResponse bounds what the token endpoint may send back; an ID token is a few kilobytes.
const maxTokenResponse = 1 << 20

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
	query := url.Values{}

	query.Set("client_id", c.clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("scope", "openid email profile")
	query.Set("state", state)

	return c.endpoints.AuthURL + "?" + query.Encode()
}

// Exchange trades an authorization code for the Person's profile, read from the ID token. The token
// comes straight from Google over TLS, so its claims are checked (iss, aud, exp) but not its signature.
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (Profile, error) {
	idToken, err := c.requestIDToken(ctx, code, redirectURI)
	if err != nil {
		return Profile{}, err
	}

	return c.profileOf(idToken)
}

// requestIDToken posts the code to Google's token endpoint and returns the ID token it answers with.
func (c *Client) requestIDToken(ctx context.Context, code, redirectURI string) (string, error) {
	form := url.Values{}

	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("new google token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.http.Do(request)
	if err != nil {
		return "", fmt.Errorf("google token request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("google token request: status %d", response.StatusCode)
	}

	var body struct {
		IDToken string `json:"id_token"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxTokenResponse)).Decode(&body)
	if err != nil {
		return "", fmt.Errorf("decode google token response: %w", err)
	}

	if body.IDToken == "" {
		return "", errors.New("google token response has no id_token")
	}

	return body.IDToken, nil
}

// profileOf reads the Person's profile from an ID token, after checking its issuer, audience, expiry
// and subject. The signature is not checked: the token came from Google over TLS.
func (c *Client) profileOf(idToken string) (Profile, error) {
	parsed, err := jwt.ParseSigned(idToken, []jose.SignatureAlgorithm{jose.RS256, jose.ES256})
	if err != nil {
		return Profile{}, fmt.Errorf("parse id_token: %w", err)
	}

	var registered jwt.Claims

	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}

	err = parsed.UnsafeClaimsWithoutVerification(&registered, &claims)
	if err != nil {
		return Profile{}, fmt.Errorf("read id_token claims: %w", err)
	}

	// Google issues the same iss with the scheme and without it, so both forms are accepted.
	bareIssuer := strings.TrimPrefix(c.endpoints.Issuer, "https://")

	if registered.Issuer != c.endpoints.Issuer && registered.Issuer != bareIssuer {
		return Profile{}, fmt.Errorf("id_token issuer %q is not %q or %q", registered.Issuer, c.endpoints.Issuer, bareIssuer)
	}

	if !registered.Audience.Contains(c.clientID) {
		return Profile{}, errors.New("id_token is for another client")
	}

	if registered.Expiry == nil || !time.Now().Before(registered.Expiry.Time()) {
		return Profile{}, errors.New("id_token has expired or no expiry")
	}

	if registered.Subject == "" {
		return Profile{}, errors.New("id_token has no subject")
	}

	return Profile{
		Subject:       registered.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		Name:          claims.Name,
		PictureURL:    claims.Picture,
	}, nil
}
