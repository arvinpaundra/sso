package reset

import (
	"errors"
	"net/http"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// CheckLink answers POST /api/reset-links/check. It reads the link without using it up.
func (h *Handler) CheckLink(w http.ResponseWriter, r *http.Request) {
	token, ok := decodeCheckLink(w, r)
	if !ok {
		return
	}

	email, err := h.deps.CheckResetLink.Execute(r.Context(), token)
	if errors.Is(err, identity.ErrResetLinkExpired) {
		linkExpiredAnswer(w)

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, emailAnswer{Email: email})
}
