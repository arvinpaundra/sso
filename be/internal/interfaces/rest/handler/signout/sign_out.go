package signout

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// maxBodyBytes caps the sign-out body; it holds one Sign-out Request ID.
const maxBodyBytes = 4 << 10

// signOutBody is the JSON the sign-out app sends. The ID is absent when the Person signed out from the signed-in page.
type signOutBody struct {
	SignOutRequestID string `json:"signOutRequestId"`
}

// signedOut is where the browser goes next.
type signedOut struct {
	Redirect string `json:"redirect"`
}

// SignOut answers POST /api/sign-out.
func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request) {
	var body signOutBody

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil && !errors.Is(err, io.EOF) {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	target, err := h.deps.ConfirmSignOut.Execute(r.Context(), appsession.ConfirmSignOutInput{
		Token:     web.SessionToken(r),
		RequestID: body.SignOutRequestID,
	})

	switch {
	case errors.Is(err, session.ErrSignOutRequestNotFound):
		fail(w, http.StatusGone, apiError{
			Tag:     "SignOutRequestExpired",
			Message: "This sign-out has expired. Sign out again.",
		})

		return

	case err != nil:
		h.unexpected(w, err)

		return
	}

	web.ClearSession(w)
	web.JSON(w, http.StatusOK, signedOut{Redirect: signedOutPath(target)})
}
