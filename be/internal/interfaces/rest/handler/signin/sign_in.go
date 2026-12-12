package signin

import (
	"errors"
	"net/http"

	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// signedIn is where the browser goes next.
type signedIn struct {
	Redirect string `json:"redirect"`
}

// SignIn answers POST /api/sign-in.
func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeSignIn(w, r)
	if !ok {
		return
	}

	// A malformed Auth Request ID is never looked up, so it cannot reach the database as an ID.
	if request.AuthRequestID != nil && !grant.IsID(*request.AuthRequestID) {
		fail(w, http.StatusGone, apiError{
			Tag:     "AuthRequestExpired",
			Message: "This sign-in link has expired. Start again from the app.",
		})

		return
	}

	ctx := r.Context()

	account, err := h.deps.SignInWithPassword.Execute(ctx, appidentity.SignInWithPasswordInput{
		Email:    request.Email,
		Password: request.Password,
	})

	switch {
	case errors.Is(err, identity.ErrBadCredentials):
		fail(w, http.StatusUnauthorized, apiError{
			Tag:     "InvalidCredentials",
			Message: "Email or password is wrong.",
		})

		return

	case errors.Is(err, identity.ErrLocked):
		fail(w, http.StatusTooManyRequests, apiError{
			Tag:     "TooManyAttempts",
			Message: "Too many wrong passwords. Wait 15 minutes and try again.",
		})

		return

	case errors.Is(err, identity.ErrEmailNotConfirmed):
		fail(w, http.StatusForbidden, apiError{
			Tag:     "EmailNotConfirmed",
			Message: "Confirm your email before you sign in.",
			Email:   identity.NormalizeEmail(request.Email),
		})

		return

	case err != nil:
		h.unexpected(w, err)

		return
	}

	started, err := h.deps.StartSession.Execute(ctx, account.ID)
	if err != nil {
		h.unexpected(w, err)

		return
	}

	redirect := "/"

	if request.AuthRequestID != nil {
		err := h.deps.CompleteAuthRequest.Execute(ctx, appgrant.CompleteAuthRequestInput{
			AuthRequestID: *request.AuthRequestID,
			AccountID:     account.ID,
			SessionID:     started.ID,
		})

		switch {
		case errors.Is(err, grant.ErrAuthRequestNotFound):
			fail(w, http.StatusGone, apiError{
				Tag:     "AuthRequestExpired",
				Message: "This sign-in link has expired. Start again from the app.",
			})

			return

		case err != nil:
			h.unexpected(w, err)

			return
		}

		redirect = h.deps.CallbackURL(*request.AuthRequestID)
	}

	// The cookie is set last, so a sign-in that failed on the way leaves none behind.
	web.SetSession(w, started.Token)
	web.JSON(w, http.StatusOK, signedIn{Redirect: redirect})
}
