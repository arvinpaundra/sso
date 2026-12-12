package session

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// SignOutTarget is where the browser goes after a Sign-out. RedirectURI is the address the Client
// registered for after sign-out, with its state; it is "" when there is none, and the Person sees
// the signed-out page, branded for ClientID when a Client sent them.
type SignOutTarget struct {
	ClientID    string
	RedirectURI string
}

// SignOutInput is a sign-out the Client asked for. All but Token may be empty.
type SignOutInput struct {
	Token                 string
	ClientID              string
	PostLogoutRedirectURI string
	State                 string
}

// SignOut ends the browser's SSO Session at once, with no confirmation.
type SignOut struct {
	sessions session.SessionReader
	revoker  session.SessionRevoker
	clients  client.ClientReader
	clock    clock.Clock
}

func NewSignOut(
	sessions session.SessionReader,
	revoker session.SessionRevoker,
	clients client.ClientReader,
	clock clock.Clock,
) *SignOut {
	return &SignOut{
		sessions: sessions,
		revoker:  revoker,
		clients:  clients,
		clock:    clock,
	}
}

func (u *SignOut) Execute(ctx context.Context, input SignOutInput) (SignOutTarget, error) {
	now := u.clock.Now()

	current, err := liveSession(ctx, u.sessions, input.Token, now)
	if err != nil {
		return SignOutTarget{}, err
	}

	err = endSession(ctx, u.revoker, current, now)
	if err != nil {
		return SignOutTarget{}, err
	}

	c, err := findClient(ctx, u.clients, input.ClientID)
	if err != nil {
		return SignOutTarget{}, err
	}

	return targetFor(c, input.PostLogoutRedirectURI, input.State)
}

// liveSession returns the SSO Session the token names when it is live at now, and nil otherwise.
func liveSession(ctx context.Context, sessions session.SessionReader, token string, now time.Time) (*session.Session, error) {
	if token == "" {
		return nil, nil
	}

	found, err := sessions.FindByIDHash(ctx, session.HashToken(token))
	if errors.Is(err, session.ErrSessionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if !found.LiveAt(now) {
		return nil, nil
	}

	return found, nil
}

// endSession revokes a live SSO Session. A Session that ended in the meantime is already done, so it is not an error.
func endSession(ctx context.Context, revoker session.SessionRevoker, current *session.Session, at time.Time) error {
	if current == nil {
		return nil
	}

	err := revoker.Revoke(ctx, current.ID, at)
	if errors.Is(err, session.ErrSessionNotFound) {
		return nil
	}

	return err
}

// findClient returns the Client with the public client_id, or nil when there is none, since a sign-out
// may come without one.
func findClient(ctx context.Context, clients client.ClientReader, clientID string) (*client.Client, error) {
	if clientID == "" {
		return nil, nil
	}

	c, err := clients.FindByClientID(ctx, clientID)
	if errors.Is(err, client.ErrClientNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return c, nil
}

// registeredAddress reports whether the Client registered address for after sign-out.
func registeredAddress(c *client.Client, address string) bool {
	return c != nil && address != "" && slices.Contains(c.PostLogoutRedirectURIs, address)
}

// targetFor is where the browser goes once the Client's sign-out is done: the Client's registered address with
// state, or else our signed-out page, branded for the Client.
func targetFor(c *client.Client, address, state string) (SignOutTarget, error) {
	if c == nil {
		return SignOutTarget{}, nil
	}

	target := SignOutTarget{ClientID: c.ClientID}

	if !registeredAddress(c, address) {
		return target, nil
	}

	redirect, err := withState(address, state)
	if err != nil {
		return SignOutTarget{}, err
	}

	target.RedirectURI = redirect

	return target, nil
}

// withState adds the Client's state to its address. The state is added only when there is one.
func withState(address, state string) (string, error) {
	if state == "" {
		return address, nil
	}

	target, err := url.Parse(address)
	if err != nil {
		return "", err
	}

	query := target.Query()
	query.Set("state", state)

	target.RawQuery = query.Encode()

	return target.String(), nil
}
