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

// LogoutNotifier sends the notices a Client is owed, signed with the provider's key: a back-channel logout
// token for a Sign-out, and a security event token for a deleted Account.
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

// eventsClaim is the events claim of a signed token: each event the token reports, with an empty object.
type eventsClaim map[string]struct{}

// logoutClaims are the logout token's claims beyond the registered ones in jwt.Claims.
type logoutClaims struct {
	SID    string      `json:"sid"`
	Events eventsClaim `json:"events"`
}

// Notify sends the notice to the Client's address for its event. Any answer other than a 2xx is an error, so
// the notice is retried.
func (n *LogoutNotifier) Notify(ctx context.Context, d session.LogoutDelivery) error {
	if d.Event == session.EventAccountDeleted {
		return n.notifyAccountDeleted(ctx, d)
	}

	return n.notifyLogout(ctx, d)
}

// notifyLogout signs a fresh logout token for the notice and POSTs it as logout_token.
func (n *LogoutNotifier) notifyLogout(ctx context.Context, d session.LogoutDelivery) error {
	token, err := n.logoutToken(d)
	if err != nil {
		return fmt.Errorf("sign logout token: %w", err)
	}

	form := url.Values{
		"logout_token": {token},
	}

	if err := n.post(ctx, d.Address, "application/x-www-form-urlencoded", form.Encode()); err != nil {
		return fmt.Errorf("send logout token: %w", err)
	}

	return nil
}

// logoutToken signs the logout token for the notice.
func (n *LogoutNotifier) logoutToken(d session.LogoutDelivery) (string, error) {
	now := n.clock.Now()

	registered := jwt.Claims{
		Issuer:   n.issuer,
		Subject:  d.Subject,
		Audience: jwt.Audience{d.ClientID},
		IssuedAt: jwt.NewNumericDate(now),
		Expiry:   jwt.NewNumericDate(now.Add(logoutTokenLifetime)),
		ID:       grant.NewID(),
	}

	private := logoutClaims{
		SID: d.SID,
		Events: eventsClaim{
			backchannelLogoutEvent: struct{}{},
		},
	}

	return n.sign(logoutTokenType, registered, private)
}

// sign serializes the claims as a JWT of the given typ, signed with the provider's key, which the kid names.
func (n *LogoutNotifier) sign(typ jose.ContentType, registered jwt.Claims, private any) (string, error) {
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
		(&jose.SignerOptions{}).WithType(typ),
	)
	if err != nil {
		return "", err
	}

	return jwt.Signed(signer).Claims(registered).Claims(private).Serialize()
}

// post sends body to the address with the Content-Type, and fails unless the Client answers 2xx.
func (n *LogoutNotifier) post(ctx context.Context, address, contentType, body string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}

	req.Header.Set("Content-Type", contentType)

	resp, err := n.http.Do(req)
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}

	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("client answered %s", resp.Status)
	}

	return nil
}
