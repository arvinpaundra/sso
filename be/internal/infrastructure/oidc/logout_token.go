package oidc

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// backchannelLogoutEvent is the event a logout token names, as OpenID Connect Back-Channel Logout 1.0 defines it.
const backchannelLogoutEvent = "http://schemas.openid.net/event/backchannel-logout"

// logoutTokenLifetime bounds how long a Client may accept a logout token after it was issued.
const logoutTokenLifetime = 2 * time.Minute

// logoutTokenType is the typ header the specification requires for logout tokens.
const logoutTokenType jose.ContentType = "logout+jwt"

// LogoutNotifier sends back-channel logout tokens, signed with the provider's key, to the Clients' addresses.
type LogoutNotifier struct {
	issuer string
	key    *ecdsa.PrivateKey
	http   *http.Client
	clock  clock.Clock
}

func NewLogoutNotifier(issuer string, key *ecdsa.PrivateKey, httpClient *http.Client, clock clock.Clock) *LogoutNotifier {
	return &LogoutNotifier{
		issuer: issuer,
		key:    key,
		http:   httpClient,
		clock:  clock,
	}
}

// logoutEvents is the events claim of a logout token: the back-channel logout event with an empty object.
type logoutEvents map[string]struct{}

// privateClaims are the logout token's claims beyond the registered ones in jwt.Claims.
type privateClaims struct {
	SID    string       `json:"sid"`
	Events logoutEvents `json:"events"`
}

// Notify signs a fresh logout token for the notice and POSTs it as logout_token to the Client's back-channel
// address. Any answer other than a 2xx is an error, so the notice is retried.
func (n *LogoutNotifier) Notify(ctx context.Context, d session.LogoutDelivery) error {
	token, err := n.logoutToken(d)
	if err != nil {
		return fmt.Errorf("sign logout token: %w", err)
	}

	form := url.Values{
		"logout_token": {token},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BackchannelLogoutURI, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("new logout request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := n.http.Do(req)
	if err != nil {
		return fmt.Errorf("send logout token: %w", err)
	}

	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("send logout token: client answered %s", resp.Status)
	}

	return nil
}

// logoutToken signs the logout token for the notice with the provider's key, which the kid names.
func (n *LogoutNotifier) logoutToken(d session.LogoutDelivery) (string, error) {
	kid, err := keyID(&n.key.PublicKey)
	if err != nil {
		return "", err
	}

	signer, err := jose.NewSigner(
		jose.SigningKey{
			Algorithm: jose.ES256,
			Key: jose.JSONWebKey{
				Key:   n.key,
				KeyID: kid,
			},
		},
		(&jose.SignerOptions{}).WithType(logoutTokenType),
	)
	if err != nil {
		return "", err
	}

	now := n.clock.Now()

	registered := jwt.Claims{
		Issuer:   n.issuer,
		Subject:  d.Subject,
		Audience: jwt.Audience{d.ClientID},
		IssuedAt: jwt.NewNumericDate(now),
		Expiry:   jwt.NewNumericDate(now.Add(logoutTokenLifetime)),
		ID:       grant.NewID(),
	}

	private := privateClaims{
		SID: d.SID,
		Events: logoutEvents{
			backchannelLogoutEvent: struct{}{},
		},
	}

	return jwt.Signed(signer).Claims(registered).Claims(private).Serialize()
}
