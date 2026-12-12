package signup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// ConfirmEmail answers POST /api/confirm-email. A used, revoked or expired link answers 410 with
// the email it was sent to, and sets no SSO Session.
func (h *Handler) ConfirmEmail(w http.ResponseWriter, r *http.Request) {
	token, ok := decodeConfirmEmail(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	confirmed, err := h.deps.ConfirmEmail.Execute(ctx, token)
	if errors.Is(err, identity.ErrConfirmationLinkExpired) {
		web.JSON(w, http.StatusGone, linkExpired{
			Tag:     "LinkExpired",
			Message: "This link has expired. Ask for a new one.",
			Email:   emailOrNil(confirmed.Email),
		})

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	started, err := h.deps.StartSession.Execute(ctx, confirmed.AccountID)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	redirect, err := h.redirectAfter(ctx, confirmed, started.ID)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	// The cookie is set last, so a confirmation that failed on the way leaves none behind.
	web.SetSession(w, started.Token)
	web.JSON(w, http.StatusOK, signedIn{Redirect: redirect})
}

// redirectAfter completes the Auth Request the link came from while it is still pending. Otherwise
// it sends the Person to the Client's initiate login URI, which signs them in again, and without
// one to the home page.
func (h *Handler) redirectAfter(ctx context.Context, confirmed appidentity.ConfirmedEmail, sessionID int64) (string, error) {
	if confirmed.AuthRequestID != nil {
		err := h.deps.CompleteAuthRequest.Execute(ctx, appgrant.CompleteAuthRequestInput{
			AuthRequestID: *confirmed.AuthRequestID,
			AccountID:     confirmed.AccountID,
			SessionID:     sessionID,
		})

		switch {
		case err == nil:
			return h.deps.CallbackURL(*confirmed.AuthRequestID), nil

		case !errors.Is(err, grant.ErrAuthRequestNotFound):
			return "", err
		}
	}

	if confirmed.ClientID == nil {
		return "/", nil
	}

	found, err := h.deps.GetClient.Execute(ctx, *confirmed.ClientID)
	if errors.Is(err, client.ErrClientNotFound) {
		return "/", nil
	}
	if err != nil {
		return "", fmt.Errorf("get client of link: %w", err)
	}

	if found.InitiateLoginURI == "" {
		return "/", nil
	}

	return h.initiateLoginURL(found.InitiateLoginURI)
}

// initiateLoginURL adds iss, the issuer, to the Client's initiate login URI and keeps its query.
func (h *Handler) initiateLoginURL(raw string) (string, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse initiate login uri: %w", err)
	}

	query := target.Query()
	query.Set("iss", h.deps.Issuer)
	target.RawQuery = query.Encode()

	return target.String(), nil
}

// emailOrNil is the email of a known link, and null for a token that was never sent.
func emailOrNil(email string) *string {
	if email == "" {
		return nil
	}

	return &email
}
