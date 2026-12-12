package reset

import (
	"context"
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// SendLink answers POST /api/reset-links. It answers at once, with the same body whether or not the email
// has an Account; the email, and the lookup that decides whether one goes out, run after the answer.
func (h *Handler) SendLink(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeSendLink(w, r)
	if !ok {
		return
	}

	// The work outlives the request, so it keeps the request's values but not its cancellation.
	ctx := context.WithoutCancel(r.Context())

	input := appidentity.SendResetLinkInput{
		AuthRequestID: request.AuthRequestID,
		Email:         request.Email,
	}

	h.deps.Background(func() {
		workCtx, cancel := context.WithTimeout(ctx, backgroundTimeout)
		defer cancel()

		if err := h.deps.SendResetLink.Execute(workCtx, input); err != nil {
			h.deps.Logger.Error("reset link failed", zap.Error(err))
		}
	})

	web.JSON(w, http.StatusOK, emailAnswer{Email: identity.NormalizeEmail(request.Email)})
}
