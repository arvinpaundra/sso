package signin

import (
	"encoding/json"
	"errors"
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// changeNameBody is the JSON of PATCH /api/me. Name is a pointer, so a missing or null name is told
// apart from an empty one; other fields are ignored.
type changeNameBody struct {
	Name *string `json:"name"`
}

// ChangeProfile answers PATCH /api/me. It changes the name of the Account of the SSO Session and
// answers the Account as GET /api/me does.
func (h *Handler) ChangeProfile(w http.ResponseWriter, r *http.Request) {
	accountID, ok := h.liveAccountID(w, r)
	if !ok {
		return
	}

	name, ok := decodeChangeName(w, r)
	if !ok {
		return
	}

	view, err := h.deps.ChangeName.Execute(r.Context(), appidentity.ChangeNameInput{
		AccountID: accountID,
		Name:      name,
	})
	if errors.Is(err, identity.ErrInvalidName) {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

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

// decodeChangeName reads the name from the body. A body without a string name is answered with an
// empty 400 and reports false.
func decodeChangeName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body changeNameBody

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil || body.Name == nil {
		w.WriteHeader(http.StatusBadRequest)

		return "", false
	}

	return *body.Name, true
}
