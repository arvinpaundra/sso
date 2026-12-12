package signup

import (
	"errors"
	"net/http"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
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

	redirect, err := h.deps.RedirectAfterSignIn.Execute(ctx, appgrant.RedirectAfterSignInInput{
		AuthRequestID: confirmed.AuthRequestID,
		ClientID:      confirmed.ClientID,
		AccountID:     confirmed.AccountID,
		SessionID:     started.ID,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	// The cookie is set last, so a confirmation that failed on the way leaves none behind.
	web.SetSession(w, started.Token)
	web.JSON(w, http.StatusOK, signedIn{Redirect: redirect})
}

// emailOrNil is the email of a known link, and null for a token that was never sent.
func emailOrNil(email string) *string {
	if email == "" {
		return nil
	}

	return &email
}
