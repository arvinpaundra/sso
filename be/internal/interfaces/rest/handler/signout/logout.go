package signout

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// Logout answers GET and POST /logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	hint, hinted := h.checkHint(ctx, r.FormValue("id_token_hint"))

	clientID := r.FormValue("client_id")
	if hinted && hint.ClientID != "" {
		clientID = hint.ClientID
	}

	live, err := h.liveSession(ctx, web.SessionToken(r))
	if err != nil {
		h.unexpected(w, err)

		return
	}

	named, err := h.namesPerson(ctx, hint, hinted, live)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	address := r.FormValue("post_logout_redirect_uri")
	state := r.FormValue("state")

	if live != nil && !named {
		h.askToConfirm(w, r, live.ID, clientID, address, state)

		return
	}

	input := appsession.SignOutInput{
		Token:    web.SessionToken(r),
		ClientID: clientID,
	}

	// Only a sign-out that names the Person may send the browser to the Client's address.
	if named {
		input.PostLogoutRedirectURI = address
		input.State = state
	}

	target, err := h.deps.SignOut.Execute(ctx, input)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.ClearSession(w)

	http.Redirect(w, r, signedOutPath(target), http.StatusFound)
}

// askToConfirm keeps the sign-out until the Person confirms it at the sign-out app.
func (h *Handler) askToConfirm(w http.ResponseWriter, r *http.Request, sessionID int64, clientID, address, state string) {
	id, err := h.deps.StartSignOutRequest.Execute(r.Context(), appsession.StartSignOutRequestInput{
		SessionID:             sessionID,
		ClientID:              clientID,
		PostLogoutRedirectURI: address,
		State:                 state,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	http.Redirect(w, r, confirmPath(id, clientID), http.StatusFound)
}

// checkHint returns the claims of hint when it is an ID token this provider signed. A forged or unreadable hint
// names no one, so the Person is asked to confirm instead of being signed out.
func (h *Handler) checkHint(ctx context.Context, hint string) (oidc.IDTokenHint, bool) {
	if hint == "" {
		return oidc.IDTokenHint{}, false
	}

	claims, err := h.deps.IDTokenHint(ctx, hint)
	if err != nil {
		return oidc.IDTokenHint{}, false
	}

	return claims, true
}

// liveSession returns the browser's live SSO Session, or nil when it has none.
func (h *Handler) liveSession(ctx context.Context, token string) (*appsession.ActiveSession, error) {
	if token == "" {
		return nil, nil
	}

	live, err := h.deps.ResolveSession.Execute(ctx, token)
	if errors.Is(err, session.ErrSessionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &live, nil
}

// namesPerson reports whether the hint names the Person. Signed out, a valid hint names the Person by itself;
// signed in, its subject must be the signed-in Account's.
func (h *Handler) namesPerson(ctx context.Context, hint oidc.IDTokenHint, hinted bool, live *appsession.ActiveSession) (bool, error) {
	if !hinted {
		return false, nil
	}

	if live == nil {
		return true, nil
	}

	account, err := h.deps.GetAccount.Execute(ctx, live.AccountID)
	if err != nil {
		return false, err
	}

	return hint.Subject == account.Subject, nil
}

// signedOutPath is where the browser goes once the sign-out is done: the Client's registered address, or else our
// signed-out page, branded for the Client when one sent the Person.
func signedOutPath(target appsession.SignOutTarget) string {
	if target.RedirectURI != "" {
		return target.RedirectURI
	}

	if target.ClientID == "" {
		return "/signed-out"
	}

	return "/signed-out?" + url.Values{"client_id": {target.ClientID}}.Encode()
}

// confirmPath is the sign-out app's confirmation page for a Sign-out Request, branded for the Client.
func confirmPath(requestID, clientID string) string {
	query := url.Values{"sign_out_request_id": {requestID}}

	if clientID != "" {
		query.Set("client_id", clientID)
	}

	return "/sign-out?" + query.Encode()
}
