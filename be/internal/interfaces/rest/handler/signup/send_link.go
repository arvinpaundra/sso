package signup

import (
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// SendLink answers POST /api/confirmation-links. It answers the same whether or not the email
// has an Account that can be sent a link.
func (h *Handler) SendLink(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeSendLink(w, r)
	if !ok {
		return
	}

	err := h.deps.SendConfirmationLink.Execute(r.Context(), appidentity.SendConfirmationLinkInput{
		AuthRequestID: request.AuthRequestID,
		Email:         request.Email,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, linkSent{Email: identity.NormalizeEmail(request.Email)})
}
