package signup

import (
	"errors"
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// SignUp answers POST /api/sign-up.
func (h *Handler) SignUp(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeSignUp(w, r)
	if !ok {
		return
	}

	err := h.deps.SignUp.Execute(r.Context(), appidentity.SignUpInput{
		AuthRequestID: request.AuthRequestID,
		Name:          request.Name,
		Email:         request.Email,
		Password:      request.Password,
	})
	var exists *identity.AccountExistsError
	if errors.As(err, &exists) {
		web.JSON(w, http.StatusConflict, accountExists{
			Tag:     "AccountExists",
			Message: "This email already has an account.",
			Email:   exists.Email,
			State:   string(exists.State),
		})

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, linkSent{Email: identity.NormalizeEmail(request.Email)})
}
