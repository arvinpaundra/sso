package signin

import (
	"errors"
	"net/http"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// account is the signed-in Person. PictureURL is null when the Account has none.
type account struct {
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	PictureURL *string `json:"pictureUrl"`
}

// Me answers GET /api/me. It reads the SSO Session and never extends it.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	token := web.SessionToken(r)
	if token == "" {
		h.notSignedIn(w)

		return
	}

	live, err := h.deps.ResolveSession.Execute(ctx, token)
	if errors.Is(err, session.ErrSessionNotFound) {
		h.notSignedIn(w)

		return
	}

	if err != nil {
		h.unexpected(w, err)

		return
	}

	view, err := h.deps.GetAccount.Execute(ctx, live.AccountID)
	if errors.Is(err, identity.ErrAccountNotFound) {
		h.notSignedIn(w)

		return
	}

	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, account{
		Name:       view.Name,
		Email:      view.Email,
		PictureURL: pictureURL(view.PictureURL),
	})
}

func (h *Handler) notSignedIn(w http.ResponseWriter) {
	fail(w, http.StatusUnauthorized, apiError{
		Tag:     "NotSignedIn",
		Message: "Sign in to continue.",
	})
}

// pictureURL returns nil for an Account without a picture, so the body carries null.
func pictureURL(url string) *string {
	if url == "" {
		return nil
	}

	return &url
}
