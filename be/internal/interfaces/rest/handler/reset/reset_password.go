package reset

import (
	"errors"
	"net/http"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// ResetPassword answers POST /api/reset-password. It changes the password, ends the Account's other sign-ins,
// signs the Person in and answers where they go next. A link that cannot be used sets no SSO Session.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeResetPassword(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	result, err := h.deps.ResetPassword.Execute(ctx, appidentity.ResetPasswordInput{
		Token:    request.Token,
		Password: request.Password,
	})
	if errors.Is(err, identity.ErrResetLinkExpired) {
		linkExpiredAnswer(w)

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	started, err := h.deps.StartSession.Execute(ctx, result.AccountID)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	redirect, err := h.deps.RedirectAfterSignIn.Execute(ctx, appgrant.RedirectAfterSignInInput{
		AuthRequestID: result.AuthRequestID,
		ClientID:      result.ClientID,
		AccountID:     result.AccountID,
		SessionID:     started.ID,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	// The cookie is set last, so a reset that failed on the way leaves none behind.
	web.SetSession(w, started.Token)
	web.JSON(w, http.StatusOK, signedIn{Redirect: redirect})
}
