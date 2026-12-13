package account

import (
	"errors"
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
)

// Unlink answers POST /account/unlink. The Client authenticates, then shows the ID token of a sign-in it holds;
// the Client is unlinked from the Account that sign-in was for. The answer is 204 with no body.
func (h *Handler) Unlink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)

	found, ok := h.authenticateClient(w, r)
	if !ok {
		return
	}

	// The ID token is read from the form only. A query string could end up in a log.
	idToken := r.PostFormValue("id_token")
	if idToken == "" {
		invalidRequest(w)

		return
	}

	hint, err := h.deps.IDTokenHint(ctx, idToken)
	if err != nil {
		loginRequired(w)

		return
	}

	accountID, err := h.deps.CheckProofOfSignIn.Execute(ctx, appgrant.ProofInput{
		AuthRequestID: hint.AuthRequestID,
		ClientID:      found.ID,
	})
	if errors.Is(err, appgrant.ErrProofRefused) {
		loginRequired(w)

		return
	}
	if err != nil {
		h.unexpected(w, err)

		return
	}

	err = h.deps.UnlinkClient.Execute(ctx, appclient.UnlinkClientInput{
		AccountID: accountID,
		ClientID:  found.ID,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
