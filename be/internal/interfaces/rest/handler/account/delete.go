package account

import (
	"errors"
	"net/http"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// Delete answers DELETE /account. The Client authenticates and must be allowed to delete Accounts, then shows
// the ID token of a live sign-in of the Person in the ID-Token header. The Account is deleted, and the answer
// is 204 with no body.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	found, ok := h.authenticateClient(w, r)
	if !ok {
		return
	}

	if !found.CanDeleteAccounts {
		unauthorizedClient(w)

		return
	}

	// The ID token is read from the header only. A query string or a body could end up in a log.
	idToken := r.Header.Get("ID-Token")
	if idToken == "" {
		invalidRequest(w)

		return
	}

	accountID, ok := h.proveSignIn(w, r, found.ID, idToken)
	if !ok {
		return
	}

	err := h.deps.DeleteAccount.Execute(ctx, appidentity.DeleteAccountInput{
		AccountID: accountID,
	})

	// An Account deleted since the proof was checked is no longer the Person's to delete, so the proof is refused.
	if errors.Is(err, identity.ErrAccountNotFound) {
		loginRequired(w)

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
